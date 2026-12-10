package text

import (
	"crypto/sha256"
	"fmt"
	"log"
	"reflect"
	"strings"
	"sync"

	"louis14/pkg/css"
	"louis14/pkg/html"
	stdnet "louis14/std/net"
	"mazarin/textshape"
)

// FontFetcher fetches font data from a URL.
type FontFetcher func(url string) ([]byte, error)

// MetricsOverride holds CSS Fonts 4 §6.1-§6.3 metric overrides for a
// @font-face rule. nil fields mean "normal" (use the font's native metric).
// Non-nil fields store the override ratio (percent / 100): 100% → 1.0.
// Mirrors Blink's FontMetricsOverride struct in
// platform/fonts/font_metrics_override.h @
// SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type MetricsOverride struct {
	Ascent  *float64 // ascent-override ratio, or nil for native
	Descent *float64 // descent-override ratio, or nil for native
	LineGap *float64 // line-gap-override ratio, or nil for native
}

// bufferEntry stores a fetched @font-face buffer keyed by (family, weight, style).
// Lookup matches against family/weight/style; the buffer is registered with the
// underlying [textshape.GlyphProvider] via [FontRegistry.ApplyTo] so layout-time
// and render-time text shaping can resolve the font without filesystem I/O.
//
// `Style` is the @font-face's declared font-style verbatim — `"normal"`,
// `"italic"`, or `"oblique"`. Distinguishing italic from oblique is required
// to implement CSS Fonts 4 §6.6 `font-synthesis-style: oblique-only`, which
// must block italic→oblique fallback at the matcher. The mazzy variant slot
// (`Variant`) still folds italic + oblique into the same italic-variant
// bucket because mazzy `textshape.BoolsToVariant` exposes only italic vs
// normal; the verbatim `Style` field is louis14's distinguishing axis.
//
// `UnicodeRanges` holds the @font-face unicode-range descriptor ranges, nil
// meaning "all codepoints" (CSS Fonts 3 §4.5 default). Mirrors Blink's
// UnicodeRangeSet usage in CSSSegmentedFontFace (core/css/css_segmented_font_face.h
// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
type bufferEntry struct {
	Family        string
	Weight        string
	Style         string
	Variant       int32
	Data          []byte
	UnicodeRanges []css.UnicodeRange // nil = all codepoints

	// registeredFamily is the name Data is registered under with the
	// GlyphProvider (registeredFontFamily): Family and a hash of Data.
	registeredFamily string
}

// path is the synthetic path of the entry's face: the path Lookup returns,
// which FontPathToFamilyVariant maps back to the (family, variant) the
// buffer is registered under.
func (e *bufferEntry) path() string {
	return syntheticFontPath(e.registeredFamily, e.Variant)
}

// registeredFontFamily returns the name a @font-face buffer of the given
// (lowercased) family is registered under with the GlyphProvider: the
// family and a hash of the font's bytes. The provider keys its buffers and
// its opened fonts by (family, variant), and louis14's font, measurement
// and typeface caches are keyed by the synthetic path made of them, so the
// name must stand for one set of bytes: under the bare family, a rule that
// gave the family another file (a script replacing the rule, or a later
// document in the process) kept opening and measuring the first file.
//
// No Blink analog: a Blink FontFace owns its font data and the document's
// FontFaceCache is keyed by the rule, so no name stands for bytes
// (ScopedStyleResolver::AddFontFaceRules,
// third_party/blink/renderer/core/css/resolver/scoped_style_resolver.cc:83-105
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func registeredFontFamily(family string, data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%s.%x", family, sum[:8])
}

// FontRegistry holds fetched @font-face font buffers and applies them to a
// [textshape.TextLayout] (which forwards to its underlying GlyphProvider via
// [textshape.GlyphProvider.RegisterBuffer]).
//
// No filesystem state. Replaces the prior temp-file caching scheme: the parsed
// buffer is the source of truth, and [Lookup] returns a synthetic path
// (`<registered family>-<Variant>.ttf`, see registeredFontFamily) so existing
// path-based call sites (FontPathToFamilyVariant,
// openFont) round-trip cleanly. The synthetic path is never opened from disk —
// the GlyphProvider's registered map intercepts the family+variant lookup first.
//
// `declaredFamilies` records families that were named in @font-face rules even
// when the actual fetch failed. This lets the font matching algorithm
// distinguish "family was declared but unloaded" (a real face that's
// unavailable — synthesis is forbidden when font-synthesis-* is none) from
// "family was never declared" (system fallback — natural face selection).
type FontRegistry struct {
	mu               sync.Mutex
	entries          []bufferEntry
	declaredFamilies map[string]struct{}
	// overridesByPath maps a synthetic font path (returned by RegisterFontFace)
	// to its metric overrides. Keyed by path so the existing fontIDCache —
	// which is also keyed by (path, size) — is completely unaffected; the
	// override layer sits above openFont, not inside it.
	overridesByPath map[string]MetricsOverride
	// overridesByFamily maps a lowercased family name to metric overrides for
	// the fallback case where the font URL fetch failed but a local/system font
	// is used. MetricsOverrideForPath falls back to this map when no path match
	// is found, after extracting the family from the font path.
	overridesByFamily map[string]MetricsOverride
	// featureSettingsByPath maps a synthetic font path to its @font-face
	// font-feature-settings descriptor, parsed once at registration (see
	// FontFeatureSettingsForPath).
	featureSettingsByPath map[string][]textshape.FontFeature
}

// NewFontRegistry creates a new FontRegistry.
func NewFontRegistry() *FontRegistry {
	return &FontRegistry{}
}

// RegisterFontFace fetches a font from srcURL, decompresses WOFF1 if needed,
// and stores the resulting TTF/OTF buffer under (family, weight, style).
// Returns a synthetic path that round-trips through FontPathToFamilyVariant
// back to (family, variant).
func (fr *FontRegistry) RegisterFontFace(family, srcURL, format, weight, style string, fetcher FontFetcher) (string, error) {
	if fetcher == nil {
		return "", fmt.Errorf("no font fetcher available")
	}

	// Record the declared family before attempting the fetch. Even if the
	// fetch fails, the family was named by a @font-face rule and the font
	// matching algorithm must treat lookups for it as a webfont request, not
	// a system fallback. This is what gates font-synthesis-none correctly
	// when the declared face fails to load.
	fr.mu.Lock()
	if fr.declaredFamilies == nil {
		fr.declaredFamilies = make(map[string]struct{})
	}
	fr.declaredFamilies[strings.ToLower(family)] = struct{}{}
	fr.mu.Unlock()

	// A data: src is the fetcher's to serve (stdnet.RequestResource), as
	// every resource type's is in Blink's ResourceFetcher.
	data, err := fetcher(srcURL)
	if err != nil {
		return "", fmt.Errorf("fetching font %s: %w", stdnet.DataURLForDisplay(srcURL), err)
	}

	if data, err = decodeWebFont(data); err != nil {
		return "", err
	}

	verbatimStyle := normalizeStyleVerbatim(style)
	variant := textshape.BoolsToVariant(normalizeWeight(weight) == "bold", verbatimStyle != "normal")

	// Use the lowercase family throughout: Lookup matches entries by it, and
	// the name the buffer is registered under is built from it, so that
	// FontPathToFamilyVariant round-trips the entry's path back to the
	// provider's registered family whatever case the caller's family name
	// has (e.g. "Ahem").
	lowerFamily := strings.ToLower(family)
	entry := bufferEntry{
		Family:           lowerFamily,
		Weight:           normalizeWeight(weight),
		Style:            verbatimStyle,
		Variant:          variant,
		Data:             data,
		registeredFamily: registeredFontFamily(lowerFamily, data),
	}
	// Register the buffer with the shared GlyphProvider. Both layout-time
	// measurement (via getLayout) and paint-time rendering (via the
	// renderer's DrawContext, which reuses CurrentProvider) see the same
	// `registered` map, so a single registration is enough.
	//
	// Only a buffer the provider parsed becomes one of the family's faces:
	// CSSSegmentedFontFace::GetFontData skips a face that is not IsValid
	// (core/css/css_segmented_font_face.cc:127-129 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if err := registerFontBuffer(CurrentProvider(), entry.registeredFamily, variant, data); err != nil {
		return "", fmt.Errorf("RegisterBuffer(%s): %w", lowerFamily, err)
	}
	fr.mu.Lock()
	fr.entries = append(fr.entries, entry)
	fr.mu.Unlock()

	return entry.path(), nil
}

// WithUserFontFaces returns fc with a new registry holding faces, fetched
// through fetcher (AddUserFontFaceRules); with no faces it returns fc as is.
func (fc FontConfig) WithUserFontFaces(faces []css.FontFaceRule, fetcher FontFetcher) FontConfig {
	if len(faces) == 0 {
		return fc
	}
	fc.Registry = NewFontRegistry()
	fc.Registry.AddUserFontFaceRules(faces, fetcher)
	return fc
}

// DocumentFonts is a document's font configuration, kept in step with the
// document's active style sheets: Config is base with the faces of the
// @font-face rules of the sheets active when it is called
// (css.DocumentFontFaces). A pipeline asks for it before each layout and
// before painting, so a sheet a script turns on, inserts or removes changes
// the fonts of the layout that follows. The registry is rebuilt only when
// the rules have changed, and each source URL is fetched and decoded once
// for the document, whether it loaded or failed.
//
// Blink's document has one FontFaceCache, which changes with the active
// sheets: ScopedStyleResolver::AddFontFaceRules adds a newly active sheet's
// faces (third_party/blink/renderer/core/css/resolver/scoped_style_resolver.cc:
// 83-105, called from AppendActiveStyleSheets, :114-141 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and
// StyleEngine::RemoveFontFaceRules removes those of a sheet that is no
// longer active (core/css/style_engine.cc:1112-1125). louis14 has no such
// incremental update; it builds a FontRegistry from the whole rule list.
type DocumentFonts struct {
	doc                           *html.Document
	viewportWidth, viewportHeight float64
	base                          FontConfig
	fetcher                       FontFetcher

	built  bool
	faces  []css.FontFaceRule // the rules config was built from
	config FontConfig
	// sources holds every source the document has requested, by absolute
	// URL: its decoded font bytes or the error of its fetch or decode.
	sources map[string]fontSource
}

// fontSource is the outcome of loading one @font-face source.
type fontSource struct {
	data []byte
	err  error
}

// NewDocumentFonts returns the font configuration of doc in a viewport of
// the given size (the size its sheets' media are evaluated at) over base,
// with faces fetched through fetcher. With a nil fetcher no face can load
// and Config is base.
func NewDocumentFonts(doc *html.Document, viewportWidth, viewportHeight float64, base FontConfig, fetcher FontFetcher) *DocumentFonts {
	return &DocumentFonts{doc: doc, viewportWidth: viewportWidth, viewportHeight: viewportHeight, base: base, fetcher: fetcher}
}

// Config returns the font configuration for the document's sheets as they
// are now.
func (d *DocumentFonts) Config() FontConfig {
	if d.fetcher == nil {
		return d.base
	}
	faces := css.DocumentFontFaces(d.doc, d.viewportWidth, d.viewportHeight)
	if !d.built || !reflect.DeepEqual(faces, d.faces) {
		d.built, d.faces, d.config = true, faces, d.base.WithUserFontFaces(faces, d.fetchSource)
	}
	return d.config
}

// fetchSource is the document's FontFetcher: fetcher, with each URL's
// decoded bytes or error kept, so that rebuilding the registry requests
// nothing a second time.
func (d *DocumentFonts) fetchSource(url string) ([]byte, error) {
	source, ok := d.sources[url]
	if !ok {
		source.data, source.err = d.fetcher(url)
		if source.err == nil {
			source.data, source.err = decodeWebFont(source.data)
		}
		if d.sources == nil {
			d.sources = make(map[string]fontSource)
		}
		d.sources[url] = source
	}
	return source.data, source.err
}

// AddUserFontFaceRules registers every @font-face rule's face with its
// descriptors (unicode-range, metric overrides, font-feature-settings).
// Mirrors StyleEngine::AddUserFontFaceRules (core/css/style_engine.cc:3612-3629
// @ 5992657f556bcd9d207a4aca187488462f027cab), which creates a FontFace per
// rule and adds it to the FontFaceCache. A face none of whose srcs loads is logged
// and skipped, but its metric overrides are kept by family so a local font
// serving that family still gets them.
func (fr *FontRegistry) AddUserFontFaceRules(faces []css.FontFaceRule, fetcher FontFetcher) {
	for _, face := range faces {
		mo := MetricsOverride{
			Ascent:  face.AscentOverride,
			Descent: face.DescentOverride,
			LineGap: face.LineGapOverride,
		}
		// Try each src in order until one loads, as Blink's
		// CSSFontFace::FontLoaded drops a failed source and loads the next
		// (core/css/css_font_face.cc:76-91 @
		// 5992657f556bcd9d207a4aca187488462f027cab).
		path := ""
		for _, src := range face.Src {
			p, err := fr.RegisterFontFace(face.Family, src.URL.Data.Absolute, src.Format, face.Weight, face.Style, fetcher)
			if err != nil {
				log.Printf("font-face: %v", err)
				continue
			}
			path = p
			break
		}
		if path == "" {
			fr.SetFontFamilyOverride(face.Family, mo)
			continue
		}
		fr.SetUnicodeRanges(path, face.UnicodeRanges)
		fr.SetFontFaceOverride(path, mo)
		fr.SetFontFeatureSettings(path, parseFontFeatureSettingsDescriptor(face))
	}
}

// parseFontFeatureSettingsDescriptor parses face's font-feature-settings
// descriptor; a malformed one is dropped (logged), as Blink's CSS parser
// drops an invalid @font-face descriptor, leaving the face without one.
func parseFontFeatureSettingsDescriptor(face css.FontFaceRule) []textshape.FontFeature {
	if face.FeatureSettings == "" {
		return nil
	}
	settings, ok := ParseFontFeatureSettings(face.FeatureSettings)
	if !ok {
		log.Printf("font-face %s: invalid font-feature-settings descriptor %q", face.Family, face.FeatureSettings)
	}
	return settings
}

// SetFontFeatureSettings records the parsed font-feature-settings descriptor
// of the @font-face that registered path; an empty list is a no-op.
func (fr *FontRegistry) SetFontFeatureSettings(path string, settings []textshape.FontFeature) {
	if len(settings) == 0 {
		return
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if fr.featureSettingsByPath == nil {
		fr.featureSettingsByPath = make(map[string][]textshape.FontFeature)
	}
	fr.featureSettingsByPath[path] = settings
}

// FontFeatureSettingsForPath returns the parsed font-feature-settings
// descriptor of the @font-face that registered path, nil for none — Blink's
// FontFace::GetFontFeatureSettings, which CSSFontFace::GetFontData merges
// into the face's FontDescription (core/css/font_face.cc:1122-1129,
// core/css/css_font_face.cc:149-151 @
// 5992657f556bcd9d207a4aca187488462f027cab). Callers must not modify it.
func (fr *FontRegistry) FontFeatureSettingsForPath(path string) []textshape.FontFeature {
	if fr == nil {
		return nil
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	return fr.featureSettingsByPath[path]
}

// SetFontFaceOverride stores metric overrides for a synthetic font path.
// Must be called after RegisterFontFace with the path it returned.
// A zero MetricsOverride (all-nil fields) is a no-op. Mirrors the
// MetricsOverriddenFontData factory path in Blink's SimpleFontData —
// applying overrides at font-data creation time rather than at metric-
// query time (simple_font_data.cc:253-257 @
// SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func (fr *FontRegistry) SetFontFaceOverride(path string, mo MetricsOverride) {
	if mo.Ascent == nil && mo.Descent == nil && mo.LineGap == nil {
		return
	}
	fr.mu.Lock()
	if fr.overridesByPath == nil {
		fr.overridesByPath = make(map[string]MetricsOverride)
	}
	fr.overridesByPath[path] = mo
	fr.mu.Unlock()
}

// SetUnicodeRanges stores the unicode-range descriptor for a font face,
// identified by the synthetic path returned by RegisterFontFace. A nil/empty
// ranges slice is a no-op (nil means "all codepoints" — the default).
// Mirrors Blink's UnicodeRangeSet stored per CSSFontFace (core/css/css_font_face.h
// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func (fr *FontRegistry) SetUnicodeRanges(path string, ranges []css.UnicodeRange) {
	if len(ranges) == 0 {
		return
	}
	synthPath := path
	fr.mu.Lock()
	defer fr.mu.Unlock()
	for i := range fr.entries {
		if fr.entries[i].path() == synthPath {
			fr.entries[i].UnicodeRanges = ranges
			return
		}
	}
}

// LookupForCodepoint returns the synthetic path for a font matching the given
// family, weight, and style that also covers the given codepoint (per the
// unicode-range descriptor). Skips entries whose unicode-range excludes cp.
// Falls back to LookupWithPolicy when no codepoint restriction is needed
// (cp == 0). Mirrors Blink's CSSSegmentedFontFace::FontDataForCharacter and
// FontFallbackIterator primary-font selection (core/css/css_segmented_font_face.cc
// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func (fr *FontRegistry) LookupForCodepoint(family string, cp rune, bold, italic bool, synthStyle css.FontSynthesisStyleValue) string {
	if fr == nil {
		return ""
	}
	if cp == 0 {
		return fr.LookupWithPolicy(family, bold, italic, synthStyle)
	}
	return fr.lookupFace(family, bold, italic, synthStyle, func(e *bufferEntry) bool {
		return css.CoversCodepoint(e.UnicodeRanges, cp)
	}, anyFontFace)
}

// SetFontFamilyOverride stores metric overrides keyed by family name (lowercase).
// Used when RegisterFontFace fails (URL unavailable) but a local/system font
// serves the family — ensures the override is applied even when the fontPath
// is the system path rather than the synthetic web-font path.
func (fr *FontRegistry) SetFontFamilyOverride(family string, mo MetricsOverride) {
	if mo.Ascent == nil && mo.Descent == nil && mo.LineGap == nil {
		return
	}
	lf := strings.ToLower(family)
	fr.mu.Lock()
	if fr.overridesByFamily == nil {
		fr.overridesByFamily = make(map[string]MetricsOverride)
	}
	fr.overridesByFamily[lf] = mo
	fr.mu.Unlock()
}

// MetricsOverrideForPath returns the MetricsOverride stored for path, or a
// zero MetricsOverride (all-nil fields) if none was registered. Used by the
// Font*FromFont family in measure.go to intercept metric values above openFont.
//
// When no path-keyed override is found, falls back to a family-keyed lookup
// using the family name extracted from the path (e.g. "ahem" from
// "/.../fonts/Ahem.ttf"). This covers the case where the @font-face URL fetch
// failed and the system font is used instead of the synthetic web-font path.
func (fr *FontRegistry) MetricsOverrideForPath(path string) MetricsOverride {
	if fr == nil {
		return MetricsOverride{}
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if mo, ok := fr.overridesByPath[path]; ok {
		return mo
	}
	// Fallback: look up by family extracted from the path. Supports the case
	// where the @font-face fetch failed and the system font path is used.
	if fr.overridesByFamily != nil {
		family, _ := FontPathToFamilyVariant(path)
		if mo, ok := fr.overridesByFamily[strings.ToLower(family)]; ok {
			return mo
		}
	}
	return MetricsOverride{}
}

// IsDeclared returns true if any @font-face rule named this family — even if
// the underlying fetch failed. Used by font matching to distinguish a missing
// webfont (synthesis-eligible) from a system family (synthesis-irrelevant).
func (fr *FontRegistry) IsDeclared(family string) bool {
	if fr == nil {
		return false
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	_, ok := fr.declaredFamilies[strings.ToLower(family)]
	return ok
}

// Lookup returns the synthetic path for a font matching the given family,
// weight, and style. Returns "" if no match is found.
//
// Equivalent to [LookupWithPolicy] with `synthStyle = css.FontSynthesisStyleAuto`
// — i.e. italic↔oblique fallback is allowed per CSS Fonts 4 §6.6 default.
func (fr *FontRegistry) Lookup(family string, bold, italic bool) string {
	return fr.LookupWithPolicy(family, bold, italic, css.FontSynthesisStyleAuto)
}

// LookupWithPolicy returns the synthetic path for a font matching the given
// family, weight, and style, respecting the CSS Fonts 4 §6.6
// `font-synthesis-style` policy at the matcher.
//
//	auto         — italic↔oblique substitution allowed (matches Blink at SHA
//	               4883d11fef4a8713e32cd582ecef6dc5457c8c3f, where
//	               FontSelectionAlgorithm::StyleDistance treats italic/oblique
//	               as a continuous range above kItalicThreshold).
//	none         — same as auto for matcher purposes (none forbids 12° skew
//	               synthesis only, not face substitution; §6.6 spec).
//	oblique-only — italic request must NOT match an oblique-declared face;
//	               fall through to the family's normal face (or no match).
//	               No Blink analog at the pinned SHA — implemented per spec
//	               directly.
//
// Returns "" if no match is found.
func (fr *FontRegistry) LookupWithPolicy(family string, bold, italic bool, synthStyle css.FontSynthesisStyleValue) string {
	if fr == nil {
		return ""
	}
	return fr.lookupFace(family, bold, italic, synthStyle, anyFontFace, containsSpace)
}

// anyFontFace accepts every face.
func anyFontFace(*bufferEntry) bool { return true }

// containsSpace reports whether e's unicode-range contains U+0020, the
// character Blink determines a family's primary font with
// (FontFallbackList::PrimarySimpleFontDataWithSpace,
// platform/fonts/font_fallback_list.h:73-83 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func containsSpace(e *bufferEntry) bool { return css.CoversCodepoint(e.UnicodeRanges, ' ') }

// lookupFace is the matcher behind LookupWithPolicy and LookupForCodepoint:
// it tries the tiers below in order over the family's faces that covers
// accepts, and returns the path of the face the first tier with a match
// selects (lastEqualFace, with prefers), "" if none has one.
//
// LookupForCodepoint gates on the character with covers. LookupWithPolicy
// has no character: it asks for the family's primary font, the face Blink
// finds for a space (SegmentedFontData::FontDataForCharacter from
// FontFallbackList::DeterminePrimarySimpleFontDataCore,
// platform/fonts/font_fallback_list.cc:88-115 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), by passing containsSpace as
// prefers. Blink skips a family none of whose faces contains the space
// (:110); this lookup has no coverage gate — its callers have no character
// to gate on and a family restricted to other characters must still answer
// — so such a family gives its last declared face, as FontDataForCharacter
// itself falls back to faces_[0] (segmented_font_data.cc:39).
func (fr *FontRegistry) lookupFace(family string, bold, italic bool, synthStyle css.FontSynthesisStyleValue, covers, prefers func(*bufferEntry) bool) string {
	fr.mu.Lock()
	defer fr.mu.Unlock()

	lowerFamily := strings.ToLower(family)
	targetWeight := "normal"
	if bold {
		targetWeight = "bold"
	}
	styled := func(style string) func(*bufferEntry) bool {
		return func(e *bufferEntry) bool { return e.Weight == targetWeight && e.Style == style }
	}

	var tiers []func(*bufferEntry) bool
	switch {
	case !italic:
		// The exact (weight, style), then any face of the family.
		tiers = []func(*bufferEntry) bool{styled("normal"), anyFontFace}
	case synthStyle == css.FontSynthesisStyleObliqueOnly:
		// An italic-declared face always wins. Without one, oblique faces
		// stay out — the family-only tier would otherwise bring back the
		// italic→oblique substitution the policy forbids: prefer a
		// normal-style face, else any non-oblique one.
		tiers = []func(*bufferEntry) bool{
			styled("italic"),
			func(e *bufferEntry) bool { return e.Style == "normal" },
			func(e *bufferEntry) bool { return e.Style != "oblique" },
		}
	default:
		// An italic-declared face wins over an oblique one, an oblique one
		// over the rest of the family.
		tiers = []func(*bufferEntry) bool{styled("italic"), styled("oblique"), anyFontFace}
	}
	for _, tier := range tiers {
		if path, ok := fr.lastEqualFace(func(e *bufferEntry) bool {
			return e.Family == lowerFamily && covers(e) && tier(e)
		}, prefers); ok {
			return path
		}
	}
	return ""
}

// lastEqualFace returns the path of the face a tier selects: the first
// entry match accepts names the (weight, style) the tier settles on, and
// the last entry match accepts with that weight and style is the face —
// the last of them prefers accepts, when it accepts any.
// Faces of one family that agree in weight and style are equal to this
// matcher, and among equals the last declared wins. Blink keeps one
// CSSSegmentedFontFace per (family, FontSelectionCapabilities)
// (FontFaceCache::CapabilitiesSet, core/css/font_face_cache.h:72-83);
// CSSSegmentedFontFace::GetFontData appends its faces with
// font_faces_->ForEachReverse (core/css/css_segmented_font_face.cc:125-136)
// and SegmentedFontData::FontDataForCharacter returns the first of them
// that contains the character (platform/fonts/segmented_font_data.cc:
// 33-40) — "later defined unicode-range faces override previously defined
// ones" (css_segmented_font_face.cc:161-163). All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// Blink's buckets are keyed by the full capabilities (width, slope and
// weight ranges) and FontSelectionAlgorithm chooses the bucket; louis14
// keeps bold-or-not and the style keyword only, so faces that differ in
// font-stretch or in numeric weight are equals here and the last declared
// one wins where Blink would pick the nearest.
//
// fr.mu must be held.
func (fr *FontRegistry) lastEqualFace(match, prefers func(*bufferEntry) bool) (string, bool) {
	first := -1
	for i := range fr.entries {
		if match(&fr.entries[i]) {
			first = i
			break
		}
	}
	if first < 0 {
		return "", false
	}
	selected := &fr.entries[first]
	var last *bufferEntry
	for i := len(fr.entries) - 1; i >= first; i-- {
		e := &fr.entries[i]
		if e.Weight != selected.Weight || e.Style != selected.Style || !match(e) {
			continue
		}
		if prefers(e) {
			return e.path(), true
		}
		if last == nil {
			last = e
		}
	}
	return last.path(), true
}

// ApplyTo registers every buffer in this registry with the given TextLayout.
// Idempotent — re-applying replaces any prior registration on the layout's
// underlying provider with the same (registered family, variant) key.
func (fr *FontRegistry) ApplyTo(tl textshape.TextLayout) error {
	if fr == nil || tl == nil {
		return nil
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	for _, e := range fr.entries {
		if err := registerFontBuffer(tl, e.registeredFamily, e.Variant, e.Data); err != nil {
			return fmt.Errorf("RegisterBuffer(%s, %d): %w", e.Family, e.Variant, err)
		}
	}
	return nil
}

// syntheticFontPath returns a basename-style path that FontPathToFamilyVariant
// can round-trip back to (family, variant). The path is not a real filesystem
// location; the GlyphProvider's registered map resolves the family+variant
// without ever opening the file.
func syntheticFontPath(family string, variant int32) string {
	return family + "-" + textshape.VariantToStyle(variant) + ".ttf"
}

// normalizeWeight converts CSS font-weight values to "normal" or "bold".
func normalizeWeight(w string) string {
	w = strings.TrimSpace(w)
	switch w {
	case "bold", "700", "800", "900":
		return "bold"
	default:
		return "normal"
	}
}

// normalizeStyleVerbatim canonicalizes a CSS @font-face `font-style`
// descriptor to one of `"normal"`, `"italic"`, or `"oblique"`. Unlike the
// shaping-time `BoolsToVariant` axis, this keeps italic and oblique
// distinct so the matcher can implement CSS Fonts 4 §6.6
// `font-synthesis-style: oblique-only` (block italic→oblique substitution).
// Anything else collapses to `"normal"` (we don't yet honor angle-bearing
// oblique declarations like `oblique 30deg`).
func normalizeStyleVerbatim(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	// Tolerate `oblique <angle>` syntax — anything starting with `oblique`
	// is treated as `oblique` for matcher purposes.
	if strings.HasPrefix(s, "oblique") {
		return "oblique"
	}
	switch s {
	case "italic":
		return "italic"
	default:
		return "normal"
	}
}

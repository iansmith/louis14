package text

import (
	"crypto/sha256"
	"fmt"
	"log"
	"math"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text/fontselection"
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

// bufferEntry is one face of a family: a fetched @font-face buffer with the
// descriptors of the rule that declared it — Blink's FontFace with its
// CSSFontFace. The buffer is registered with the underlying
// [textshape.GlyphProvider] via [FontRegistry.ApplyTo] so layout-time and
// render-time text shaping can resolve the font without filesystem I/O.
type bufferEntry struct {
	Family  string
	Variant int32
	Data    []byte

	// capabilities is the face's FontFace::GetFontSelectionCapabilities
	// (css.FontFaceRule.GetFontSelectionCapabilities): the widths, slopes
	// and weights its font-stretch, font-style and font-weight descriptors
	// declare. Faces of one family with equal capabilities are one of
	// Blink's CSSSegmentedFontFace buckets (lookupFace).
	capabilities fontselection.FontSelectionCapabilities

	// oblique records a font-style descriptor of `oblique` rather than
	// `italic`. Blink does not keep the difference (both are
	// kItalicSlopeValue); CSS Fonts 4 §6.6 font-synthesis-style:
	// oblique-only, which must not let an italic request take an oblique
	// face, needs it.
	oblique bool

	// UnicodeRanges holds the unicode-range descriptor, nil meaning all
	// codepoints: CSSFontFace::Ranges (core/css/css_font_face.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	UnicodeRanges []css.UnicodeRange // nil = all codepoints

	// variationSettings is the font-variation-settings descriptor:
	// FontFace::GetFontVariationSettings (core/css/font_face.cc:1130 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1195 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	variationSettings []css.FontVariationAxis
	// axes are the font's variation axes, nil when it has none.
	axes []variationAxis

	// registeredFamily is the name Data is registered under with the
	// GlyphProvider (registeredFontFamily).
	registeredFamily string
	// unadjustedFamily is the name Data is registered under without the
	// face's size-adjust descriptor, for the styles the descriptor has no
	// effect in (FontConfig.WithFontSizeAdjust); "" for a face without the
	// descriptor, whose registeredFamily is that name.
	unadjustedFamily string
}

// path is the synthetic path of the entry's face: the path Lookup returns,
// which FontPathToFamilyVariant maps back to the (family, variant) the
// buffer is registered under.
func (e *bufferEntry) path() string {
	return syntheticFontPath(e.registeredFamily, e.Variant)
}

// unadjustedPath is path for the face without its size-adjust descriptor.
func (e *bufferEntry) unadjustedPath() string {
	if e.unadjustedFamily == "" {
		return e.path()
	}
	return syntheticFontPath(e.unadjustedFamily, e.Variant)
}

// registeredFamilies are the names e's data is registered under.
func (e *bufferEntry) registeredFamilies() []string {
	if e.unadjustedFamily == "" {
		return []string{e.registeredFamily}
	}
	return []string{e.registeredFamily, e.unadjustedFamily}
}

// registeredFontFamily returns the name a face of the given (lowercased)
// family is registered under with the GlyphProvider: the family and a hash
// of what makes the face's font data — the font's bytes and the descriptors
// applied to the data (metric overrides, size-adjust, font-feature-settings). The
// provider keys its buffers and its opened fonts by (family, variant), and
// louis14's font, measurement and typeface caches, like the registry's own
// per-path descriptors, are keyed by the synthetic path made of them, so
// the name must stand for one font data: under the bare family, a rule that
// gave the family another file (a script replacing the rule, or a later
// document in the process) kept opening and measuring the first file, and
// two rules naming one file shared one set of overrides. The family is
// escaped, as it may have any character, also one that means something else in
// a path: "/" or a separator of a varied or a sized path.
//
// No Blink analog: a Blink FontFace owns its font data and
// CSSFontFace::GetFontData applies its descriptors to it
// (core/css/css_font_face.cc:149-151), and the document's FontFaceCache is
// keyed by the rule, so no name stands for a font data
// (ScopedStyleResolver::AddFontFaceRules,
// core/css/resolver/scoped_style_resolver.cc:83-105). Both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func registeredFontFamily(family string, data []byte, face css.FontFaceRule) string {
	h := sha256.New()
	h.Write(data)
	for _, override := range []*float64{face.AscentOverride, face.DescentOverride, face.LineGapOverride, face.SizeAdjust} {
		if override == nil {
			fmt.Fprint(h, "|normal")
		} else {
			fmt.Fprintf(h, "|%v", *override)
		}
	}
	fmt.Fprintf(h, "|%s", face.FeatureSettings)
	return fmt.Sprintf("%s.%x", url.PathEscape(family), h.Sum(nil)[:8])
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
	// hasVariableFace is whether a face's font has variation axes.
	hasVariableFace atomic.Bool
}

// NewFontRegistry creates a new FontRegistry.
func NewFontRegistry() *FontRegistry {
	return &FontRegistry{}
}

// metricsOverrideOf returns face's ascent-, descent- and line-gap-override
// descriptors.
func metricsOverrideOf(face css.FontFaceRule) MetricsOverride {
	return MetricsOverride{Ascent: face.AscentOverride, Descent: face.DescentOverride, LineGap: face.LineGapOverride}
}

// faceSizeAdjust is the size-adjust descriptor of a registered face.
type faceSizeAdjust struct {
	ratio float64
	// unadjustedPath is the path of the face without the descriptor.
	unadjustedPath string
}

// sizeAdjustByPath maps the synthetic path of a registered face to its
// size-adjust descriptor and its path without it. It is the process's and not
// a registry's because the path alone names the font data with its descriptors
// applied (registeredFontFamily hashes size-adjust into it), and the fonts
// opened by path (openFont, the renderer's openFont) are the process's too.
var sizeAdjustByPath sync.Map // string → faceSizeAdjust

// EffectiveFontSize is the size the font at fontPath is instantiated at for
// a style whose font size is fontSize: fontSize times the size-adjust
// descriptor of the @font-face that registered the path, fontSize itself
// for any other font. Every glyph and metric of the face scales with it;
// the style's own font size (em) does not. Mirrors
// FontDescription::EffectiveFontSize (platform/fonts/font_description.cc:
// 271-282) reading the adjusted size FontDescription::
// SizeAdjustedFontDescription sets, ComputedSize() * size_adjust (:292-306),
// which CSSFontFace::GetFontData applies before it asks its source for the
// font data (core/css/css_font_face.cc:141-145), all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// SizeAdjustedFontDescription leaves the size alone when the style has a
// font-size-adjust other than none (:297-298). louis14 passes a font to its
// measuring and painting functions as a path and a size, without the
// description, so such a style's fonts are resolved to the faces' paths
// without the descriptor instead (FontConfig.WithFontSizeAdjust).
//
// For a sized path (sizedFontPath) the size asked for is first taken to the
// font's own, in the proportion of the path's two sizes. The proportion is
// taken from the size asked for and the adjusted size to the pixel: the
// renderer asks for its fonts by their sizes rounded (textshape opens them
// so), and layout and paint are to get one size for one font.
func EffectiveFontSize(fontPath string, fontSize float64) float64 {
	if path, size, adjustedSize, ok := splitSizedFontPath(fontPath); ok {
		fontPath = path
		fontSize = size * (math.Round(fontSize) / math.Round(adjustedSize))
	}
	if sizeAdjust, ok := sizeAdjustByPath.Load(baseFontPath(fontPath)); ok {
		fontSize *= sizeAdjust.(faceSizeAdjust).ratio
	}
	return fontSize
}

// withoutSizeAdjust returns the path of the font at fontPath, which has no
// sizes (UnsizedFontPath), without the size-adjust descriptor of its face, and
// at the same variation position.
func withoutSizeAdjust(fontPath string) string {
	base := baseFontPath(fontPath)
	if sizeAdjust, ok := sizeAdjustByPath.Load(base); ok {
		return sizeAdjust.(faceSizeAdjust).unadjustedPath + fontPath[len(base):]
	}
	return fontPath
}

// sizedPathSeparator precedes each of the two sizes of a sized path.
const sizedPathSeparator = "\x1d"

// sizedFontPath returns the path that stands for the font at fontPath
// instantiated at size where adjustedSize, the style's, is asked for.
// font-size-adjust sizes some fonts of a list by their own aspect values, and
// louis14 passes a font to its measuring and painting functions as a path and
// the one size of the style, where Blink passes a SimpleFontData, whose
// FontPlatformData has its own size. The font is the same one: what is looked
// up by path ignores the sizes (UnsizedFontPath, baseFontPath),
// EffectiveFontSize applies them.
func sizedFontPath(fontPath string, size, adjustedSize float64) string {
	return fmt.Sprintf("%s%s%g%s%g", fontPath, sizedPathSeparator, size, sizedPathSeparator, adjustedSize)
}

// splitSizedFontPath returns the path and the two sizes of a sized path, and
// false for any other.
func splitSizedFontPath(fontPath string) (path string, size, adjustedSize float64, ok bool) {
	path, sizes, ok := strings.Cut(fontPath, sizedPathSeparator)
	if !ok {
		return path, 0, 0, false
	}
	first, second, _ := strings.Cut(sizes, sizedPathSeparator)
	size, sizeErr := strconv.ParseFloat(first, 64)
	adjustedSize, adjustedErr := strconv.ParseFloat(second, 64)
	return path, size, adjustedSize, sizeErr == nil && adjustedErr == nil
}

// IsSizedFontPath reports whether fontPath is a sized path (sizedFontPath).
func IsSizedFontPath(fontPath string) bool {
	return strings.Contains(fontPath, sizedPathSeparator)
}

// UnsizedFontPath is the path of the font a sized path stands for, at its
// variation position if it has one.
func UnsizedFontPath(fontPath string) string {
	path, _, _ := strings.Cut(fontPath, sizedPathSeparator)
	return path
}

// RegisterFontFace fetches face's font from srcURL, decodes it (decodeWebFont),
// and adds it to face's family with face's descriptors: its
// FontSelectionCapabilities, unicode-range, metric overrides and
// font-feature-settings (Blink's FontFace::Create from a StyleRuleFontFace,
// added by FontFaceCache::Add, core/css/font_face_cache.cc:46-53 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Returns the face's synthetic
// path, which round-trips through FontPathToFamilyVariant back to the name
// and variant the buffer is registered under.
func (fr *FontRegistry) RegisterFontFace(face css.FontFaceRule, srcURL string, fetcher FontFetcher) (string, error) {
	if fetcher == nil {
		return "", fmt.Errorf("no font fetcher available")
	}

	// Use the lowercase family throughout: Lookup matches entries by it, and
	// the name the buffer is registered under is built from it, so that
	// FontPathToFamilyVariant round-trips the entry's path back to the
	// provider's registered family whatever case the caller's family name
	// has (e.g. "Ahem").
	lowerFamily := strings.ToLower(face.Family)

	// Record the declared family before attempting the fetch. Even if the
	// fetch fails, the family was named by a @font-face rule and the font
	// matching algorithm must treat lookups for it as a webfont request, not
	// a system fallback. This is what gates font-synthesis-none correctly
	// when the declared face fails to load.
	fr.mu.Lock()
	if fr.declaredFamilies == nil {
		fr.declaredFamilies = make(map[string]struct{})
	}
	fr.declaredFamilies[lowerFamily] = struct{}{}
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

	capabilities := face.GetFontSelectionCapabilities()
	entry := bufferEntry{
		Family: lowerFamily,
		// The variant only names the buffer with the provider; which face
		// serves a request is the capabilities' business.
		Variant: textshape.BoolsToVariant(
			fontselection.IsFontWeightBold(capabilities.Weight.Minimum),
			fontselection.IsItalic(capabilities.Slope.Maximum)),
		Data:              data,
		capabilities:      capabilities,
		oblique:           face.IsObliqueStyle(),
		UnicodeRanges:     face.UnicodeRanges,
		variationSettings: face.VariationSettings,
		registeredFamily:  registeredFontFamily(lowerFamily, data, face),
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
	if face.SizeAdjust != nil {
		unadjusted := face
		unadjusted.SizeAdjust = nil
		entry.unadjustedFamily = registeredFontFamily(lowerFamily, data, unadjusted)
	}
	for _, registered := range entry.registeredFamilies() {
		if err := registerFontBuffer(CurrentProvider(), registered, entry.Variant, data); err != nil {
			return "", fmt.Errorf("RegisterBuffer(%s): %w", lowerFamily, err)
		}
	}
	path := entry.path()
	entry.axes = typefaceForPath(path).axes
	if face.SizeAdjust != nil {
		sizeAdjustByPath.Store(path, faceSizeAdjust{*face.SizeAdjust, entry.unadjustedPath()})
	}
	fr.mu.Lock()
	fr.entries = append(fr.entries, entry)
	if len(entry.axes) > 0 {
		fr.hasVariableFace.Store(true)
	}
	// A path stands for the font data with these descriptors applied
	// (registeredFontFamily), so they are the path's.
	mo, settings := metricsOverrideOf(face), parseFontFeatureSettingsDescriptor(face)
	for _, p := range []string{path, entry.unadjustedPath()} {
		if mo.Ascent != nil || mo.Descent != nil || mo.LineGap != nil {
			if fr.overridesByPath == nil {
				fr.overridesByPath = make(map[string]MetricsOverride)
			}
			fr.overridesByPath[p] = mo
		}
		if len(settings) > 0 {
			if fr.featureSettingsByPath == nil {
				fr.featureSettingsByPath = make(map[string][]textshape.FontFeature)
			}
			fr.featureSettingsByPath[p] = settings
		}
	}
	fr.mu.Unlock()

	return path, nil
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
// descriptors (RegisterFontFace). Mirrors StyleEngine::AddUserFontFaceRules
// (core/css/style_engine.cc:3612-3629 @
// 5992657f556bcd9d207a4aca187488462f027cab), which creates a FontFace per
// rule and adds it to the FontFaceCache. A face none of whose srcs loads is logged
// and skipped, but its metric overrides are kept by family so a local font
// serving that family still gets them.
func (fr *FontRegistry) AddUserFontFaceRules(faces []css.FontFaceRule, fetcher FontFetcher) {
	for _, face := range faces {
		// Try each src in order until one loads, as Blink's
		// CSSFontFace::FontLoaded drops a failed source and loads the next
		// (core/css/css_font_face.cc:76-91 @
		// 5992657f556bcd9d207a4aca187488462f027cab).
		loaded := false
		for _, src := range face.Src {
			if _, err := fr.RegisterFontFace(face, src.URL.Data.Absolute, fetcher); err != nil {
				log.Printf("font-face: %v", err)
				continue
			}
			loaded = true
			break
		}
		if !loaded {
			fr.SetFontFamilyOverride(face.Family, metricsOverrideOf(face))
		}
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
	return fr.featureSettingsByPath[baseFontPath(path)]
}

// LookupForCodepoint returns the path of the face of family that serves
// request and whose unicode-range contains cp, "" when the family has no
// face or its faces for the request do not contain cp — Blink then goes on
// to the next family (lookupFace). cp == 0 asks without a character
// (LookupWithPolicy).
func (fr *FontRegistry) LookupForCodepoint(family string, cp rune, request fontselection.FontSelectionRequest, synthStyle css.FontSynthesisStyleValue) string {
	if fr == nil {
		return ""
	}
	return fr.lookupFace(family, request, synthStyle, cp)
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
	path = baseFontPath(path)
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

// Lookup returns the path of the face of family that serves request, ""
// if the family has no face.
//
// Equivalent to [LookupWithPolicy] with `synthStyle = css.FontSynthesisStyleAuto`.
func (fr *FontRegistry) Lookup(family string, request fontselection.FontSelectionRequest) string {
	return fr.LookupWithPolicy(family, request, css.FontSynthesisStyleAuto)
}

// LookupWithPolicy returns the path of the face of family that serves
// request, "" if the family has no face (lookupFace). There is no
// character: the face is the family's primary font, the one Blink finds
// for a space.
func (fr *FontRegistry) LookupWithPolicy(family string, request fontselection.FontSelectionRequest, synthStyle css.FontSynthesisStyleValue) string {
	if fr == nil {
		return ""
	}
	return fr.lookupFace(family, request, synthStyle, 0)
}

// lookupFace is the matcher behind LookupWithPolicy and LookupForCodepoint.
// It is Blink's way from a family name and a FontDescription to a
// SimpleFontData, in three steps (paths under third_party/blink/renderer/,
// all @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//  1. FontFaceCache::Get (core/css/font_face_cache.cc:203-213): the
//     family's faces are binned by FontSelectionCapabilities
//     (CapabilitiesSet, core/css/font_face_cache.h:72-83), and
//     FontSelectionQueryResult::GetOrCreate (font_face_cache.cc:227-260)
//     runs FontSelectionAlgorithm over the bins for the best one — width,
//     then slope, then weight (fontselection.BestMatch).
//  2. CSSSegmentedFontFace::GetFontData
//     (core/css/css_segmented_font_face.cc:125-136) lists that bin's faces
//     in reverse, so a later declared face comes first: "later defined
//     unicode-range faces override previously defined ones" (:161-163).
//  3. SegmentedFontData::FontDataForCharacter
//     (platform/fonts/segmented_font_data.cc:33-40) takes the first of
//     them containing the character. When none does,
//     FontFallbackList::DeterminePrimarySimpleFontDataCore skips the
//     family (platform/fonts/font_fallback_list.cc:110): "" here.
//
// cp == 0 is a lookup without a character, which Blink does not have. It
// asks for the family's primary font, which Blink determines with a space
// (kSpace, FontFallbackList::PrimarySimpleFontDataWithSpace,
// platform/fonts/font_fallback_list.h:73-83): the last declared face of
// the bin containing U+0020.
// Its callers have no character to gate on and a family restricted to
// other characters must still answer, so a bin without such a face gives
// its last declared one, as FontDataForCharacter itself falls back to
// faces_[0] (segmented_font_data.cc:39).
//
// Two things here have no Blink analog, both for CSS Fonts 4 §6.6
// font-synthesis-style: oblique-only, which Blink does not implement at
// this commit:
//
//   - under oblique-only, an italic request does not consider a face
//     declared `oblique`;
//   - a face declared `oblique` and one declared `italic` are kept in
//     separate bins although their capabilities are equal, and of two
//     equally good bins the one not declared oblique is taken.
//
// Where bins are otherwise equally good the first declared wins; Blink
// walks a hash map there (fontselection.BestMatch).
func (fr *FontRegistry) lookupFace(family string, request fontselection.FontSelectionRequest, synthStyle css.FontSynthesisStyleValue, cp rune) string {
	faces := fr.segmentedFaces(family, request, synthStyle, false)
	if len(faces) == 0 {
		return ""
	}
	segmented := fontData{faces: faces, segmented: true}
	if cp == 0 {
		return segmented.FontDataForCharacter(kSpace)
	}
	if !segmented.ContainsCharacter(cp) {
		return ""
	}
	return segmented.FontDataForCharacter(cp)
}

// segmentedFaces returns the faces of family that serve request — steps 1
// and 2 of lookupFace: the faces of the best bin, a later declared face
// first, each with its unicode-range. Blink's SegmentedFontData of the
// family (CSSSegmentedFontFace::GetFontData,
// core/css/css_segmented_font_face.cc:125-136 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). nil when the family has no
// face. With hasSizeAdjust (FontConfig.WithFontSizeAdjust) the faces are the
// ones without their size-adjust descriptor.
func (fr *FontRegistry) segmentedFaces(family string, request fontselection.FontSelectionRequest, synthStyle css.FontSynthesisStyleValue, hasSizeAdjust bool) []FontDataForRangeSet {
	if fr == nil {
		return nil
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()

	lowerFamily := strings.ToLower(family)
	skipOblique := synthStyle == css.FontSynthesisStyleObliqueOnly && fontselection.IsItalic(request.Slope)

	// The candidates, one per face (faces of one bin are equal candidates,
	// which changes neither the bounds nor the choice): faces not declared
	// oblique first, so that BestMatch, which keeps the first of equally
	// good candidates, prefers them.
	var candidatesBuf [8]fontselection.FontSelectionCapabilities
	var entriesBuf [8]int
	candidates, entries := candidatesBuf[:0], entriesBuf[:0]
	for _, oblique := range [2]bool{false, true} {
		if oblique && skipOblique {
			break
		}
		for i := range fr.entries {
			if e := &fr.entries[i]; e.Family == lowerFamily && e.oblique == oblique {
				candidates = append(candidates, e.capabilities)
				entries = append(entries, i)
			}
		}
	}
	best := fontselection.BestMatch(request, candidates)
	if best < 0 {
		return nil
	}
	selected := &fr.entries[entries[best]]

	var faces []FontDataForRangeSet
	for i := len(fr.entries) - 1; i >= 0; i-- {
		e := &fr.entries[i]
		if e.Family != lowerFamily || !e.capabilities.Equal(selected.capabilities) || e.oblique != selected.oblique {
			continue
		}
		fontPath := e.path()
		if hasSizeAdjust {
			fontPath = e.unadjustedPath()
		}
		faces = append(faces, FontDataForRangeSet{fontPath: fontPath, ranges: e.UnicodeRanges, face: e})
	}
	return faces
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
	for i := range fr.entries {
		e := &fr.entries[i]
		for _, registered := range e.registeredFamilies() {
			if err := registerFontBuffer(tl, registered, e.Variant, e.Data); err != nil {
				return fmt.Errorf("RegisterBuffer(%s, %d): %w", e.Family, e.Variant, err)
			}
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

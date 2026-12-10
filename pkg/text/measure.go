package text

import (
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/text/csstest"
	"louis14/pkg/text/fontselection"

	"mazarin/textshape"
)

// DirectionRun describes a contiguous byte range within a text string that
// must be shaped with a specific HarfBuzz direction. Used by
// ShapeAdvancesMixed to handle multi-bidi-level inline runs as a single
// shaping pass.
type DirectionRun struct {
	Start int  // inclusive byte offset in the input text
	End   int  // exclusive byte offset
	RTL   bool // false=LTR/auto-detect, true=RTL
}

// measureCache caches text advance widths keyed on
// "text\x00fontSize\x00fontPath\x00features".
var measureCache sync.Map

// measureCacheKey keys a measurement by everything that shapes it. The
// feature list is part of the key as it is of Blink's ShapeCacheKey
// (core/layout/inline/inline_node.cc:171-177 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, font.GetFontFeatures()).
func measureCacheKey(text string, fontSize float64, fontPath string, features []textshape.FontFeature) string {
	key := fmt.Sprintf("%s\x00%.4f\x00%s\x00", text, fontSize, fontPath)
	if len(features) == 0 {
		return key
	}
	buf := make([]byte, 0, len(key)+8*len(features))
	buf = append(buf, key...)
	for _, f := range features {
		buf = append(buf, f.Tag[:]...)
		buf = binary.BigEndian.AppendUint32(buf, f.Value)
	}
	return string(buf)
}

// sharedLayout is the package-level TextLayout used for all measurement.
// Set via SetTextLayout (called by the renderer after creating its DrawContext)
// or lazily initialized on first use. Safe for concurrent use.
//
// sharedProvider is the GlyphProvider underneath sharedLayout. Tracked
// separately so the renderer can reuse the same provider when constructing
// its DrawContext — keeping @font-face RegisterBuffer entries visible to
// both layout-time and paint-time text shaping.
var (
	sharedLayout   textshape.TextLayout
	sharedProvider textshape.GlyphProvider
	sharedLayoutMu sync.Mutex
)

func getLayout() textshape.TextLayout {
	sharedLayoutMu.Lock()
	defer sharedLayoutMu.Unlock()
	if sharedLayout == nil {
		sharedProvider = textshape.NewDirectGlyphProvider(defaultFontsDir())
		sharedLayout = textshape.NewTextLayoutWithProvider(sharedProvider)
		registerVendoredFonts(sharedProvider)
	}
	return sharedLayout
}

// CurrentProvider returns the shared GlyphProvider, lazy-initializing it on
// first call. Renderers reuse this provider for their DrawContext so that
// @font-face buffers registered via [FontRegistry.RegisterFontFace] are
// visible at both layout time and paint time.
func CurrentProvider() textshape.GlyphProvider {
	sharedLayoutMu.Lock()
	defer sharedLayoutMu.Unlock()
	if sharedProvider == nil {
		sharedProvider = textshape.NewDirectGlyphProvider(defaultFontsDir())
		sharedLayout = textshape.NewTextLayoutWithProvider(sharedProvider)
		registerVendoredFonts(sharedProvider)
	}
	return sharedProvider
}

// registerVendoredFonts hooks the in-tree vendored WPT test font sets into
// the shared GlyphProvider. Replaces the legacy "install fonts system-wide"
// dance for the WPT CSSTest reftests in pkg/visualtest. Wired into the
// lazy-init paths so the registration happens exactly once, before any
// caller observes the provider — and after the provider exists so
// RegisterBuffer has somewhere to write.
func registerVendoredFonts(p textshape.GlyphProvider) {
	csstest.Register(p)
	for _, e := range csstest.Entries {
		registerTypeface(e.Family, e.Variant, e.Data)
	}
}

// SetTextLayout sets the shared TextLayout used for all text measurement.
// Must be called by the renderer after creating its DrawContext so that
// layout measurement and paint rendering share the same shape cache.
// Resets per-layout caches; the underlying GlyphProvider (with its
// @font-face registered map) is preserved across the swap.
func SetTextLayout(tl textshape.TextLayout) {
	sharedLayoutMu.Lock()
	sharedLayout = tl
	sharedLayoutMu.Unlock()
	fontIDCacheMu.Lock()
	fontIDCache = make(map[fontIDKey]textshape.FontMetrics)
	fontIDCacheMu.Unlock()
	measureCache = sync.Map{}
}

// fontIDCache caches (fontPath, sizeInt32) → FontMetrics to avoid re-opening fonts.
var (
	fontIDCache   = make(map[fontIDKey]textshape.FontMetrics)
	fontIDCacheMu sync.Mutex
)

type fontIDKey struct {
	path string
	size int32
}

// FontPathToFamilyVariant extracts a logical family name and variant from a
// font file path. For example:
//
//	"/.../AtkinsonHyperlegible-Bold.ttf" → ("AtkinsonHyperlegible", VariantBold)
//	"/.../Ahem.ttf" → ("Ahem", VariantRegular)
//
// Exported so other louis14 packages (e.g. render) translate paths to
// family+variant before calling DrawContext.OpenFont — otherwise IPC-only
// providers like mazzy fontsvc receive an unparseable path string as the
// "family" argument.
func FontPathToFamilyVariant(fontPath string) (string, int32) {
	base := filepath.Base(fontPath)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)

	variant := int32(textshape.VariantRegular)
	family := name

	if idx := strings.LastIndex(name, "-"); idx > 0 {
		suffix := strings.ToLower(name[idx+1:])
		family = name[:idx]
		switch suffix {
		case "bold":
			variant = textshape.VariantBold
		case "italic", "oblique":
			// Latin Modern fonts use "oblique" instead of "italic"
			// (e.g. lmsans10-oblique.otf is the italic variant).
			variant = textshape.VariantItalic
		case "bolditalic", "boldoblique":
			variant = textshape.VariantBoldItalic
		case "light":
			variant = textshape.VariantLight
		case "condensed":
			variant = textshape.VariantCondensed
		case "regular":
			variant = textshape.VariantRegular
		default:
			// Unknown suffix — treat entire name as family.
			family = name
		}
	}
	// Note: previously absolute paths were passed through as the family
	// argument so DirectGlyphProvider could resolve them via its
	// filepath.IsAbs() fallback. That coupled louis14 to filesystem-based
	// providers and broke IPC providers (e.g. mazzy fontsvc) which only
	// understand logical family names. Both providers now receive the
	// basename-derived family + variant. @font-face web fonts with
	// hash-style filenames lose the family-name hint here; provider-
	// specific registration (e.g. RegisterFontFace pushing the file into
	// the provider's index by basename) is the right fix for that case.
	return family, variant
}

// fontSlotsExhaustedMessage is what the error of
// textshape.DirectGlyphProvider.OpenFont contains when every one of its
// textshape.MaxFonts slots is taken; the provider exports no error value
// for it (TestOpenFontReportsExhaustedSlots holds the two together). A font
// opened for layout keeps its slot for the life of the process, and each
// registered @font-face file takes its own (registeredFontFamily).
//
// no Blink analog: Blink's font cache has no fixed number of slots.
const fontSlotsExhaustedMessage = "no free font slots"

// fontSlotsExhaustedOnce limits the report of exhausted slots to one per
// process: every font opened after the first failure fails the same way.
var fontSlotsExhaustedOnce sync.Once

// openFont returns the FontMetrics for the given path+size, opening it if needed.
// Returns zero FontMetrics with FontID=-1 on error; running out of the
// provider's font slots is logged, once.
func openFont(fontPath string, fontSize float64) textshape.FontMetrics {
	size := int32(math.Round(fontSize))
	key := fontIDKey{path: fontPath, size: size}
	fontIDCacheMu.Lock()
	defer fontIDCacheMu.Unlock()
	if m, ok := fontIDCache[key]; ok {
		return m
	}
	family, variant := FontPathToFamilyVariant(fontPath)
	metrics, err := getLayout().OpenFont(textshape.OpenFontRequest{
		Family:  family,
		Variant: variant,
		Size:    size,
	})
	if err != nil {
		if strings.Contains(err.Error(), fontSlotsExhaustedMessage) {
			fontSlotsExhaustedOnce.Do(func() {
				log.Printf("text: the font provider has no free font slots (textshape.MaxFonts = %d): family %q (%s) at %dpx and every font opened after it in this process is measured with estimated advances and not painted",
					textshape.MaxFonts, family, fontPath, size)
			})
		}
		return textshape.FontMetrics{FontID: -1}
	}
	fontIDCache[key] = metrics
	return metrics
}

// FontConfig holds paths to font files used for text measurement and rendering.
type FontConfig struct {
	Regular    string
	Bold       string
	Italic     string
	BoldItalic string
	Monospace  string
	MonoBold   string
	Ahem       string        // Special test font where all glyphs are 1em x 1em squares
	Registry   *FontRegistry // Optional web font registry for @font-face fonts
}

// DefaultFontsDir returns the fonts directory relative to this source file.
func DefaultFontsDir() string {
	return defaultFontsDir()
}

func defaultFontsDir() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "..", "fonts")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "fonts")
}

// DefaultFontConfig returns a FontConfig using the bundled Atkinson Hyperlegible fonts.
func DefaultFontConfig() FontConfig {
	dir := defaultFontsDir()
	return FontConfig{
		Regular:    filepath.Join(dir, "AtkinsonHyperlegible-Regular.ttf"),
		Bold:       filepath.Join(dir, "AtkinsonHyperlegible-Bold.ttf"),
		Italic:     filepath.Join(dir, "AtkinsonHyperlegible-Italic.ttf"),
		BoldItalic: filepath.Join(dir, "AtkinsonHyperlegible-BoldItalic.ttf"),
		Monospace:  filepath.Join(dir, "AtkinsonHyperlegibleMono-Regular.otf"),
		MonoBold:   filepath.Join(dir, "AtkinsonHyperlegibleMono-Bold.otf"),
		Ahem:       filepath.Join(dir, "Ahem.ttf"),
	}
}

// bundledFaceCapabilities are the four faces a bundled family has, indexed
// by bold (bit 0) and italic (bit 1): regular, bold, italic, bold italic.
var bundledFaceCapabilities = func() (faces [4]fontselection.FontSelectionCapabilities) {
	for i := range faces {
		faces[i] = fontselection.NormalCapabilities
		if i&1 != 0 {
			faces[i].Weight = fontselection.SingleValueRange(fontselection.BoldWeightValue)
		}
		if i&2 != 0 {
			faces[i].Slope = fontselection.SingleValueRange(fontselection.ItalicSlopeValue)
		}
	}
	return faces
}()

// bundledFaceFor returns which of a bundled family's four faces serves
// request, as the bold and italic flags FontPath and resolveBuiltinFamily
// take: the choice of FontSelectionAlgorithm (fontselection.BestMatch) among
// regular (400), bold (700), italic and bold italic, so 600 takes the bold
// face and 500 the regular one, as CSS font matching has it.
//
// no Blink analog: for a family that is not @font-face Blink hands the
// request to the platform font manager; louis14's bundled families are
// files, each with these four faces.
func bundledFaceFor(request fontselection.FontSelectionRequest) (bold, italic bool) {
	face := fontselection.BestMatch(request, bundledFaceCapabilities[:])
	return face&1 != 0, face&2 != 0
}

// FontPath returns the font path for the given style combination.
func (fc FontConfig) FontPath(bold, italic, mono, ahem bool) string {
	if ahem && fc.Ahem != "" {
		return fc.Ahem
	}
	if mono {
		if bold && fc.MonoBold != "" {
			return fc.MonoBold
		}
		if fc.Monospace != "" {
			return fc.Monospace
		}
	}
	if bold && italic && fc.BoldItalic != "" {
		return fc.BoldItalic
	}
	if bold {
		return fc.Bold
	}
	if italic && fc.Italic != "" {
		return fc.Italic
	}
	return fc.Regular
}

// FontPathForFamily returns the font path for a CSS font-family string.
//
// CSS Fonts 3 §5.4: when matching the declared family list fails completely
// (no name in the list resolves to a real face), the UA must fall back to the
// *initial value* of font-family — not to whatever font happens to be the
// FontConfig's default. Louis14's UA initial value is "serif" (set on the root
// in pkg/css/cascade.go applyUserAgentStyles), which maps to Liberation Serif.
// Mirroring Blink: third_party/blink/renderer/platform/fonts/font_selector.cc
// final fallback dispatches to the platform default ("Times New Roman"/serif)
// rather than to an arbitrary registered face.
//
// Exceptions:
//   - When the declared family is the Ahem test font (caller signals via
//     ahem=true, set by [css.Style.IsAhemFamily]), the WPT test suite expects
//     Ahem itself — route to fc.Ahem via fc.FontPath.
//   - Same for the "monospace" generic (mono=true via
//     [css.Style.IsMonospaceFamily]) — route to fc.Monospace.
//
// fc.FontPath is also the final safety net for non-CSS callers (bare
// text.MeasureText with no FontConfig serif binding).
func (fc FontConfig) FontPathForFamily(family string, request fontselection.FontSelectionRequest, mono, ahem bool) string {
	return fc.FontPathForFamilyWithSynthesis(family, request, mono, ahem, true, css.FontSynthesisStyleAuto)
}

// FontPathForFamilyWithSynthesis is FontPathForFamily plus per-aspect
// font-synthesis gates per CSS Fonts 4 §6.6.
//
// When a named family was declared via @font-face (Registry.IsDeclared true)
// but the actual face for the requested weight/style isn't available — either
// the registered face only has a different variant, or the fetch failed
// entirely — the spec treats any bold/italic file we'd pull from a fallback
// family as "synthesis". font-synthesis-weight: none and font-synthesis-style:
// none forbid that, so we suppress the corresponding flag before falling
// through to the UA default.
//
// `synthStyle` carries the three-valued CSS Fonts 4
// `font-synthesis-style` policy (auto / none / oblique-only). It controls
// both the in-family italic→oblique substitution (Registry.LookupWithPolicy)
// and the fallback-family suppression (none and oblique-only both forbid
// pulling italic glyphs from a different family).
//
// When the requested family was never declared (e.g. a generic family like
// `serif` or an unknown system family like `ui-serif`), the UA default's
// native bold/italic is *not* synthesis, so the gates do not apply. Mirrors
// Blink's font_description.cc `SynthesisAllowed*` predicates at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f, which gate the synthetic-bold /
// 12° skew application based on whether the matched face came from a real
// declaration that lacked the requested variant.
//
// Spec: https://drafts.csswg.org/css-fonts-4/#font-synthesis-weight
func (fc FontConfig) FontPathForFamilyWithSynthesis(family string, request fontselection.FontSelectionRequest, mono, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue) string {
	return fc.determinePrimarySimpleFontData(family, request, mono, ahem, synthBold, synthStyle, 0)
}

// FontPathForStrut returns the font path for the "first available font" per
// CSS Fonts 3 §5.4 — the first family whose @font-face unicode-range covers
// U+0020 (SPACE) — used when computing the strut (CSS 2.1 §10.8.1 root inline
// box). Blink's Font::PrimaryFont(), i.e.
// FontFallbackList::PrimarySimpleFontDataWithSpace
// (platform/fonts/font_fallback_list.h:73 @
// 5992657f556bcd9d207a4aca187488462f027cab); see
// determinePrimarySimpleFontData.
func (fc FontConfig) FontPathForStrut(family string, request fontselection.FontSelectionRequest, mono, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue) string {
	return fc.determinePrimarySimpleFontData(family, request, mono, ahem, synthBold, synthStyle, ' ')
}

// FontPathForCovering returns the font path for the first family in the list
// whose @font-face unicode-range covers cp (cp == 0: no coverage check). Used
// for per-run font selection in line-metric computation (InlineItemText) and
// for the per-probe primary fonts of the font-relative units (CreateFont).
// See determinePrimarySimpleFontData.
func (fc FontConfig) FontPathForCovering(family string, request fontselection.FontSelectionRequest, mono, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue, cp rune) string {
	return fc.determinePrimarySimpleFontData(family, request, mono, ahem, synthBold, synthStyle, cp)
}

// determinePrimarySimpleFontData walks the font-family list and returns the
// path of the first font that can serve lookupChar. Mirrors Blink's
// FontFallbackList::DeterminePrimarySimpleFontData(Core)
// (platform/fonts/font_fallback_list.cc:76/:87-140 @
// 5992657f556bcd9d207a4aca187488462f027cab): a registered (@font-face)
// family none of whose faces' unicode-range covers lookupChar is skipped, as
// Blink skips a SegmentedFontData that does not ContainsCharacter (:109);
// then the UA initial family (serif, Blink's -webkit-standard,
// font_fallback_list.cc:181) and fc.FontPath (the last-resort font, :191).
// The returned path stands in for Blink's SimpleFontData.
//
// Not ported: should_contain_glyph (:117), set only by
// PrimarySimpleFontDataForTabSize (font_fallback_list.h:104), so a covering
// font that lacks the probe glyph is selected, as in Blink, and handled
// downstream (simpleFontData.ZeroInlineSize, IdeographicAdvanceWidth);
// IsLoadingFallback (:125; louis14 loads
// @font-face synchronously); per-segment FontDataForCharacter: one path
// serves the whole lookup.
// lookupChar 0 is a louis14-only mode with no coverage gate
// (Registry.LookupForCodepoint without a character), used by paint
// and FontPathForFamilyWithSynthesis.
func (fc FontConfig) determinePrimarySimpleFontData(family string, request fontselection.FontSelectionRequest, mono, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue, lookupChar rune) string {
	bold, italic := bundledFaceFor(request)
	suppressBold := false
	suppressItalic := false
	for _, fam := range ParseFontFamilyList(family) {
		if fc.Registry != nil {
			// LookupForCodepoint returns the face FontSelectionAlgorithm
			// picks for the request among the family's faces, when it
			// contains lookupChar. A request the family has no exact face
			// for is served by its nearest one — louis14 doesn't apply a
			// synthetic-bold stroke, so that face is rendered as-is
			// regardless of the synthesis flag.
			if path := fc.Registry.LookupForCodepoint(fam, lookupChar, request, synthStyle); path != "" {
				return path
			}
			// Family was named by @font-face but its fetch failed entirely
			// (or no face covers lookupChar). Falling through to the next
			// family / UA default would mean "synthesizing" the requested
			// variant via a different physical face. CSS Fonts 4 §6.6:
			// suppress that selection when font-synthesis-weight /
			// font-synthesis-style is none. The `oblique-only` policy doesn't
			// carry into cross-family fallback suppression — that gate is
			// about cross-family synthesis, not in-family substitution.
			if fc.Registry.IsDeclared(fam) {
				if bold && !synthBold {
					suppressBold = true
				}
				if italic && synthStyle == css.FontSynthesisStyleNone {
					suppressItalic = true
				}
			}
		}
		if path := fc.resolveBuiltinFamily(fam, bold, italic); path != "" {
			return path
		}
	}
	// Matching failed (either nothing in the list resolved, or the list was
	// effectively empty after quote/whitespace stripping). Per CSS Fonts 3 §5.4
	// (C22), fall back to the UA initial value (serif). Skip for ahem/mono so
	// those test-font / generic-family requests stay routed to fc.Ahem /
	// fc.Monospace via fc.FontPath. Apply font-synthesis suppression (C04)
	// before delegating to the platform default path.
	fallbackBold := bold && !suppressBold
	fallbackItalic := italic && !suppressItalic
	if !ahem && !mono {
		if path := fc.resolveBuiltinFamily("serif", fallbackBold, fallbackItalic); path != "" {
			return path
		}
	}
	return fc.FontPath(fallbackBold, fallbackItalic, mono, ahem)
}

// ParseFontFamilyList splits a CSS `font-family` value into individual
// family names at commas outside string tokens (css.SplitTopLevelCommas), a
// quoted family as its string's unescaped value (css.CSSStringValue). Empty
// entries are dropped.
func ParseFontFamilyList(raw string) []string {
	var families []string
	for _, part := range css.SplitTopLevelCommas(raw) {
		fam := css.CSSStringValue(part)
		if fam != "" {
			families = append(families, fam)
		}
	}
	return families
}

func (fc FontConfig) resolveBuiltinFamily(family string, bold, italic bool) string {
	dir := defaultFontsDir()
	switch strings.ToLower(family) {
	case "helvetica", "helvetica neue", "arial",
		"liberation sans", "nimbus sans", "sans-serif":
		// Chrome's Linux sans-serif is Arial (IDS_SANS_SERIF_FONT_FAMILY,
		// chrome/app/resources/locale_settings_linux.grd:169-170 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which fontconfig's
		// 30-metric-aliases.conf binds to Liberation Sans on the wpt.fyi
		// runners (fonts-liberation, no Arial; wpt tools/docker/Dockerfile).
		return liberationPath(dir, "Sans", bold, italic)
	case "latin modern roman", "computer modern":
		return latinModernRomanPath(dir, bold, italic)
	case "times", "times new roman", "liberation serif", "serif":
		return liberationPath(dir, "Serif", bold, italic)
	case "courier", "courier new", "liberation mono", "monospace":
		return atkinsonMonoPath(dir, bold, italic)
	}
	// CSSTest vendored faces (pkg/text/csstest). Each registered family is
	// matched case-insensitively per CSS Fonts 3 §3.1 ("Font family names are
	// case-insensitive"). The synthetic path's basename, after
	// FontPathToFamilyVariant strips the extension, round-trips back to the
	// registered family string (the name has no `-` so the suffix-based
	// variant parser treats the whole basename as the family — a "Bold"
	// suffix inside a CSS family name must stay part of the family).
	for _, name := range csstest.Names() {
		if strings.EqualFold(family, name) {
			return filepath.Join(dir, name+".ttf")
		}
	}
	return ""
}

func latinModernRomanPath(dir string, bold, italic bool) string {
	switch {
	case bold && italic:
		return filepath.Join(dir, "lmroman10-bolditalic.otf")
	case bold:
		return filepath.Join(dir, "lmroman10-bold.otf")
	case italic:
		return filepath.Join(dir, "lmroman10-italic.otf")
	default:
		return filepath.Join(dir, "lmroman10-regular.otf")
	}
}

// liberationPath names a Liberation face file; style is "Sans" or "Serif".
func liberationPath(dir, style string, bold, italic bool) string {
	variant := "Regular"
	switch {
	case bold && italic:
		variant = "BoldItalic"
	case bold:
		variant = "Bold"
	case italic:
		variant = "Italic"
	}
	return filepath.Join(dir, "Liberation"+style+"-"+variant+".ttf")
}

func atkinsonMonoPath(dir string, bold, italic bool) string {
	switch {
	case bold && italic:
		return filepath.Join(dir, "AtkinsonHyperlegibleMono-BoldItalic.otf")
	case bold:
		return filepath.Join(dir, "AtkinsonHyperlegibleMono-Bold.otf")
	case italic:
		return filepath.Join(dir, "AtkinsonHyperlegibleMono-RegularItalic.otf")
	default:
		return filepath.Join(dir, "AtkinsonHyperlegibleMono-Regular.otf")
	}
}

// measureWidth returns the advance width of text for a given font path+size,
// using the shared TextLayout (HarfBuzz shaping) with a sync.Map cache.
func measureWidth(text string, fontSize float64, fontPath string, features []textshape.FontFeature) float64 {
	// font-size: 0 — all text has zero advance width.  This is an author
	// technique to collapse whitespace between inline-block elements.
	if fontSize == 0 {
		return 0
	}
	key := measureCacheKey(text, fontSize, fontPath, features)
	if v, ok := measureCache.Load(key); ok {
		return v.(float64)
	}
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		w := math.Round(float64(len(text)) * fontSize * 0.6)
		measureCache.Store(key, w)
		return w
	}
	adv, err := getLayout().MeasureText(textshape.ShapingParams{
		Text:     text,
		FontID:   m.FontID,
		Features: features,
	})
	var w float64
	if err != nil {
		w = math.Floor(float64(len(text)) * fontSize * 0.6)
	} else {
		// Return the exact sub-pixel advance (no rounding, no minimum).
		// Layout accumulates these as float64, so adjacent text boxes are
		// positioned at exact fractional-pixel boundaries. DrawText then
		// decomposes each box's X into floor(X) + frac(X)*64 as StartPenX,
		// producing glyph positions identical to a single combined run.
		// Zero-advance runs (e.g. a lone U+200B) measure 0, matching Blink
		// ShapeResult::Width — the old `w < 1 → 1` clamp was a leftover
		// make-it-visible guard from the pre-HarfBuzz gg measurement path
		// and made a floated ZWSP-only ::before 1px too wide (LOU-358).
		w = float64(adv) / 64.0
	}
	measureCache.Store(key, w)
	return w
}

// MeasureText measures the width and height of text with the given font and
// returns them as LayoutUnit values, snapped at this boundary using CEIL —
// the Blink ShapeResult::SnappedWidth analog (shape_result.h:
// `LayoutUnit::FromFloatCeil(width_)`). CEIL is the conservative direction
// for line-fit decisions: over-reporting is safe, under-reporting overflows
// the line box.
//
// Internal float64 accumulation is preserved (`measureWidth` keeps the
// HarfBuzz int32 26.6 / 64.0 path); the snap happens once at the public API
// boundary via `shapeWidthSnap` (= `layoutunit.FromFloat64Ceil`). Callers
// holding a float64 accumulator bridge with `.Float64()` (round-trips
// losslessly for exact-1/64-px values, which is what HarfBuzz produces, and
// for the math.Round-produced integer height).
//
// features is the OpenType feature list the text is shaped with —
// GetFontFeatures of its style, nil for HarfBuzz defaults — the same list
// paint shapes it with.
func MeasureText(text string, fontSize float64, fontPath string, features []textshape.FontFeature) (width, height layoutunit.LayoutUnit) {
	w := measureWidth(text, fontSize, fontPath, features)
	width = shapeWidthSnap(w)
	m := openFont(fontPath, fontSize)
	if m.FontID >= 0 && m.Height > 0 {
		height = layoutunit.FromFloat64Ceil(math.Round(float64(m.Height) / 64.0))
	} else {
		height = layoutunit.FromFloat64Ceil(math.Round(fontSize * 1.2))
	}
	return
}

// MeasureTextVertical returns the inline advance of text in a vertical writing
// mode. For upright text (the default for Ahem and CJK), each glyph advances
// by fontSize in the inline (vertical) direction. For sideways text, the
// inline advance equals the horizontal advance (rotated glyphs keep their
// horizontal width as the inline advance).
//
// CSS Writing Modes §5.1: text-orientation determines whether glyphs are
// upright or sideways. For now, this treats all characters as upright,
// which is correct for Ahem (1em × 1em squares) and CJK text.
func MeasureTextVertical(text string, fontSize float64, bold, italic, mono, ahem bool) (inlineAdvance, blockAdvance float64) {
	runeCount := utf8.RuneCountInString(text)
	// Upright: each glyph advances by fontSize in the inline direction.
	inlineAdvance = float64(runeCount) * fontSize
	// Block advance = font height (line thickness in the block direction).
	fontPath := DefaultFontConfig().FontPath(bold, italic, mono, ahem)
	m := openFont(fontPath, fontSize)
	if m.FontID >= 0 && m.Height > 0 {
		blockAdvance = math.Round(float64(m.Height) / 64.0)
	} else {
		blockAdvance = math.Round(fontSize * 1.2)
	}
	return
}

// FontAscent returns the font ascent in pixels for the given style.
func FontAscent(fontSize float64, bold, italic, mono, ahem bool) float64 {
	fontPath := DefaultFontConfig().FontPath(bold, italic, mono, ahem)
	return FontAscentFromFont(fontSize, fontPath, nil)
}

// FontAscentFromFont returns the font ascent in pixels for the given font path,
// rounded to the nearest integer. Matches Blink's int_ascent_ (lroundf in
// SimpleFontData::PlatformInit) so the strut/leading math produces integer-aligned
// line-box heights and stacked block containers don't accumulate sub-pixel drift.
//
// reg is the optional FontRegistry for looking up CSS Fonts 4 ascent-override
// values. nil is safe and leaves the native metric unchanged.
func FontAscentFromFont(fontSize float64, fontPath string, reg *FontRegistry) float64 {
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return math.Round(fontSize * 0.8)
	}
	if reg != nil {
		if mo := reg.MetricsOverrideForPath(fontPath); mo.Ascent != nil {
			// CSS Fonts 4 §6.1: ascent = ratio × fontSize, then integer-rounded
			// (mirrors Blink's PlatformInit int_ascent_ = lroundf(ascent_override × size)).
			return math.Round(*mo.Ascent * fontSize)
		}
	}
	return math.Round(float64(m.Ascent) / 64.0)
}

// FontDescentFromFont returns the font descent in pixels for the given font path,
// rounded to the nearest integer (positive value). See FontAscentFromFont for
// the rationale on integer rounding.
//
// reg is the optional FontRegistry for looking up CSS Fonts 4 descent-override
// values. nil is safe and leaves the native metric unchanged.
func FontDescentFromFont(fontSize float64, fontPath string, reg *FontRegistry) float64 {
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return math.Round(fontSize * 0.2)
	}
	if reg != nil {
		if mo := reg.MetricsOverrideForPath(fontPath); mo.Descent != nil {
			return math.Round(*mo.Descent * fontSize)
		}
	}
	return math.Round(float64(m.Descent) / 64.0)
}

// NormalizedTypoAscentAndDescent returns the em-height ascent and descent of
// the font at fontPath and fontSize for the alphabetic baseline, the ones
// ruby annotations and text-emphasis marks are laid out with: the OS/2
// sTypoAscender and -sTypoDescender normalized to sum to fontSize, else,
// failing those, the font metrics' unrounded ascent and descent normalized
// the same way. Mirrors SimpleFontData::NormalizedTypoAscentAndDescent /
// ComputeNormalizedTypoAscentAndDescent (platform/fonts/simple_font_data.cc:
// 339-393 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); callers handle the
// central baseline (fontSize/2 each) themselves. The CSS Fonts 4 overrides
// do not apply, as in Blink.
func NormalizedTypoAscentAndDescent(fontSize float64, fontPath string) (ascent, descent float64) {
	if t := typefaceForPath(fontPath); t.loaded && t.typoAscender > 0 {
		if a, d, ok := normalizedTypoAscentAndDescent(float64(t.typoAscender), float64(t.typoDescender), fontSize); ok {
			return a, d
		}
	}
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return fontSize * 0.8, fontSize * 0.2
	}
	a, d, _ := normalizedTypoAscentAndDescent(float64(m.Ascent)/64, float64(m.Descent)/64, fontSize)
	return a, d
}

// FontHeightFromFont returns the font's line spacing in pixels, the height
// of line-height: normal: the ascent, descent and line gap each rounded
// on its own, as Blink's SimpleFontData::PlatformInit sets it,
// lroundf(ascent) + lroundf(descent) + lroundf(line_gap)
// (platform/fonts/simple_font_data.cc:168-176 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The ascent and descent are
// the rounded ones FontAscentFromFont / FontDescentFromFont give
// (FontMetrics::AscentDescentWithHacks, font_metrics.cc:116-118).
//
// reg is the optional FontRegistry for looking up CSS Fonts 4 ascent-,
// descent- and line-gap-override values; an override replaces its term
// before rounding (PlatformInit's line_gap_override × size). nil is safe
// and leaves the native metrics unchanged.
func FontHeightFromFont(fontSize float64, fontPath string, reg *FontRegistry) float64 {
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return fontSize * 1.2
	}
	lineGap := float64(m.Height-m.Ascent-m.Descent) / 64.0
	if reg != nil {
		// CSS Fonts 4 §6.3: line-gap-override replaces the native line gap.
		if mo := reg.MetricsOverrideForPath(fontPath); mo.LineGap != nil {
			lineGap = *mo.LineGap * fontSize
		}
	}
	return FontAscentFromFont(fontSize, fontPath, reg) + FontDescentFromFont(fontSize, fontPath, reg) + math.Round(lineGap)
}

// FontXHeightFromFont returns the font's x-height in pixels at the given size,
// sourced from the OS/2 sxHeight metric exposed by [textshape.FontMetrics].
// Mirrors Blink's `FontMetrics::XHeight()` used by the CSS ex unit in
// third_party/blink/renderer/platform/fonts/font_metrics.h at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. Returns 0 when the font is
// unavailable or reports a zero x-height; callers fall back to a 0.5em
// heuristic.
func FontXHeightFromFont(fontSize float64, fontPath string) float64 {
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return 0
	}
	return float64(m.XHeight) / 64.0
}

// FontCapHeightFromFont returns the font's cap-height in pixels at the given
// size, sourced from the OS/2 sCapHeight metric. Mirrors Blink's
// `FontMetrics::CapHeight()`. Returns 0 when unavailable.
func FontCapHeightFromFont(fontSize float64, fontPath string) float64 {
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return 0
	}
	return float64(m.CapHeight) / 64.0
}

// ShapeAdvances shapes text with HarfBuzz and returns the cumulative advance
// through each byte offset as a Blink-parity ShapeCumulative pair (Start/End,
// floor/ceil snapped per shape_result.h SnappedStart/EndPositionForOffset).
// The Start and End slices each have length len(text)+1; index i holds the
// snapped position at which text[i:] begins within the shaped run. Index 0
// is always Zero; the final index equals the snapped MeasureText advance.
//
// Use ShapeCumulative.SnappedWidth(s, e) for the pair-of-positions read
// pattern that mirrors Blink's CachedWidth(start, end). Summing per-byte
// widths instead would accumulate up to N raw quanta over N clusters; the
// pair-of-positions form caps the rounding-drift error at 2 raw quanta total.
//
// This is used to recover per-item context-aware widths when multiple inline
// items share a shaping context (same font/style) — measure the concatenation
// once via this function, then slice by item byte-range to get each item's
// advance in context of its neighbors (including any cross-item kerning).
//
// Returns the zero ShapeCumulative and false on any shaping failure, so
// callers can fall back to standalone measurement. Clusters that don't map
// 1:1 to byte offsets (complex shaping, reordered glyphs, ligatures) are
// handled best-effort by attributing each glyph's advance to its cluster
// byte offset; offsets between cluster boundaries receive the most recent
// cluster's cumulative X.
func ShapeAdvances(textStr string, fontSize float64, fontPath string, features []textshape.FontFeature) (ShapeCumulative, bool) {
	cum, ok := shapeAdvancesFloat(textStr, fontSize, fontPath, features)
	if !ok {
		return ShapeCumulative{}, false
	}
	return shapeAdvancePairSnap(cum), true
}

// runeIndexToByteOffsets builds a slice mapping rune index → UTF-8 byte offset
// for s. The returned slice has length len([]rune(s))+1; element i is the byte
// offset of the i-th rune, and the final element equals len(s).
//
// mazzy's HarfBuzz shaper calls buf.AddRunes, so HarfBuzz cluster values are
// rune (codepoint) indices, not byte offsets. This mapping converts them back
// to byte offsets so the cumulative advance array is indexed by byte position.
func runeIndexToByteOffsets(s string) []int {
	nRunes := utf8.RuneCountInString(s)
	offsets := make([]int, nRunes+1)
	i := 0
	for bytePos := 0; bytePos < len(s); {
		offsets[i] = bytePos
		_, size := utf8.DecodeRuneInString(s[bytePos:])
		bytePos += size
		i++
	}
	offsets[nRunes] = len(s)
	return offsets
}

// shapeAdvancesFloat computes the per-byte cumulative-position float64 slice
// before snapping. Internal helper: the public ShapeAdvances wraps this with
// the FLOOR/CEIL snap pair at the boundary.
func shapeAdvancesFloat(textStr string, fontSize float64, fontPath string, features []textshape.FontFeature) ([]float64, bool) {
	if textStr == "" {
		return []float64{0}, true
	}
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return nil, false
	}
	run, err := getLayout().ShapeText(textshape.ShapingParams{
		Text:     textStr,
		FontID:   m.FontID,
		Features: features,
	})
	if err != nil {
		return nil, false
	}

	// mazzy returns g.Cluster as a rune (codepoint) index because AddRunes is
	// used. Convert to byte offsets so cum is indexed by byte position.
	runeOffsets := runeIndexToByteOffsets(textStr)
	nRunes := len(runeOffsets) - 1

	cum := make([]float64, len(textStr)+1)
	// Fill with -1 as sentinel to detect missing cluster samples.
	for i := range cum {
		cum[i] = -1
	}
	cum[0] = 0
	var x int32
	for _, g := range run.Glyphs {
		ri := int(g.Cluster)
		if ri >= 0 && ri <= nRunes {
			c := runeOffsets[ri]
			if c >= 0 && c <= len(textStr) && cum[c] < 0 {
				cum[c] = float64(x) / 64.0
			}
		}
		x += g.XAdvance
	}
	cum[len(textStr)] = float64(x) / 64.0
	// Forward-fill missing cluster boundaries with the last known cumulative X.
	// Offsets that fall inside a multi-byte cluster or between ligature parts
	// inherit the cluster-start position, which is the correct approximation
	// for byte ranges that don't land on a cluster boundary.
	last := 0.0
	for i, v := range cum {
		if v < 0 {
			cum[i] = last
		} else {
			last = v
		}
	}
	return cum, true
}

// ShapeAdvancesMixed shapes a text string composed of multiple bidi-direction
// runs and returns a per-byte cumulative advance map indexed by LOGICAL byte
// position, packaged as a Blink-parity ShapeCumulative pair (Start/End,
// floor/ceil snapped). For each direction run, the corresponding sub-string is
// shaped with the right HarfBuzz direction (LTR auto-detect or explicit RTL);
// per-byte cumulative advances are derived from glyphs sorted by cluster
// ascending so the returned slices are monotonically non-decreasing in byte
// index, regardless of internal RTL cluster ordering.
//
// Mirrors Blink's HarfBuzzShaper which runs once over the whole inline text
// run (segmenting by direction internally) and lets per-item layout slice
// advances from the unified shape result. Compared to calling ShapeAdvances
// independently per item, this avoids dropping cross-item kerning within a
// same-direction segment AND keeps sub-pixel residue consistent across
// bidi-level boundaries — the F1 root cause the css-writing-modes
// bidi-embed/override-006 tests hit.
//
// Empty `runs` is treated as a single LTR run over the whole text (degenerate
// case equivalent to ShapeAdvances). Returns the zero ShapeCumulative and
// false on any shaping failure.
func ShapeAdvancesMixed(textStr string, runs []DirectionRun, fontSize float64, fontPath string, features []textshape.FontFeature) (ShapeCumulative, bool) {
	cum, ok := shapeAdvancesMixedFloat(textStr, runs, fontSize, fontPath, features)
	if !ok {
		return ShapeCumulative{}, false
	}
	return shapeAdvancePairSnap(cum), true
}

// shapeAdvancesMixedFloat computes the per-byte cumulative-position float64
// slice for the bidi-mixed case before snapping.
func shapeAdvancesMixedFloat(textStr string, runs []DirectionRun, fontSize float64, fontPath string, features []textshape.FontFeature) ([]float64, bool) {
	if textStr == "" {
		return []float64{0}, true
	}
	if len(runs) == 0 {
		return shapeAdvancesFloat(textStr, fontSize, fontPath, features)
	}
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return nil, false
	}

	cum := make([]float64, len(textStr)+1)
	for i := range cum {
		cum[i] = -1
	}
	cum[0] = 0

	base := 0.0
	layout := getLayout()

	for _, r := range runs {
		if r.Start < 0 || r.End > len(textStr) || r.Start >= r.End {
			continue
		}
		subText := textStr[r.Start:r.End]

		params := textshape.ShapingParams{
			Text:     subText,
			FontID:   m.FontID,
			Features: features,
		}
		if r.RTL {
			params.Direction = textshape.RTL
		}

		result, err := layout.ShapeText(params)
		if err != nil {
			return nil, false
		}

		// mazzy returns g.Cluster as a rune (codepoint) index within subText.
		// Build a rune-index → byte-offset map so we can translate back.
		subRuneOffsets := runeIndexToByteOffsets(subText)
		subNRunes := len(subRuneOffsets) - 1

		// Accumulate (cluster, advance) pairs and sort by cluster ascending so
		// we can produce a logical-order prefix sum. For RTL output, glyphs are
		// emitted in descending cluster order; the sort restores logical order.
		type clusterEntry struct {
			cluster int
			advance int32
		}
		entries := make([]clusterEntry, 0, len(result.Glyphs))
		var totalAdvance int32
		for _, g := range result.Glyphs {
			ri := int(g.Cluster)
			if ri < 0 || ri > subNRunes {
				continue
			}
			// Convert rune index to byte offset within subText.
			c := subRuneOffsets[ri]
			entries = append(entries, clusterEntry{c, g.XAdvance})
			totalAdvance += g.XAdvance
		}
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].cluster < entries[j].cluster })

		var prefixAdv int32
		for _, e := range entries {
			absByte := r.Start + e.cluster
			if absByte >= 0 && absByte <= len(textStr) && cum[absByte] < 0 {
				cum[absByte] = base + float64(prefixAdv)/64.0
			}
			prefixAdv += e.advance
		}
		// Always set cum[r.End] to the run's right edge.
		if r.End <= len(textStr) {
			cum[r.End] = base + float64(totalAdvance)/64.0
		}
		base += float64(totalAdvance) / 64.0
	}

	// Forward-fill any unset entries with the last known cumulative value.
	// Bytes between cluster boundaries (e.g. inside a ligature, or between
	// adjacent direction runs we already covered) inherit the previous
	// cluster-start position, matching ShapeAdvances' approximation.
	last := 0.0
	for i, v := range cum {
		if v < 0 {
			cum[i] = last
		} else {
			last = v
		}
	}
	return cum, true
}

// UprightVerticalAdvances returns the vertical advance, in unsnapped pixels,
// of each rune of upright text in a vertical writing mode: the per-character
// advances of the text's top-to-bottom shape result. Blink shapes upright
// text with HB_DIRECTION_TTB (HarfBuzzShaper's RangeContext::
// HarfBuzzDirection, platform/fonts/shaping/harfbuzz_shaper.cc:253-262) and
// HarfBuzz asks HarfBuzzGetGlyphVerticalAdvance for each shaped glyph's
// advance — OpenTypeVerticalData::AdvanceHeight, the vmtx advance or, with
// no vmtx, the FontMetrics Height fallback (platform/fonts/shaping/
// harfbuzz_face.cc:359-372); ShapeResult keeps each glyph's unrounded
// advance against its character (ShapeResult::ComputeGlyphPositions,
// platform/fonts/shaping/shape_result.cc:1715-1764), all @
// 5992657f556bcd9d207a4aca187488462f027cab. Layout (MeasureTextVerticalFromFont)
// and paint both read these advances, so they cannot drift apart.
//
// louis14 shapes the text once top-to-bottom through the layout that owns
// the font's FontID, then reads AdvanceHeight for each shaped glyph — the
// v_advance callback mazzy's shaper does not let louis14 install — and adds
// it to the rune the glyph's cluster names (mazzy's ShapedGlyph.Cluster is a
// rune index: its shaper adds the text as runes). A font with no vmtx
// advances every glyph by the height fallback, so it needs no shaping. Not
// mirrored: the 16.16 fixed-point rounding of each advance
// (SkiaScalarToHarfBuzzPosition), GPOS vertical adjustments, and font
// fallback for characters the font lacks — louis14 has no fallback font list
// for a run, so a missing character shapes to the font's .notdef, which is
// what Blink commits once its last font cannot shape it either.
func UprightVerticalAdvances(text string, fontSize float64, fontPath string) []float64 {
	return uprightVerticalAdvances(text, fontSize, fontPath, openFont(fontPath, fontSize))
}

// uprightVerticalAdvances is UprightVerticalAdvances for the font m that
// openFont already returned for fontPath at fontSize.
func uprightVerticalAdvances(text string, fontSize float64, fontPath string, m textshape.FontMetrics) []float64 {
	vd := fontPlatformData{fontPath: fontPath, size: fontSize}.GetHarfBuzzFace().VerticalData()
	advances := make([]float64, utf8.RuneCountInString(text))
	var glyphs []textshape.ShapedGlyph
	if vd.HasVerticalMetrics() && m.FontID >= 0 {
		if run, err := getLayout().ShapeText(textshape.ShapingParams{Text: text, FontID: m.FontID, Direction: textshape.TTB}); err == nil {
			glyphs = run.Glyphs
		}
	}
	if glyphs == nil {
		// No vmtx (every glyph advances by the height fallback), or the
		// font cannot shape (every character is the .notdef glyph).
		for i := range advances {
			advances[i] = vd.AdvanceHeight(0)
		}
		return advances
	}
	for _, g := range glyphs {
		if c := int(g.Cluster); c < len(advances) {
			advances[c] += vd.AdvanceHeight(Glyph(g.GID))
		}
	}
	return advances
}

// MeasureTextVerticalFromFont returns the inline advance of upright text in a
// vertical writing mode using the given font path: the sum of its
// UprightVerticalAdvances, so N ch (ZeroInlineSize) and N upright "0"s agree
// where the "0" shapes to its nominal glyph. Returns LayoutUnit values
// snapped via CEIL at this boundary — same Blink-parity
// ShapeResult::SnappedWidth discipline as MeasureText.
func MeasureTextVerticalFromFont(text string, fontSize float64, fontPath string) (inlineAdvance, blockAdvance layoutunit.LayoutUnit) {
	m := openFont(fontPath, fontSize)
	var advance float64
	for _, a := range uprightVerticalAdvances(text, fontSize, fontPath, m) {
		advance += a
	}
	inlineAdvance = layoutunit.FromFloat64Ceil(advance)
	if m.FontID >= 0 && m.Height > 0 {
		blockAdvance = layoutunit.FromFloat64Ceil(math.Round(float64(m.Height) / 64.0))
	} else {
		blockAdvance = layoutunit.FromFloat64Ceil(math.Round(fontSize * 1.2))
	}
	return
}

// EmHeightOverAdjustment is how far an emphasized text item's over edge moves
// toward the baseline before its emphasis mark is placed: the primary font's
// ascent less its normalized typo ascent, floored and never negative
// (AdjustTextOverUnderOffsetsForEmHeight, core/layout/inline/ruby_utils.cc:
// 36-79 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink stores it as the
// item's negated annotation ascent (SetTextEmphasisAnnotationMetrics,
// ruby_utils.cc:898-941), which TextPainter::SetEmphasisMark
// (core/paint/text_painter.cc:529) and ComputeAnnotationOverflow
// (ruby_utils.cc:775-776) both apply, with TextEmphasisAsRuby stable. On the
// central baseline the ascent is Height() / 2 (font_metrics.cc:157-158) and
// the normalized ascent em - em / 2 (simple_font_data.cc:346-348), both @ the
// same SHA.
func EmHeightOverAdjustment(fontSize float64, fontPath string, centralBaseline bool) float64 {
	ascent, normAscent := emHeightAscents(fontSize, fontPath, centralBaseline)
	return math.Floor(math.Max(0, ascent-normAscent))
}

// EmHeightAscent is how far above the baseline a ruby annotation sits: the
// base's em height, ComputeEmHeight's run-font normalized ascent rounded up
// and capped at the primary ascent, moved to the integer text top
// (core/layout/inline/ruby_utils.cc:90-107 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): ceil(ascent) - max(0, ascent -
// ceil(normalized ascent)). For an integer ascent it is the over edge
// EmHeightOverAdjustment leaves an emphasized item; on the central baseline
// the ascent Height() / 2 can be a half pixel and the two differ.
func EmHeightAscent(fontSize float64, fontPath string, centralBaseline bool) float64 {
	ascent, normAscent := emHeightAscents(fontSize, fontPath, centralBaseline)
	return math.Ceil(ascent) - math.Max(0, ascent-math.Ceil(normAscent))
}

// emHeightAscents returns the primary font's ascent and normalized typo
// ascent for the alphabetic or central baseline.
func emHeightAscents(fontSize float64, fontPath string, centralBaseline bool) (ascent, normAscent float64) {
	ascent = FontAscentFromFont(fontSize, fontPath, nil)
	if !centralBaseline {
		normAscent, _ = NormalizedTypoAscentAndDescent(fontSize, fontPath)
		return ascent, normAscent
	}
	normAscent, _ = CentralNormalizedTypoAscentAndDescent(fontSize)
	return (ascent + FontDescentFromFont(fontSize, fontPath, nil)) / 2, normAscent
}

// CentralNormalizedTypoAscentAndDescent is a font's normalized typo ascent
// and descent on the central baseline: the font size rounded to a
// LayoutUnit, split height - height/2 over height/2
// (SimpleFontData::NormalizedTypoAscentAndDescent,
// platform/fonts/simple_font_data.cc:346-348 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func CentralNormalizedTypoAscentAndDescent(fontSize float64) (ascent, descent float64) {
	em := layoutunit.FromFloat64Round(fontSize)
	return em.Sub(em.DivInt(2)).Float64(), em.DivInt(2).Float64()
}

package text

import (
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/text/csstest"
	"louis14/pkg/text/fontselection"

	"github.com/go-text/typesetting/font"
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
// "text\x00fontSize\x00fontPath\x00features" — for a Font, its orientation
// and cacheKeyID in place of the path (Font.cachedWidth).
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

// SharedTextLayout returns the shared TextLayout, for a caller that sets
// another one for a while to give this one back (SetTextLayout).
func SharedTextLayout() textshape.TextLayout {
	return getLayout()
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
	hanKerningDataByFont.Clear()
	emphasisMarkFontPaths = sync.Map{}
}

// fontIDCache caches (fontPath, sizeInt32) → FontMetrics to avoid re-opening fonts.
var (
	fontIDCache   = make(map[fontIDKey]textshape.FontMetrics)
	fontIDCacheMu sync.Mutex
)

// layoutFontInstances is what the shared layout has open of the instances of
// variable fonts, which fontIDCache does not hold.
var layoutFontInstances FontInstances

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
	base := filepath.Base(baseFontPath(fontPath))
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

// isFontSlotsExhausted reports whether opening a font failed for want of a
// slot.
func isFontSlotsExhausted(err error) bool {
	return strings.Contains(err.Error(), fontSlotsExhaustedMessage)
}

// fontSlotsExhaustedOnce limits the report of exhausted slots to one per
// process: every font opened after the first failure fails the same way.
var fontSlotsExhaustedOnce sync.Once

// openFont returns the FontMetrics for the given path+size, opening it if needed.
// Returns zero FontMetrics with FontID=-1 on error; running out of the
// provider's font slots is logged, once.
func openFont(fontPath string, fontSize float64) textshape.FontMetrics {
	return openFontAtSize(fontPath, EffectiveFontSize(fontPath, fontSize))
}

// openFontAtSize is openFont for a size that is already the effective one
// (EffectiveFontSize).
func openFontAtSize(fontPath string, fontSize float64) textshape.FontMetrics {
	size := int32(math.Round(fontSize))
	if isVariedFontPath(fontPath) {
		if metrics, ok := layoutFontInstances.Open(getLayout(), fontPath, size); ok {
			return metrics
		}
	}
	fontPath = baseFontPath(fontPath)
	key := fontIDKey{path: fontPath, size: size}
	fontIDCacheMu.Lock()
	defer fontIDCacheMu.Unlock()
	if m, ok := fontIDCache[key]; ok {
		return m
	}
	family, variant := FontPathToFamilyVariant(fontPath)
	metrics, err := OpenInFreeSlot(getLayout().OpenFont, textshape.OpenFontRequest{Family: family, Variant: variant, Size: size})
	if err != nil {
		if isFontSlotsExhausted(err) {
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

// currentProviderFaces are the faces faceInCurrentProvider has opened in
// provider, by baseFontPath. The slots of OpenFont stay open, so a face does.
// Held under openFontInstancesMu, as are the instances of variable fonts.
var currentProviderFaces struct {
	provider textshape.GlyphProvider
	byPath   map[string]*font.Face
}

// faceInCurrentProvider returns the face, which is the same at every size, of the
// font openFont opens for fontPath at fontSize; nil when CurrentProvider does not
// open it. The ID that openFont returns is not one to ask CurrentProvider for: the
// layout may be a host's, on a provider of its own (SetTextLayout), and a layout
// does not give its provider. Where the two share one, the font is open there
// already and takes no other slot.
func faceInCurrentProvider(fontPath string, fontSize float64) *font.Face {
	provider := CurrentProvider()
	size := int32(math.Round(EffectiveFontSize(fontPath, fontSize)))
	basePath := baseFontPath(fontPath)
	openFontInstancesMu.Lock()
	defer openFontInstancesMu.Unlock()
	if isVariedFontPath(fontPath) {
		key := fontIDKey{path: UnsizedFontPath(fontPath), size: size}
		instance, isOpen := openFontInstances.Get(key)
		if !isOpen {
			family, variant := FontPathToFamilyVariant(key.path)
			instance = openInCurrentProvider(key, textshape.OpenFontRequest{
				Family: family, Variant: variant, Size: size, Variations: fontVariationsOfPath(key.path),
			})
		}
		if instance != nil {
			return provider.Face(instance.metrics.FontID)
		}
	}
	faces := &currentProviderFaces
	if faces.provider != provider {
		faces.provider, faces.byPath = provider, make(map[string]*font.Face)
	}
	if face, ok := faces.byPath[basePath]; ok {
		return face
	}
	family, variant := FontPathToFamilyVariant(basePath)
	metrics, err := openInFreeSlot(provider.OpenFont, textshape.OpenFontRequest{Family: family, Variant: variant, Size: size})
	if err != nil {
		return nil
	}
	face := provider.Face(metrics.FontID)
	faces.byPath[basePath] = face
	return face
}

// FontConfig holds paths to font files used for text measurement and rendering.
type FontConfig struct {
	Regular    string
	Bold       string
	Italic     string
	BoldItalic string
	// Monospace and MonoBold are what FontPath returns for mono. The font
	// list of a font-family value does not read them: its fixed font is the
	// one resolveBuiltinFamily has for monospace.
	Monospace string
	MonoBold  string
	Ahem      string        // Special test font where all glyphs are 1em x 1em squares
	Registry  *FontRegistry // Optional web font registry for @font-face fonts
	// sizeAdjust: see WithFontSizeAdjust.
	sizeAdjust sizeAdjustment
	// locale: see WithLocale.
	locale string
	// The rest: see withVariations.
	variationSettings []css.FontVariationAxis
	opticalSizing     bool
	italicKeyword     bool
}

// WithStyle returns fc for the fonts of text in style s, once the cascade has
// built its font: with what the style's FontDescription holds of
// font-size-adjust and of the axes of a variable font. The locale is
// WithLocale's.
func (fc FontConfig) WithStyle(s *css.Style) FontConfig {
	return fc.WithFontSizeAdjust(s.GetFontSizeAdjust(), s.GetFontSize(), s.UsedFontSize, s.ComputeFontOrientation()).withVariations(s)
}

// withVariations returns fc for the fonts of style s with what places a
// variable @font-face font on its axes besides the FontSelectionRequest and
// the size (FontFallbackList.getFontPlatformData): font-variation-settings,
// font-optical-sizing, and whether font-style is the keyword `italic`
// (FontDescription::VariationSettings, FontOpticalSizing and GetStyleSyntax,
// platform/fonts/font_description.h:356, :289 and :245 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Optical sizing takes the size of
// WithFontSizeAdjust.
func (fc FontConfig) withVariations(s *css.Style) FontConfig {
	// Only an @font-face font is placed on its axes, so a document without a
	// variable one does not read the properties for each font it resolves.
	if fc.Registry == nil || !fc.Registry.hasVariableFace.Load() {
		return fc
	}
	fc.variationSettings = s.GetFontVariationSettings()
	fc.opticalSizing = s.GetFontOpticalSizing()
	fc.italicKeyword = s.IsFontStyleItalicKeyword()
	return fc
}

// WithLocale returns fc for the fonts of text in the language locale
// (css.Style.Locale; Blink's FontDescription::SetLocale), whose script
// decides the standard font and the generic families
// (familyNameFromSettings).
func (fc FontConfig) WithLocale(locale string) FontConfig {
	fc.locale = locale
	return fc
}

// sizeAdjustment is what FontDescription holds for font-size-adjust: the
// value, the computed font-size it sizes a font from, the adjusted font-size
// the primary font gave, and the orientation a font's aspect value is
// measured in.
type sizeAdjustment struct {
	adjust       css.FontSizeAdjust
	computedSize float64
	adjustedSize float64
	orientation  css.FontOrientation
}

// WithFontSizeAdjust returns fc for the fonts of a style with this
// font-size-adjust, computed font-size, adjusted font-size and font
// orientation (css.Style.GetFontSizeAdjust, GetFontSize, UsedFontSize and
// ComputeFontOrientation).
//
// The fonts are to be used at the adjusted size, the computed one adjusted by
// the primary font's aspect value. Some fonts of the list are sized by their
// own instead (FontFallbackList.sizedByOwnAspect), none while the adjusted
// size is 0, not yet known.
//
// For an adjust other than none the @font-face faces are the ones without
// their size-adjust descriptor, as
// FontDescription::SizeAdjustedFontDescription leaves the description of
// such a style alone (platform/fonts/font_description.cc:297-298 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). See EffectiveFontSize.
func (fc FontConfig) WithFontSizeAdjust(adjust css.FontSizeAdjust, computedSize, adjustedSize float64, orientation css.FontOrientation) FontConfig {
	fc.sizeAdjust = sizeAdjustment{adjust: adjust, computedSize: computedSize, adjustedSize: adjustedSize, orientation: orientation}
	return fc
}

// hasSizeAdjust is FontDescription::HasSizeAdjust (platform/fonts/
// font_description.h:226 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The
// zero FontConfig has none, and so has a font of no size.
func (fc FontConfig) hasSizeAdjust() bool {
	return fc.sizeAdjust.computedSize > 0 && !fc.sizeAdjust.adjust.None
}

// DefaultFontsDir returns the fonts directory relative to this source file.
func DefaultFontsDir() string {
	return defaultFontsDir()
}

// defaultFontsDir is worked out once: a font family is resolved with it for
// every style.
var defaultFontsDir = sync.OnceValue(func() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "..", "fonts")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "fonts")
})

// DefaultFontConfig returns a FontConfig using the bundled Atkinson Hyperlegible
// fonts, and Liberation Mono for monospace (resolveBuiltinFamily).
func DefaultFontConfig() FontConfig {
	dir := defaultFontsDir()
	return FontConfig{
		Regular:    filepath.Join(dir, "AtkinsonHyperlegible-Regular.ttf"),
		Bold:       filepath.Join(dir, "AtkinsonHyperlegible-Bold.ttf"),
		Italic:     filepath.Join(dir, "AtkinsonHyperlegible-Italic.ttf"),
		BoldItalic: filepath.Join(dir, "AtkinsonHyperlegible-BoldItalic.ttf"),
		Monospace:  liberationPath(dir, "Mono", false, false),
		MonoBold:   liberationPath(dir, "Mono", true, false),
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
// files, each with these four faces (a Noto family with the upright ones:
// notoPath).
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
// FontConfig's default: that is the standard font of the content language's
// script (familyNameFromSettings), Liberation Serif for most.
// Mirroring Blink: third_party/blink/renderer/platform/fonts/font_selector.cc
// final fallback dispatches to the platform default ("Times New Roman"/serif)
// rather than to an arbitrary registered face.
//
// Exception: when the declared family is the Ahem test font (caller signals
// via ahem=true, set by [css.Style.IsAhemFamily]), the WPT test suite
// expects Ahem itself — route to fc.Ahem via fc.FontPath.
//
// The bool before ahem, [css.Style.IsMonospaceFamily] of the style, is not
// read, here and in the other functions that take a font-family value: the
// fonts of a list are those of its names, and the standard font follows
// them in a monospace list as in any other (FontFallbackList.getFontData).
// The parameter stays until its callers can change with the signatures.
//
// fc.FontPath is also the final safety net for non-CSS callers (bare
// text.MeasureText with no FontConfig serif binding).
func (fc FontConfig) FontPathForFamily(family string, request fontselection.FontSelectionRequest, _, ahem bool) string {
	return fc.FontPathForFamilyWithSynthesis(family, request, false, ahem, true, css.FontSynthesisStyleAuto)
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
func (fc FontConfig) FontPathForFamilyWithSynthesis(family string, request fontselection.FontSelectionRequest, _, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue) string {
	return fc.determinePrimarySimpleFontData(family, request, ahem, synthBold, synthStyle, 0)
}

// FontPathForStrut returns the font path for the "first available font" per
// CSS Fonts 3 §5.4 — the first family whose @font-face unicode-range covers
// U+0020 (SPACE) — used when computing the strut (CSS 2.1 §10.8.1 root inline
// box). Blink's Font::PrimaryFont(), i.e.
// FontFallbackList::PrimarySimpleFontDataWithSpace
// (platform/fonts/font_fallback_list.h:73 @
// 5992657f556bcd9d207a4aca187488462f027cab); see
// determinePrimarySimpleFontData.
func (fc FontConfig) FontPathForStrut(family string, request fontselection.FontSelectionRequest, _, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue) string {
	return fc.determinePrimarySimpleFontData(family, request, ahem, synthBold, synthStyle, ' ')
}

// FontPathForCovering returns the font path for the first family in the list
// whose @font-face unicode-range covers cp (cp == 0: no coverage check). Used
// for per-run font selection in line-metric computation (InlineItemText) and
// for the per-probe primary fonts of the font-relative units (CreateFont).
// See determinePrimarySimpleFontData.
func (fc FontConfig) FontPathForCovering(family string, request fontselection.FontSelectionRequest, _, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue, cp rune) string {
	return fc.determinePrimarySimpleFontData(family, request, ahem, synthBold, synthStyle, cp)
}

// determinePrimarySimpleFontData returns the path of the first font of the
// font-family list that can serve lookupChar: see
// FontFallbackList.determinePrimarySimpleFontData. The returned path stands
// in for Blink's SimpleFontData.
func (fc FontConfig) determinePrimarySimpleFontData(family string, request fontselection.FontSelectionRequest, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue, lookupChar rune) string {
	return fc.newFontFallbackList(family, request, ahem, synthBold, synthStyle).determinePrimarySimpleFontData(lookupChar)
}

// ParseFontFamilyList splits a CSS `font-family` value into individual
// family names at commas outside string tokens (css.SplitTopLevelCommas), a
// quoted family as its string's unescaped value (css.CSSStringValue). Empty
// entries are dropped, but a quoted empty string is a family name, which an
// @font-face can declare (ConvertFontFamilyName,
// core/css/resolver/style_builder_converter.cc:468-506 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :465-503 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ParseFontFamilyList(raw string) []string {
	return fontFamiliesOf(css.SplitTopLevelCommas(raw))
}

// fontFamiliesOf is ParseFontFamilyList for a value that is already split
// into its entries.
func fontFamiliesOf(entries []string) []string {
	var families []string
	for _, entry := range entries {
		if entry != "" {
			families = append(families, css.CSSStringValue(entry))
		}
	}
	return families
}

func (fc FontConfig) resolveBuiltinFamily(family string, bold, italic bool) string {
	dir := defaultFontsDir()
	switch name := strings.ToLower(family); name {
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
	case "noto sans cjk jp", "noto sans cjk kr", "noto sans cjk sc", "noto sans cjk tc":
		// Each region's face has its own glyph shapes, and places
		// punctuation and emphasis marks its own way.
		region := strings.TrimPrefix(name, "noto sans cjk ")
		return notoPath(dir, "SansCJK"+region, ".otf", bold)
	// The families of system fallback for the scripts Liberation lacks: those
	// fontconfig finds for them on the wpt.fyi runners (see fallbackFonts).
	case "dejavu sans":
		if bold {
			return filepath.Join(dir, "DejaVuSans-Bold.ttf")
		}
		return filepath.Join(dir, "DejaVuSans.ttf")
	case "noto kufi arabic":
		return notoPath(dir, "KufiArabic", ".ttf", bold)
	case "noto sans devanagari":
		return notoPath(dir, "SansDevanagari", ".ttf", bold)
	case "noto sans bengali":
		return notoPath(dir, "SansBengali", ".ttf", bold)
	case "noto serif tibetan":
		return notoPath(dir, "SerifTibetan", ".ttf", bold)
	case "noto sans thai":
		return notoPath(dir, "SansThai", ".ttf", bold)
	case "noto sans lao":
		return notoPath(dir, "SansLao", ".ttf", bold)
	case "noto sans khmer":
		return notoPath(dir, "SansKhmer", ".ttf", bold)
	case "noto sans myanmar":
		return notoPath(dir, "SansMyanmar", ".ttf", bold)
	case "noto sans tai le":
		return notoPath(dir, "SansTaiLe", ".ttf", false) // it has no bold face
	case "courier", "courier new", "liberation mono", "monospace":
		// Chrome's Linux fixed font is the family "Monospace"
		// (IDS_FIXED_FONT_FAMILY, chrome/app/resources/
		// locale_settings_linux.grd:159-161; kWebKitFixedFontFamily,
		// chrome/browser/ui/prefs/prefs_tab_helper.cc:149;
		// FontSelector::FamilyNameFromSettings, platform/fonts/
		// font_selector.cc:84-85; all @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		//
		// no Blink analog: which face that is, is fontconfig's answer. Chrome
		// 159 on the wpt.fyi runners draws it in DejaVu Sans Mono, which is
		// not bundled; Liberation Mono stands in for it, 0.6em wide for
		// DejaVu's 0.602em, with other line metrics. Courier New is Liberation
		// Mono to fontconfig (30-metric-aliases.conf), and Courier has no
		// face of its own here.
		return liberationPath(dir, "Mono", bold, italic)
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

// notoPath names a face file of the Noto family whose files are called name
// after "Noto". The families have no italic face: an italic request takes the
// upright face of its weight, as fontconfig's match does, and that face is
// drawn slanted (SyntheticItalic).
func notoPath(dir, name, extension string, bold bool) string {
	variant := "Regular"
	if bold {
		variant = "Bold"
	}
	return filepath.Join(dir, "Noto"+name+"-"+variant+extension)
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

// liberationPath names a Liberation face file; style is "Sans", "Serif" or
// "Mono".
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

// measureWidth returns the advance width of text for a given font path+size,
// using the shared TextLayout (HarfBuzz shaping) with a sync.Map cache.
func measureWidth(text string, fontSize float64, fontPath string, features []textshape.FontFeature) float64 {
	// font-size: 0 — all text has zero advance width.  This is an author
	// technique to collapse whitespace between inline-block elements.
	if EffectiveFontSize(fontPath, fontSize) == 0 {
		return 0
	}
	key := measureCacheKey(text, fontSize, fontPath, features)
	if v, ok := measureCache.Load(key); ok {
		return v.(float64)
	}
	m := openFont(fontPath, fontSize)
	var w float64
	if !SubpixelPositioning() {
		shaper := horizontalGlyphShaper(fontSize, features)
		glyphs, ok := shaper.shape(fontPath, text, false)
		if !ok {
			glyphs = shaper.notdefGlyphs(fontPath, text, 0, false)
		}
		w = sumAdvances(glyphs)
	} else if m.FontID < 0 {
		w = math.Round(float64(len(text)) * fontSize * unopenedAdvanceRatio)
	} else if adv, err := getLayout().MeasureText(textshape.ShapingParams{
		Text:     SeparatorsAsSpaces(text),
		FontID:   m.FontID,
		Features: features,
	}); err != nil {
		w = math.Floor(float64(len(text)) * fontSize * unopenedAdvanceRatio)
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
			return math.Round(*mo.Ascent * EffectiveFontSize(fontPath, fontSize))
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
			return math.Round(*mo.Descent * EffectiveFontSize(fontPath, fontSize))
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
	// The font's size is the one the face is instantiated at.
	fontSize = EffectiveFontSize(fontPath, fontSize)
	if t := typefaceForPath(fontPath); t.loaded && t.typoAscender > 0 {
		if a, d, ok := normalizedTypoAscentAndDescent(float64(t.typoAscender), float64(t.typoDescender), fontSize); ok {
			return a, d
		}
	}
	m := openFontAtSize(fontPath, fontSize)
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
			lineGap = *mo.LineGap * EffectiveFontSize(fontPath, fontSize)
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
	if height, ok := variedHeight(fontPath, fontSize, func(t *typeface) int { return t.xHeight }); ok {
		return height
	}
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return 0
	}
	return float64(m.XHeight) / 64.0
}

// fontCacheKeyPrecision is FontCacheKey::PrecisionMultiplier (platform/fonts/
// font_cache_key.h:131 @ feb46ee808abee961e9321277b70b55697d3f8ad).
const fontCacheKeyPrecision = 100

// variedHeight is the height that metric reads from the typeface of a varied
// path, in pixels, false for another path or a font without the metric.
// textshape opens a font at a whole size, and does not round the deltas of a
// variable font to font units, as FreeType does (typeface.makeClone).
func variedHeight(fontPath string, fontSize float64, metric func(*typeface) int) (height float64, ok bool) {
	if !isVariedFontPath(fontPath) {
		return 0, false
	}
	face := typefaceForPath(fontPath)
	units := metric(face)
	if units == 0 || !face.loaded {
		return 0, false
	}
	return face.pixels(units, fontPath, fontSize), true
}

// pixels is units, in font units, of the font at fontPath, whose typeface t is,
// at fontSize. The size is in hundredths of a pixel, as Blink's is
// (FontDescription::EffectiveFontSize, platform/fonts/font_description.cc:
// 262-274 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (t *typeface) pixels(units int, fontPath string, fontSize float64) float64 {
	size := math.Floor(float64(float32(EffectiveFontSize(fontPath, fontSize))*fontCacheKeyPrecision)) / fontCacheKeyPrecision
	return float64(units) * size / float64(t.upem)
}

// UnderlineFromFont returns how far below the baseline the top of an underline
// is for the font at fontPath and fontSize, and its thickness, in pixels, false
// for a font without a post table: Blink's FontMetrics::UnderlinePosition and
// UnderlineThickness, which SimpleFontData::PlatformInit has from Skia
// (platform/fonts/simple_font_data.cc:139-143 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :141-145 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func UnderlineFromFont(fontSize float64, fontPath string) (position, thickness float64, ok bool) {
	t := typefaceForPath(fontPath)
	if !t.loaded || t.underline == nil {
		return 0, 0, false
	}
	return t.pixels(-t.underline.position, fontPath, fontSize), t.pixels(t.underline.thickness, fontPath, fontSize), true
}

// FontCapHeightFromFont returns the font's cap-height in pixels at the given
// size, sourced from the OS/2 sCapHeight metric. Mirrors Blink's
// `FontMetrics::CapHeight()`. Returns 0 when unavailable.
func FontCapHeightFromFont(fontSize float64, fontPath string) float64 {
	if height, ok := variedHeight(fontPath, fontSize, func(t *typeface) int { return t.capHeight }); ok {
		return height
	}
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
// before snapping: shapeAdvancesMixedFloat of one left-to-right run.
func shapeAdvancesFloat(textStr string, fontSize float64, fontPath string, features []textshape.FontFeature) ([]float64, bool) {
	return shapeAdvancesMixedFloat(textStr, nil, fontSize, fontPath, features)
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
// slice for the bidi-mixed case before snapping: each direction run is one
// ShapeResultRun in the font at fontPath, read by
// ShapeResult.positionsForOffsets. No runs is one left-to-right run.
func shapeAdvancesMixedFloat(textStr string, runs []DirectionRun, fontSize float64, fontPath string, features []textshape.FontFeature) ([]float64, bool) {
	if textStr == "" {
		return []float64{0}, true
	}
	if len(runs) == 0 {
		runs = []DirectionRun{{Start: 0, End: len(textStr)}}
	}
	shape := horizontalGlyphShaper(fontSize, features)
	result := &ShapeResult{}
	for _, r := range runs {
		if r.Start < 0 || r.End > len(textStr) || r.Start >= r.End {
			continue
		}
		glyphs, ok := shape.shape(fontPath, textStr[r.Start:r.End], r.RTL)
		if !ok {
			return nil, false
		}
		glyphs = glyphsAtByteOffsets(glyphs, textStr[r.Start:r.End], r.Start)
		result.insertRun(ShapeResultRun{
			FontPath: fontPath, StartIndex: r.Start, NumCharacters: r.End - r.Start, RTL: glyphsBackward(glyphs, r.RTL),
			Glyphs: glyphs,
		})
	}
	return result.positionsForOffsets(len(textStr)), true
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
// 5992657f556bcd9d207a4aca187488462f027cab. Layout (Font.MeasureTextVertical)
// and paint both read these advances, so they cannot drift apart.
//
// louis14 shapes the text once top-to-bottom through the layout that owns
// the font's FontID, then reads AdvanceHeight for each shaped glyph — the
// v_advance callback mazzy's shaper does not let louis14 install — and adds
// it to the rune the glyph's cluster names (mazzy's ShapedGlyph.Cluster is a
// rune index: its shaper adds the text as runes). A font with no vmtx is
// shaped too: every glyph advances by the height fallback, and the text
// advances by its glyphs, not its characters. Not
// mirrored: the 16.16 fixed-point rounding of each advance
// (SkiaScalarToHarfBuzzPosition). This is the one font's shaping, with the
// style's OpenType features: a character it lacks is its .notdef;
// Font.ShapeUprightVertical is the shaping with font fallback.
func UprightVerticalAdvances(text string, fontSize float64, fontPath string, features []textshape.FontFeature) []float64 {
	advances := make([]float64, utf8.RuneCountInString(text))
	shaper := uprightVerticalGlyphShaper(fontSize, features)
	glyphs, shaped := shaper.shape(fontPath, text, false)
	if !shaped {
		// The font cannot shape: every character is the .notdef glyph.
		i := 0
		for _, c := range text {
			advances[i] = roundHarfBuzzPosition(shaper.unopenedAdvance(fontPath, c))
			i++
		}
		return advances
	}
	for _, g := range glyphs {
		if c := g.CharacterIndex; c < len(advances) {
			advances[c] += g.Advance
		}
	}
	return advances
}

// UprightVerticalOffsetX returns how far right of its font's central baseline str
// is to start as a string (ShapeWholePixels), for its first glyph to be where an
// upright shape result with the font at fontPath has it (ShapeResultGlyph.OffsetX);
// false when the font cannot shape str, or when the two do not start with the same
// glyph: the string's script is Latin (ShapeWholePixels), and only in its own does
// a vowel sign, say, go before its consonant.
func UprightVerticalOffsetX(str, fontPath string, fontSize float64, features []textshape.FontFeature) (float64, bool) {
	glyphs, ok := uprightVerticalGlyphShaper(fontSize, features).shape(fontPath, str, false)
	drawn, origins, _, drawnOK := ShapeWholePixels(str, fontPath, fontSize, features)
	if !ok || !drawnOK || len(glyphs) == 0 || len(drawn) == 0 || uint32(glyphs[0].Glyph) != drawn[0] {
		return 0, false
	}
	return glyphs[0].OffsetX - origins[0].X, true
}

// MeasureTextVerticalFromFont returns the inline advance of upright text in a
// vertical writing mode using the given font path: the sum of its
// UprightVerticalAdvances with no features, so N ch (ZeroInlineSize) and N
// upright "0"s agree where the "0" shapes to its nominal glyph. Without subpixel
// positioning they agree only if its vertical advance is a whole number of pixels,
// which the "0" of the text is rounded to and ZeroInlineSize is not. Returns
// LayoutUnit values snapped via CEIL at this boundary — same Blink-parity
// ShapeResult::SnappedWidth discipline as MeasureText.
func MeasureTextVerticalFromFont(text string, fontSize float64, fontPath string) (inlineAdvance, blockAdvance layoutunit.LayoutUnit) {
	m := openFont(fontPath, fontSize)
	var advance float64
	for _, a := range UprightVerticalAdvances(text, fontSize, fontPath, nil) {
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
// ascent less the greatest normalized typo ascent of the fonts the text is
// set in, floored and never negative
// (AdjustTextOverUnderOffsetsForEmHeight, core/layout/inline/ruby_utils.cc:
// 36-79 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink stores it as the
// item's negated annotation ascent (SetTextEmphasisAnnotationMetrics,
// ruby_utils.cc:898-941), which TextPainter::SetEmphasisMark
// (core/paint/text_painter.cc:529) and ComputeAnnotationOverflow
// (ruby_utils.cc:775-776) both apply, with TextEmphasisAsRuby stable. On the
// central baseline the ascent is Height() / 2 (font_metrics.cc:157-158) and
// the normalized ascent em - em / 2 (simple_font_data.cc:346-348), both @ the
// same SHA.
//
// usedFonts are the fonts the item's text is set in, whose smallest
// difference counts (:51-72): none is the primary font alone. They do not
// matter on the central baseline, where every font's em is split alike.
func EmHeightOverAdjustment(fontSize float64, fontPath string, reg *FontRegistry, centralBaseline bool, usedFonts ...UsedFont) float64 {
	ascent, normAscent := emHeightAscents(fontSize, fontPath, reg, centralBaseline, usedFonts)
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
// usedFonts are the fonts the base is set in, whose greatest em height
// counts (:97-102), as in EmHeightOverAdjustment.
func EmHeightAscent(fontSize float64, fontPath string, reg *FontRegistry, centralBaseline bool, usedFonts ...UsedFont) float64 {
	ascent, normAscent := emHeightAscents(fontSize, fontPath, reg, centralBaseline, usedFonts)
	return math.Ceil(ascent) - math.Max(0, ascent-math.Ceil(normAscent))
}

// NormalizedTypoHeight unites the normalized typo ascents and descents of
// usedFonts, or takes those of fontPath at fontSize when there are none.
func NormalizedTypoHeight(fontSize float64, fontPath string, usedFonts []UsedFont) (height FontHeight) {
	if len(usedFonts) == 0 {
		usedFonts = []UsedFont{{FontPath: fontPath, FontSize: fontSize}}
	}
	for _, font := range usedFonts {
		ascent, descent := NormalizedTypoAscentAndDescent(font.FontSize, font.FontPath)
		height.Unite(FontHeight{Ascent: ascent, Descent: descent})
	}
	return height
}

// emHeightAscents returns the primary font's ascent, and the normalized typo
// ascent of the fonts the text is set in, for the alphabetic or central
// baseline.
func emHeightAscents(fontSize float64, fontPath string, reg *FontRegistry, centralBaseline bool, usedFonts []UsedFont) (ascent, normAscent float64) {
	ascent = FontAscentFromFont(fontSize, fontPath, reg)
	if !centralBaseline {
		return ascent, NormalizedTypoHeight(fontSize, fontPath, usedFonts).Ascent
	}
	normAscent, _ = CentralNormalizedTypoAscentAndDescent(fontSize)
	return (ascent + FontDescentFromFont(fontSize, fontPath, reg)) / 2, normAscent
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

package text

import (
	"slices"
	"strings"

	"louis14/pkg/css"

	"mazarin/textshape"
)

// FeatureSettings returns the font-feature-settings property's parsed list:
// Blink's FontDescription::FeatureSettings(). A malformed value is ignored
// (nil), as the cascade would have dropped it.
func FeatureSettings(s *css.Style) []textshape.FontFeature {
	if s == nil {
		return nil
	}
	ffs, ok := s.Get("font-feature-settings")
	if !ok || ffs == "" {
		return nil
	}
	settings, _ := ParseFontFeatureSettings(ffs)
	return settings
}

// GetFontFeatures returns the face-independent OpenType feature list text
// in style s shapes with — Blink's Font::GetFontFeatures()
// (platform/fonts/font.cc:212-214 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// FontFeatureRange::FromFontDescription builds from the FontDescription
// (platform/fonts/shaping/font_features.cc:33-237 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), preceded by the
// font-variant-caps features HarfBuzzShaper's
// CapsFeatureSettingsScopedOverlay prepends at shaping time
// (platform/fonts/shaping/harfbuzz_shaper.cc:823-857 @
// 5992657f556bcd9d207a4aca187488462f027cab). Layout (the line breaker's
// measurement and its shaping-merge predicate) and paint both shape with
// this one list, so a run is measured with the features it is drawn with.
//
// Order: font-variant-caps, font-kerning, font-variant-ligatures,
// -east-asian, -numeric, font-feature-settings, then font-variant-position.
// HarfBuzz lets a later setting of a tag win, so the low-level property
// overrides the font-variant-* longhands before it (CSS Fonts 4 §7.2) and
// font-variant-position overrides it. Each longhand's features come in
// FromFontDescription's order, not the order of the value's keywords: two
// styles with the same computed font description shape with equal lists.
// The face-dependent features — font-variant-alternates and the @font-face
// descriptor, the face's ResolvedFeatures — are not part of it: paint
// inserts them before this list per face (render.Renderer.shapeFeatures).
//
// The shaper adds chws/vchw for text-spacing-trim (:198-226,
// appendContextualSpacingFeature): here they would give every style a feature.
//
// Not ported: the ligature features FromFontDescription turns off under
// text-rendering: optimizeSpeed (:53-87) and the font-width-variant features
// (:89-106); and font-variant-position is the features only, without the
// synthesized glyphs of a font that lacks them.
//
// Returns nil when every input is at its initial value (HarfBuzz defaults).
func GetFontFeatures(s *css.Style) []textshape.FontFeature {
	if s == nil {
		return nil
	}
	var features []textshape.FontFeature

	// CSS Fonts 4 §6.7 font-variant-caps: emit the corresponding OpenType
	// feature tags so a font carrying native small-caps / petite-caps /
	// unicase / titling-caps glyphs activates them. Emission is unconditional
	// on font-synthesis-small-caps — §6.6 makes font-synthesis-small-caps
	// gate only the *synthesized* fallback (paint's drawTextSmallCaps), not
	// the font's native feature. Blink's CapsFeatureSettingsScopedOverlay is
	// constructed from FontDescription::VariantCaps() alone; synthesis is
	// consulted only at the synth-font selection site (OpenTypeCapsSupport::
	// SyntheticSmallCapsAllowed), never at feature emission.
	switch s.GetFontVariantCaps() {
	case "small-caps":
		features = append(features,
			textshape.FontFeature{Tag: [4]byte{'s', 'm', 'c', 'p'}, Value: 1},
		)
	case "all-small-caps":
		features = append(features,
			textshape.FontFeature{Tag: [4]byte{'s', 'm', 'c', 'p'}, Value: 1},
			textshape.FontFeature{Tag: [4]byte{'c', '2', 's', 'c'}, Value: 1},
		)
	case "petite-caps":
		features = append(features,
			textshape.FontFeature{Tag: [4]byte{'p', 'c', 'a', 'p'}, Value: 1},
		)
	case "all-petite-caps":
		features = append(features,
			textshape.FontFeature{Tag: [4]byte{'p', 'c', 'a', 'p'}, Value: 1},
			textshape.FontFeature{Tag: [4]byte{'c', '2', 'p', 'c'}, Value: 1},
		)
	case "unicase":
		features = append(features,
			textshape.FontFeature{Tag: [4]byte{'u', 'n', 'i', 'c'}, Value: 1},
		)
	case "titling-caps":
		features = append(features,
			textshape.FontFeature{Tag: [4]byte{'t', 'i', 't', 'l'}, Value: 1},
		)
	}

	// CSS Fonts 4 §6.2 font-kerning: only `none` is observable on top of
	// HarfBuzz defaults — `auto` and `normal` both leave the kern feature on.
	// FromFontDescription's kNoneKerning (font_features.cc:40-50) pushes
	// kern=0 for horizontal text or vkrn=0 for vertical-upright text; louis14
	// pushes both (the inapplicable one is a no-op), as it has no
	// orientation in hand here.
	if s.GetFontKerning() == css.FontKerningNone {
		features = append(features,
			textshape.FontFeature{Tag: [4]byte{'k', 'e', 'r', 'n'}, Value: 0},
			textshape.FontFeature{Tag: [4]byte{'v', 'k', 'r', 'n'}, Value: 0},
		)
	}

	ligatures := s.GetFontVariantLigatures()
	if s.GetLetterSpacing() != 0 {
		// Letter-spaced text has no ligatures, whatever the property asks for
		// (font_features.cc:52-87 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		ligatures = "none"
	}
	features = appendFontVariantLigatureFeatures(features, ligatures)
	features = appendKeywordFeatures(features, s.GetFontVariantEastAsian(), fontVariantEastAsianFeatures)
	features = appendKeywordFeatures(features, s.GetFontVariantNumeric(), fontVariantNumericFeatures)
	features = append(features, FeatureSettings(s)...)
	switch s.GetFontVariantPosition() {
	case css.FontVariantPositionSub:
		features = append(features, textshape.FontFeature{Tag: [4]byte{'s', 'u', 'b', 's'}, Value: 1})
	case css.FontVariantPositionSuper:
		features = append(features, textshape.FontFeature{Tag: [4]byte{'s', 'u', 'p', 's'}, Value: 1})
	}
	return features
}

// appendContextualSpacingFeature returns the description's features with the one
// that makes a font trim adjacent full-width punctuation itself: chws, or vchw
// in text that has upright characters. It is not there with trim space-all, nor if
// the author sets it or halves the widths otherwise (FromFontDescription,
// platform/fonts/shaping/font_features.cc:197-228 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The description's list is not
// changed.
func appendContextualSpacingFeature(description FontDescription, trim css.TextSpacingTrim) []textshape.FontFeature {
	features := description.Features
	if !trim.ShouldTrimAdjacent() {
		return features
	}
	isHorizontal := description.Orientation != css.FontOrientationVerticalMixed && description.Orientation != css.FontOrientationVerticalUpright
	chws, halt, palt := contextualSpacingFeature(isHorizontal), alternateSpacingFeature(isHorizontal), [4]byte{'p', 'a', 'l', 't'}
	if !isHorizontal {
		palt = [4]byte{'v', 'p', 'a', 'l'}
	}
	for _, feature := range features {
		if feature.Tag == chws || feature.Value != 0 && (feature.Tag == halt || feature.Tag == palt) {
			return features
		}
	}
	return append(slices.Clip(features), textshape.FontFeature{Tag: chws, Value: 1})
}

// appendFontVariantLigatureFeatures appends the features of a
// font-variant-ligatures value (FromFontDescription, platform/fonts/shaping/
// font_features.cc:52-87 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). liga,
// clig and calt are on by default in HarfBuzz and dlig and hlig off, so only
// a state that departs from the default is pushed; `none` disables all four
// groups (StyleBuilderConverter::ConvertFontVariantLigatures,
// core/css/resolver/style_builder_converter.cc:1230-1279 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func appendFontVariantLigatureFeatures(features []textshape.FontFeature, value string) []textshape.FontFeature {
	if value == "normal" {
		return features
	}
	none, keywords := value == "none", strings.Fields(value)
	if none || slices.Contains(keywords, "no-common-ligatures") {
		features = append(features,
			textshape.FontFeature{Tag: [4]byte{'l', 'i', 'g', 'a'}, Value: 0},
			textshape.FontFeature{Tag: [4]byte{'c', 'l', 'i', 'g'}, Value: 0},
		)
	}
	if slices.Contains(keywords, "discretionary-ligatures") {
		features = append(features, textshape.FontFeature{Tag: [4]byte{'d', 'l', 'i', 'g'}, Value: 1})
	}
	if slices.Contains(keywords, "historical-ligatures") {
		features = append(features, textshape.FontFeature{Tag: [4]byte{'h', 'l', 'i', 'g'}, Value: 1})
	}
	if none || slices.Contains(keywords, "no-contextual") {
		features = append(features, textshape.FontFeature{Tag: [4]byte{'c', 'a', 'l', 't'}, Value: 0})
	}
	return features
}

// keywordFeature is the OpenType feature a font-variant keyword turns on.
type keywordFeature struct {
	keyword string
	tag     [4]byte
}

// fontVariantEastAsianFeatures are the features of the
// font-variant-east-asian keywords in FromFontDescription's order: form,
// width, ruby (font_features.cc:108-153 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var fontVariantEastAsianFeatures = []keywordFeature{
	{"jis78", [4]byte{'j', 'p', '7', '8'}},
	{"jis83", [4]byte{'j', 'p', '8', '3'}},
	{"jis90", [4]byte{'j', 'p', '9', '0'}},
	{"jis04", [4]byte{'j', 'p', '0', '4'}},
	{"simplified", [4]byte{'s', 'm', 'p', 'l'}},
	{"traditional", [4]byte{'t', 'r', 'a', 'd'}},
	{"full-width", [4]byte{'f', 'w', 'i', 'd'}},
	{"proportional-width", [4]byte{'p', 'w', 'i', 'd'}},
	{"ruby", [4]byte{'r', 'u', 'b', 'y'}},
}

// fontVariantNumericFeatures are the features of the font-variant-numeric
// keywords in FromFontDescription's order: figure, spacing, fraction,
// ordinal, slashed zero (font_features.cc:155-196 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var fontVariantNumericFeatures = []keywordFeature{
	{"lining-nums", [4]byte{'l', 'n', 'u', 'm'}},
	{"oldstyle-nums", [4]byte{'o', 'n', 'u', 'm'}},
	{"proportional-nums", [4]byte{'p', 'n', 'u', 'm'}},
	{"tabular-nums", [4]byte{'t', 'n', 'u', 'm'}},
	{"stacked-fractions", [4]byte{'a', 'f', 'r', 'c'}},
	{"diagonal-fractions", [4]byte{'f', 'r', 'a', 'c'}},
	{"ordinal", [4]byte{'o', 'r', 'd', 'n'}},
	{"slashed-zero", [4]byte{'z', 'e', 'r', 'o'}},
}

// appendKeywordFeatures appends, in table's order, the feature of each
// keyword in value, a font-variant longhand's computed value.
func appendKeywordFeatures(features []textshape.FontFeature, value string, table []keywordFeature) []textshape.FontFeature {
	if value == "normal" {
		return features
	}
	keywords := strings.Fields(value)
	for _, kf := range table {
		if slices.Contains(keywords, kf.keyword) {
			features = append(features, textshape.FontFeature{Tag: kf.tag, Value: 1})
		}
	}
	return features
}

// UprightVerticalFeatures is vert, then features: the list that makes a
// left-to-right shape of an upright character of a vertical line select the
// glyph its top-to-bottom shape selects (uprightVerticalGlyphShaper).
// HarfBuzz enables vert, and nothing else, for a vertical buffer before it
// adds the caller's features, so a vert in features replaces the default
// (go-text/typesetting v0.3.4 harfbuzz/ot_shape.go:259-277, the port of
// hb-ot-shape.cc's hb_ot_shape_collect_features). The result never aliases
// features.
//
// No Blink analog: Blink paints the glyphs of the top-to-bottom shape
// result. Paint needs this because mazarin draws a string shaped left to
// right, not a list of glyphs. What a left-to-right shape still does
// otherwise than a top-to-bottom one, each cluster being drawn alone:
//   - HarfBuzz's horizontal defaults (calt, clig, curs, dist, kern, liga,
//     rclt) stay on;
//   - vert is looked up under the Latin script, which mazarin's draw shapes
//     every string as, where the vertical default is searched for under
//     every script and language system: in Noto Sans CJK SC, U+2026 and
//     U+22EF keep a horizontal form;
//   - the vertical positioning features (vpal, vkrn, vhal) and the glyphs'
//     vertical origins (VORG) are not applied: paint centres each glyph on
//     its horizontal advance.
//
// vrt2 is not added: HarfBuzz does not enable it either.
func UprightVerticalFeatures(features []textshape.FontFeature) []textshape.FontFeature {
	return slices.Concat([]textshape.FontFeature{{Tag: [4]byte{'v', 'e', 'r', 't'}, Value: 1}}, features)
}

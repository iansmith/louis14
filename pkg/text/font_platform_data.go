package text

import (
	"path/filepath"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// SyntheticItalicSkewX is the skew a synthetic italic is drawn with, the
// SkFont::setSkewX of FontPlatformData::CreateSkFont
// (third_party/blink/renderer/platform/fonts/font_platform_data.cc:272 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a point y above the baseline
// moves right by a quarter of y.
const SyntheticItalicSkewX = -1.0 / 4

// SyntheticItalic reports whether the bundled face at fontPath, chosen for
// request, is drawn slanted (FontPlatformData::SyntheticItalic): the
// request is italic, the face is not, and font-synthesis-style allows it.
// This is the rule of FontCache::CreateFontPlatformData for a face of the
// system (platform/fonts/skia/font_cache_skia.cc:341-345 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), where only the italic slope
// itself is synthesized and only under font-synthesis-style: auto. The path
// stands in for the FontPlatformData, whose flag Blink sets when it creates
// the font, so the request and the policy are asked for again here.
//
// An @font-face face is never reported: Blink decides those by another rule
// (CSSSegmentedFontFace::GetFontData, core/css/
// css_segmented_font_face.cc:120-123 @ the same SHA), which louis14 does
// not have. Such a face's path has no directory (syntheticFontPath).
func SyntheticItalic(fontPath string, request fontselection.FontSelectionRequest, synthStyle css.FontSynthesisStyleValue) bool {
	if !SyntheticItalicRequested(request, synthStyle) || filepath.Base(fontPath) == fontPath {
		return false
	}
	return !typefaceForPath(fontPath).italic
}

// SyntheticItalicRequested is the part of SyntheticItalic that does not
// depend on the face: no face is drawn slanted for a request or a policy it
// reports false for.
func SyntheticItalicRequested(request fontselection.FontSelectionRequest, synthStyle css.FontSynthesisStyleValue) bool {
	return request.Slope == fontselection.ItalicSlopeValue && synthStyle == css.FontSynthesisStyleAuto
}

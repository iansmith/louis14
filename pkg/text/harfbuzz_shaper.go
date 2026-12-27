package text

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/wtf"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype/tables"
	"github.com/go-text/typesetting/language"

	"mazarin/textshape"
)

// Blink sources named in this file are
// third_party/blink/renderer/platform/fonts/shaping/harfbuzz_shaper.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b unless another file is named.

// reshapeQueueItemAction is Blink's ReshapeQueueItemAction (:202-206).
// kReshapeQueueReset starts the second pass over the fonts, which ignores
// variation selectors.
type reshapeQueueItemAction int

const (
	kReshapeQueueNextFont reshapeQueueItemAction = iota
	kReshapeQueueRange
	kReshapeQueueReset
)

// reshapeQueueItem is Blink's ReshapeQueueItem: a stretch of text to shape
// with the current font, or the mark to go on to the next font or to start
// over.
type reshapeQueueItem struct {
	action        reshapeQueueItemAction
	startIndex    int
	numCharacters int
}

// fallbackFontStage is HarfBuzzShaper::FallbackFontStage (harfbuzz_shaper.h:
// 115-128 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the names are those @
// feb46ee808abee961e9321277b70b55697d3f8ad). The Last stages are of the last
// font, whose .notdef glyphs are kept. The WithVs ones have met a character
// whose variation no font had yet (kUnmatchedVsGlyphId): a second pass, the
// IgnoreVs ones, takes the first font that has the character.
type fallbackFontStage int

const (
	kIntermediate fallbackFontStage = iota
	kIntermediateWithVs
	kIntermediateIgnoreVs
	kLast
	kLastWithVs
	kLastIgnoreVs
)

// isLastFontToShape is IsLastFontToShape (:413 @
// feb46ee808abee961e9321277b70b55697d3f8ad, as the lines of the next three):
// kLastWithVs is not the last, a second pass follows.
func isLastFontToShape(stage fallbackFontStage) bool {
	return stage == kLast || stage == kLastIgnoreVs
}

// stageNeedsQueueReset is StageNeedsQueueReset (:419).
func stageNeedsQueueReset(stage fallbackFontStage) bool { return stage == kLastWithVs }

// changeStageToLast is ChangeStageToLast (:424).
func changeStageToLast(stage fallbackFontStage) fallbackFontStage {
	switch stage {
	case kIntermediate:
		return kLast
	case kIntermediateWithVs:
		return kLastWithVs
	case kIntermediateIgnoreVs:
		return kLastIgnoreVs
	}
	return stage
}

// changeStageToVs is ChangeStageToVs (:438). The second pass has no
// unmatched characters.
func changeStageToVs(stage fallbackFontStage) fallbackFontStage {
	switch stage {
	case kIntermediate, kIntermediateWithVs:
		return kIntermediateWithVs
	case kLast, kLastWithVs:
		return kLastWithVs
	}
	panic("text: a variation selector was not ignored in the second pass")
}

// canvasRotationInVertical is how the canvas is turned to draw a run of
// vertical text: CanvasRotationInVertical (platform/fonts/
// canvas_rotation_in_vertical.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: the oblique forms.
type canvasRotationInVertical uint8

const (
	canvasRotationRegular canvasRotationInVertical = iota
	canvasRotationUpright
)

// isUpright is IsCanvasRotationInVerticalUpright.
func (c canvasRotationInVertical) isUpright() bool { return c == canvasRotationUpright }

// canvasRotationForRun is CanvasRotationForRun (:471-489).
func canvasRotationForRun(orientation css.FontOrientation, renderOrientation RenderOrientation) canvasRotationInVertical {
	if orientation == css.FontOrientationVerticalUpright ||
		orientation == css.FontOrientationVerticalMixed && renderOrientation == OrientationKeep {
		return canvasRotationUpright
	}
	return canvasRotationRegular
}

// shapeRangeFunc shapes text[start:end], text of one script, with font in
// direction and returns its glyphs in visual order, each with the byte
// offset of its cluster in text: descending in RTL and BTT. A character
// outside font's unicode-range has glyph 0. hanKerning is features for parts of
// it, ascending, besides those of the whole text. ShapeRange (:312 @
// feb46ee808abee961e9321277b70b55697d3f8ad) with the buffer it fills.
type shapeRangeFunc func(font FontDataForRangeSet, start, end int, direction textshape.Direction, script language.Script, mode variationSelectorMode, hanKerning []FontFeatureRange) []ShapeResultGlyph

// isBackward is HB_DIRECTION_IS_BACKWARD.
func isBackward(direction textshape.Direction) bool {
	return direction == textshape.RTL || direction == textshape.BTT
}

// rangeContext is what the segments of one call of Shape share: RangeContext
// (:227 @ feb46ee808abee961e9321277b70b55697d3f8ad).
type rangeContext struct {
	font          *Font
	textDirection geometry.Direction
	// directionOfScript makes each segment take the direction of its script
	// instead of textDirection.
	//
	// no Blink analog: Blink always knows the bidi level of a text. Callers
	// of Font.Shape that give no right-to-left DirectionRun may not.
	directionOfScript bool
	// start and end are the text to shape. A segment may be longer.
	start, end   int
	description  FontDescription
	options      ShapeOptions
	reshapeQueue []reshapeQueueItem

	// shapeRange shapes the text at the description's size.
	shapeRange shapeRangeFunc
	// caps is nil when the text has the font-variant-caps normal.
	caps *capsContext
}

// capsContext is what shapeRangeWithCaps needs besides the rangeContext.
type capsContext struct {
	caseMapping *caseMappingBufferFiller
	// features are the description's for the whole text, featureRanges those
	// for a part of it.
	features      []textshape.FontFeature
	featureRanges []FontFeatureRange
}

// harfBuzzDirection is RangeContext::HarfBuzzDirection.
func (rc *rangeContext) harfBuzzDirection(canvasRotation canvasRotationInVertical, script language.Script) textshape.Direction {
	rtl := rc.textDirection == geometry.DirectionRTL
	if canvasRotation.isUpright() {
		if rtl {
			return textshape.BTT
		}
		return textshape.TTB
	}
	if rtl || rc.directionOfScript && isRightToLeftScript(script) {
		return textshape.RTL
	}
	return textshape.LTR
}

// isRightToLeftScript reports whether horizontal text of script runs right
// to left: getHorizontalDirection of go-text/typesetting v0.3.4
// (harfbuzz/harfbuzz.go:52), HarfBuzz's hb_script_get_horizontal_direction,
// which it does not export.
func isRightToLeftScript(script language.Script) bool {
	switch script {
	case language.Arabic, language.Hebrew, language.Syriac, language.Thaana,
		language.Cypriot, language.Kharoshthi, language.Phoenician, language.Nko,
		language.Lydian, language.Avestan, language.Imperial_Aramaic,
		language.Inscriptional_Pahlavi, language.Inscriptional_Parthian,
		language.Old_South_Arabian, language.Old_Turkic, language.Samaritan,
		language.Mandaic, language.Meroitic_Cursive, language.Meroitic_Hieroglyphs,
		language.Manichaean, language.Mende_Kikakui, language.Nabataean,
		language.Old_North_Arabian, language.Palmyrene, language.Psalter_Pahlavi,
		language.Hatran, language.Adlam, language.Hanifi_Rohingya,
		language.Old_Sogdian, language.Sogdian, language.Elymaic,
		language.Chorasmian, language.Yezidi:
		return true
	}
	return false
}

// FontDescription is what the shaper needs of a style besides the Font:
// Blink's FontDescription, which a louis14 Font does not hold.
type FontDescription struct {
	Size float64
	// Features apply to the whole text: their Start and End must be 0. The
	// shaper gives HarfBuzz only the text around a range, in which they would
	// name other characters.
	Features    []textshape.FontFeature
	Orientation css.FontOrientation
	// EmphasisMark is set for an emphasis mark, whose Size is the mark's: each run
	// has that size, a synthesized small capital too, and no size-adjust of its
	// face (scaledFontData). Blink shapes the mark at the size of its text and then
	// gives the glyph the EmphasisMarkFontData of its run's font (ShapeResult::
	// EmphasisMarkGlyphData, shaping/shape_result.cc:1081-1093, and
	// simple_font_data.cc:302-319 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	// Here the glyphs of a result have the advances they are drawn with.
	EmphasisMark bool
}

// getLanguageFromFontDescription is the language text is shaped in with f:
// that of the OpenType language system font-language-override names, or else
// the locale's (GetLanguageFromFontDescription, :864-882 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func getLanguageFromFontDescription(f *Font) string {
	if f.languageOverride != "" {
		if lang := languageOfOpenTypeTag(f.languageOverride); lang != "" {
			return lang
		}
	}
	return f.locale()
}

// languageOfOpenTypeTag is HarfBuzz's hb_ot_tag_to_language of
// hb_tag_from_string(tag), "" for dflt (src/hb-ot-tag.cc:575-627 and
// src/hb-common.cc:59-76 @ 316e8022228475d7cf35c2b08f6acd5ebf93da57, Chrome
// 159's HarfBuzz): the language that selects the language system tag in a
// font. The shaper (go-text) takes a language, not a tag.
//
// Ported as far as selection needs: of HarfBuzz's table, only the languages
// that select more than the tag's own system are here. A tag with a language
// of that one system ("tr" for TRK) gets HarfBuzz's form for a tag without a
// language, whose private use subtag names the same system.
func languageOfOpenTypeTag(tag string) string {
	t := (tag + "   ")[:4]
	if t == "dflt" {
		return ""
	}
	if lang, ok := languagesOfMoreSystems[t]; ok {
		return lang
	}
	lang := fmt.Sprintf("x-hbot-%x", t)
	// Three letters are taken for an ISO 639-3 code too.
	if t[3] == ' ' && !strings.ContainsFunc(t[:3], func(r rune) bool { return r|0x20 < 'a' || r|0x20 > 'z' }) {
		lang = strings.ToLower(t[:3]) + "-" + lang
	}
	return lang
}

// languagesOfMoreSystems maps the tags whose hb_ot_tag_to_language language
// selects more than the tag's own language system, or others before it, to
// that language: a font is looked through for each system in turn (HarfBuzz's
// src/hb-ot-tag-table.hh @ 316e8022228475d7cf35c2b08f6acd5ebf93da57).
//
// MOL is not HarfBuzz's ro-MD, which go-text takes for MOL alone: go-text's mo
// names MOL and then ROM, as ro-MD does in HarfBuzz.
var languagesOfMoreSystems = map[string]string{
	"ACR ": "acr", "ACY ": "acy", "AKB ": "akb", "AZB ": "azb", "BAL ": "krc",
	"BBC ": "bbc", "BGQ ": "bgq", "BIS ": "bi", "BLK ": "blk", "BTD ": "btd",
	"BTM ": "btm", "BTS ": "bts", "BTX ": "btx", "BTZ ": "btz", "BYV ": "byv",
	"CAK ": "cak", "CBK ": "cbk", "CHP ": "chp", "CRR ": "crx", "DCR ": "cwd",
	"DGO ": "dgo", "DHV ": "dv", "DIQ ": "diq", "DIV ": "dv", "DRI ": "prs",
	"ECR ": "crj", "EMK ": "emk", "FAN ": "acf", "FAN0": "fan", "FAT ": "fat",
	"FMP ": "fmp", "FTA ": "fuf", "FUV ": "fuv", "GKP ": "gkp", "HAI ": "ht",
	"HAL ": "cfm", "HAR ": "hoj", "HMD ": "hmd", "HMO ": "ho", "HMZ ": "hmz",
	"HYE0": "hy", "IND ": "id", "INU ": "iu", "INUK": "iu", "IRI ": "ga",
	"JAM ": "jam", "KAB0": "kab", "KAR ": "krc", "KEA ": "kea", "KEK ": "kek",
	"KHK ": "kca", "KHN ": "kht", "KHS ": "kca", "KHT ": "kht", "KHV ": "kca",
	"KIU ": "kiu", "KJP ": "kjp", "KLM ": "xal", "KOP ": "koi", "KOR ": "ko",
	"KOZ ": "kpv", "KRI ": "kri", "KSW ": "ksw", "KVQ ": "kvq", "KYU ": "kyu",
	"LCR ": "crm", "MAL ": "ml", "MAM ": "mam", "MCR ": "crm", "MFA ": "mfa",
	"MFE ": "mfe", "MIN ": "min", "MIZ ": "lus", "MLN ": "mlq", "MLR ": "ml",
	"MND ": "mnk", "MOL ": "mo", "MON ": "mnw", "MOR ": "ary",
	"MWW ": "mww", "NAG ": "nag", "NAV ": "nv", "NCR ": "csw", "NHC ": "csw",
	"OCR ": "ojs", "PAP0": "pap", "PIH ": "pih", "POH ": "poh", "PWO ": "pwo",
	"QUC ": "quc", "QUH ": "quh", "QVI ": "qvi", "QWH ": "qwh", "RIF ": "rif",
	"RMY ": "rmy", "SAY ": "chp", "SCS ": "scs", "SFM ": "sfm", "SHI ": "shi",
	"SLA ": "den", "SSL ": "xsl", "SWA ": "aii", "TAQ ": "taq", "TCR ": "cwd",
	"THV ": "thv", "THZ ": "thz", "TMH ": "tmh", "TPI ": "tpi", "TTQ ": "ttq",
	"TUA ": "tru", "TWI ": "tw", "TZM ": "tzm", "TZO ": "tzo", "VRO ": "vro",
	"WAG ": "wbr", "WCR ": "crk", "XPE ": "xpe", "YCR ": "crj", "ZGH ": "zgh",
	"ZHTM": "zh-MO",
}

// HarfBuzzShaper shapes a text, or ranges of it. The characters around a
// range are context for it and are not shaped. A shaper is for one goroutine at
// a time. Mirrors HarfBuzzShaper (harfbuzz_shaper.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type HarfBuzzShaper struct {
	text string
	// is8Bit is String::Is8Bit: the text has no character after U+00FF.
	is8Bit bool
	// caseMapping is of the locale last shaped with a font-variant-caps other
	// than normal.
	caseMapping *caseMappingBufferFiller
}

// NewHarfBuzzShaper returns a shaper of text.
func NewHarfBuzzShaper(text string) *HarfBuzzShaper {
	is8Bit := true
	for _, c := range text {
		if c > unicode.MaxLatin1 {
			is8Bit = false
			break
		}
	}
	return &HarfBuzzShaper{text: text, is8Bit: is8Bit}
}

// Shape shapes text[start:end] with font (HarfBuzzShaper::Shape, :1091 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *HarfBuzzShaper) Shape(font *Font, description FontDescription, direction geometry.Direction, start, end int) *ShapeResult {
	return s.ShapeSegments(font, description, direction, start, end, s.segments(description.Orientation, start, end), ShapeOptions{})
}

// ShapeSegments shapes text[start:end], which is that of segments or, when
// there is only one, may be a part of it (HarfBuzzShaper::Shape with one or
// more RunSegmenterRanges, :1138 and :1168 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *HarfBuzzShaper) ShapeSegments(font *Font, description FontDescription, direction geometry.Direction, start, end int, segments []RunSegmenterRange, options ShapeOptions) *ShapeResult {
	result := newShapeResult(start, end-start, direction)
	rc := s.newRangeContext(font, description)
	rc.textDirection, rc.start, rc.end, rc.options = direction, start, end, options
	s.shapeSegments(rc, segments, result)
	return result
}

// segments returns the text's segments up to the end of text[start:end]. They
// depend on the whole text, whatever the range; shapeSegments skips those
// before it. Blink takes 8-bit text for
// horizontal; the check of the orientation makes sure of it.
func (s *HarfBuzzShaper) segments(orientation css.FontOrientation, start, end int) []RunSegmenterRange {
	if s.is8Bit && orientation == css.FontOrientationHorizontal {
		return []RunSegmenterRange{{Start: start, End: end, Script: language.Latin}}
	}
	var segments []RunSegmenterRange
	segmenter := NewRunSegmenter(s.text, orientation)
	for {
		segment, ok := segmenter.Consume()
		if !ok {
			return segments
		}
		segments = append(segments, segment)
		if segment.End >= end {
			return segments
		}
	}
}

// newRangeContext returns the context to shape with font in; the range and
// the direction are the caller's to set.
func (s *HarfBuzzShaper) newRangeContext(font *Font, description FontDescription) *rangeContext {
	description.Features = appendContextualSpacingFeature(description, font.textSpacingTrim)
	features, ranges := splitFeatureRanges(description.Features, s.text)
	rc := &rangeContext{font: font, description: description}
	rc.shapeRange = rc.shapeRangeOf(s.text, description.Size, features, ranges)
	if font.variantCaps != FontVariantCapsNormal {
		rc.caps = &capsContext{caseMapping: s.caseMappingFor(font.locale()), features: features, featureRanges: ranges}
	}
	return rc
}

// caseMappingFor returns the text's caseMappingBufferFiller for locale. The
// shaper keeps it, as layout shapes one text in many ranges.
func (s *HarfBuzzShaper) caseMappingFor(locale string) *caseMappingBufferFiller {
	caseMap := wtf.NewCaseMap(wtf.NewCaseMapLocale(locale))
	if s.caseMapping == nil || s.caseMapping.caseMap != caseMap {
		s.caseMapping = &caseMappingBufferFiller{text: s.text, caseMap: caseMap}
	}
	return s.caseMapping
}

// shapeRangeOf returns the shapeRangeFunc of text at size, with features for the
// whole of it and ranges for parts of it.
func (rc *rangeContext) shapeRangeOf(text string, size float64, features []textshape.FontFeature, ranges []FontFeatureRange) shapeRangeFunc {
	var upright glyphShaper
	if rc.description.Orientation != css.FontOrientationHorizontal {
		upright = uprightVerticalGlyphShaper(size, features)
	}
	return shapeRangeWith(text, getLanguageFromFontDescription(rc.font), rc.font.fontFallbackList.fc.Registry, horizontalGlyphShaper(size, features), upright, ranges)
}

// shapeRangeWithCaps is shapeRange for text of the case behavior in a
// font-variant-caps other than normal, with font at the path and size of
// adjustedFont, which supports the property as support says: the text is put in
// the case, and the features of the property go before the others
// (HarfBuzzShaper::ShapeSegment, platform/fonts/shaping/
// harfbuzz_shaper.cc:1035-1064 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// Before all of them go those of the font's font-feature-settings descriptor,
// where ShapeRange puts the ResolvedFeatures (:328-339 @ the same commit).
// Text in font-variant-caps: normal is still shaped without them, and paint adds
// them (LOU-1292).
func (rc *rangeContext) shapeRangeWithCaps(support openTypeCapsSupport, behavior SmallCapsBehavior, font FontDataForRangeSet, adjustedFont fontPlatformData, start, end int, direction textshape.Direction, script language.Script, mode variationSelectorMode, hanKerning []FontFeatureRange) []ShapeResultGlyph {
	mapped := rc.caps.caseMapping.fill(support.needsCaseChange(behavior), start, end)
	features := slices.Concat(rc.font.fontFallbackList.fc.Registry.FontFeatureSettingsForPath(font.fontPath),
		support.fontFeatureToUse(behavior).features(), rc.caps.features)
	shapeRange := rc.shapeRangeOf(mapped.text, adjustedFont.size, features, mapped.mappedFeatures(rc.caps.featureRanges))
	font.fontPath = adjustedFont.fontPath
	glyphs := shapeRange(font, mapped.mappedOffset(start), mapped.mappedOffset(end), direction, script, mode, mapped.mappedFeatures(hanKerning))
	mapped.setSourceClusters(glyphs, isBackward(direction))
	return glyphs
}

// shapeSegments shapes the part of each segment inside the context's range
// into result.
func (s *HarfBuzzShaper) shapeSegments(rc *rangeContext, segments []RunSegmenterRange, result *ShapeResult) {
	for _, segment := range segments {
		if rc.start < segment.End && rc.end > segment.Start {
			s.shapeSegment(rc, segment, result)
		}
	}
}

// shapeSegment shapes the part of segment inside the context's range into
// result (HarfBuzzShaper::ShapeSegment, :893 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The queue starts with the mark
// for the first font and the whole segment. Each stretch is shaped with the
// current font; what the font has no glyph for is queued again behind one
// mark for the next font (extractShapeResults), until the iterator is at
// its last font, whose .notdef glyphs stay.
//
// When a font has a character but not in its variation, and no font of the
// first pass has it, a second pass starts at the first font again and ignores
// the selectors and font-variant-emoji.
//
// Not ported: incremental font transfer.
func (s *HarfBuzzShaper) shapeSegment(rc *rangeContext, segment RunSegmenterRange, result *ShapeResult) {
	fallbackIterator := rc.font.CreateFontFallbackIterator(applyFontVariantEmojiOnFallbackPriority(segment.FontFallbackPriority, rc.font.variantEmoji))
	rc.reshapeQueue = append(rc.reshapeQueue[:0],
		reshapeQueueItem{action: kReshapeQueueNextFont},
		reshapeQueueItem{action: kReshapeQueueRange, startIndex: segment.Start, numCharacters: segment.End - segment.Start},
	)
	canvasRotation := canvasRotationForRun(rc.description.Orientation, segment.RenderOrientation)
	direction := rc.harfBuzzDirection(canvasRotation, segment.Script)
	hanKerning := NewHanKerning(s.text, segment.Start, segment.End, rc.font.textSpacingTrim)
	fontCycleQueued := false
	var fallbackCharsHint []rune
	var currentFontDataForRangeSet FontDataForRangeSet
	stage := kIntermediate
	mode := getVariationSelectorModeFromFontVariantEmoji(rc.font.variantEmoji)
	needsCapsHandling := rc.caps != nil
	// Of the current font.
	var capsSupport openTypeCapsSupport
	var smallCapsFont simpleFontData
	// The items before next are taken from the queue.
	for next := 0; next < len(rc.reshapeQueue); {
		currentQueueItem := rc.reshapeQueue[next]
		next++

		if currentQueueItem.action != kReshapeQueueRange {
			if currentQueueItem.action == kReshapeQueueReset {
				fallbackIterator.Reset()
				stage, mode = kIntermediateIgnoreVs, kIgnoreVariationSelector
			}
			var ok bool
			fallbackCharsHint, ok = s.collectFallbackHintChars(rc.reshapeQueue[next:], fallbackIterator.NeedsHintList(), fallbackCharsHint)
			if !ok {
				break
			}
			currentFontDataForRangeSet = fallbackIterator.Next(fallbackCharsHint)
			if !currentFontDataForRangeSet.HasFontData() {
				break
			}
			if needsCapsHandling {
				capsSupport = newOpenTypeCapsSupport(currentFontDataForRangeSet.fontPath, rc.description.Size,
					rc.font.variantCaps, !rc.font.noSynthesisSmallCaps, segment.Script)
				smallCapsFont = rc.font.smallCapsFontData(currentFontDataForRangeSet.fontPath, rc.description)
			}
			fontCycleQueued = false
			continue
		}

		if !fallbackIterator.HasNext() {
			stage = changeStageToLast(stage)
		}
		smallCapsBehavior := SmallCapsSameCase
		if capsSupport.needsRunCaseSplitting() {
			// The rest of the item goes where the item was: the queue before
			// next is free, and nothing after it has to move.
			front := rc.reshapeQueue[next-1 : next-1 : next]
			smallCapsBehavior = splitUntilNextCaseChange(s.text, &front, &currentQueueItem)
			next -= len(front)
			if rc.start >= currentQueueItem.startIndex+currentQueueItem.numCharacters || rc.end <= currentQueueItem.startIndex {
				continue
			}
		}
		// The queue item may reach outside the range to shape.
		shapeStart := max(rc.start, currentQueueItem.startIndex)
		shapeEnd := min(rc.end, currentQueueItem.startIndex+currentQueueItem.numCharacters)
		var hanKerningFeatures []FontFeatureRange
		isHanKerned := false
		font := simpleFontData{platformData: fontPlatformData{fontPath: currentFontDataForRangeSet.fontPath, size: rc.description.Size}}
		if rc.description.EmphasisMark {
			font = scaledFontData(font.platformData.fontPath, font.platformData.size)
		} else if capsSupport.needsSyntheticFont(smallCapsBehavior) {
			font = smallCapsFont
		}
		if hanKerning.MayApply() {
			hanKerningFeatures, isHanKerned = hanKerning.AppendFontFeatures(shapeStart, shapeEnd, font, rc.font.locale(), HanKerningOptions{
				IsHorizontal: !canvasRotation.isUpright(),
				IsLineStart:  rc.options.IsLineStart && rc.start == shapeStart,
				ApplyStart:   rc.options.HanKerningStart && rc.start == shapeStart,
				ApplyEnd:     rc.options.HanKerningEnd && rc.end == shapeEnd,
			}, rc.description.Features)
		}
		var glyphs []ShapeResultGlyph
		if needsCapsHandling {
			glyphs = rc.shapeRangeWithCaps(capsSupport, smallCapsBehavior, currentFontDataForRangeSet, font.platformData, shapeStart, shapeEnd, direction, segment.Script, mode, hanKerningFeatures)
		} else {
			glyphs = rc.shapeRange(currentFontDataForRangeSet, shapeStart, shapeEnd, direction, segment.Script, mode, hanKerningFeatures)
		}
		markHanKerned(glyphs, hanKerningFeatures)
		if isHanKerned && hanKerning.lastFontData.hasContextualSpacing {
			font.markContextuallySpaced(glyphs, !canvasRotation.isUpright())
		}
		s.extractShapeResults(rc, &fontCycleQueued, shapeEnd, font.platformData, glyphs, segment.Script, canvasRotation, &stage, result)
		if isHanKerned {
			if unsafeToBreakBefore := hanKerning.UnsafeToBreakBefore(); len(unsafeToBreakBefore) > 0 {
				result.AddUnsafeToBreak(unsafeToBreakBefore)
				hanKerning.ClearUnsafeToBreakBefore()
			}
			if next < len(rc.reshapeQueue) {
				hanKerning.PrepareFallback()
			}
		}
	}
}

// markHanKerned marks the glyphs of the characters that features, which are of
// one character each and sorted, set at half their widths.
func markHanKerned(glyphs []ShapeResultGlyph, features []FontFeatureRange) {
	if len(features) == 0 {
		return
	}
	for i := range glyphs {
		_, glyphs[i].isHanKerned = slices.BinarySearchFunc(features, glyphs[i].CharacterIndex,
			func(f FontFeatureRange, index int) int { return f.Start - index })
	}
}

// applyFontVariantEmojiOnFallbackPriority returns the priority of a segment
// whose own is curr with font-variant-emoji applied: selectors in the text go
// before the property. Mirrors ApplyFontVariantEmojiOnFallbackPriority
// (:184-198; :186-200 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func applyFontVariantEmojiOnFallbackPriority(curr FontFallbackPriority, fontVariantEmoji css.FontVariantEmoji) FontFallbackPriority {
	if !hasVsFallbackPriority(curr) {
		switch fontVariantEmoji {
		case css.FontVariantEmojiEmoji:
			return FontFallbackPriorityEmojiEmoji
		case css.FontVariantEmojiText:
			return FontFallbackPriorityText
		}
	}
	return curr
}

// splitUntilNextCaseChange cuts item, which was taken from the front of
// queue, where the case of its characters changes, puts the rest back and
// returns the behavior of what is left in item (SplitUntilNextCaseChange,
// platform/fonts/shaping/harfbuzz_shaper.cc:770 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func splitUntilNextCaseChange(text string, queue *[]reshapeQueueItem, item *reshapeQueueItem) SmallCapsBehavior {
	limit, behavior, _ := NewSmallCapsIterator(text[item.startIndex : item.startIndex+item.numCharacters]).Consume()
	if limit > 0 && limit < item.numCharacters {
		*queue = slices.Insert(*queue, 0, reshapeQueueItem{kReshapeQueueRange, item.startIndex + limit, item.numCharacters - limit})
		item.numCharacters = limit
	}
	return behavior
}

// collectFallbackHintChars gathers the characters of the stretches queued
// up to the next font mark, for FontFallbackIterator.Next to choose a font
// by; false when there are none. Without needsHintList it stops at the
// first character that has a script of its own, which is all system
// fallback needs (HarfBuzzShaper::CollectFallbackHintChars, :789-845).
func (s *HarfBuzzShaper) collectFallbackHintChars(reshapeQueue []reshapeQueueItem, needsHintList bool, hint []rune) ([]rune, bool) {
	if len(reshapeQueue) == 0 {
		return hint, false
	}
	hint = hint[:0]
	for _, item := range reshapeQueue {
		if item.action == kReshapeQueueNextFont {
			break
		}
		for _, hintChar := range s.text[item.startIndex : item.startIndex+item.numCharacters] {
			hint = append(hint, hintChar)
			if !needsHintList && !isCommonOrInheritedScript(hintChar) {
				return hint, true
			}
		}
	}
	return hint, len(hint) > 0
}

// queueCharacters queues text[start:end] for the next font, behind the one
// mark for it that a pass over the queue adds, or after the last font for the
// second pass (QueueCharacters, :450-469).
func queueCharacters(reshapeQueue *[]reshapeQueueItem, fontCycleQueued *bool, start, end int, stage fallbackFontStage) {
	if !*fontCycleQueued {
		action := kReshapeQueueNextFont
		if stageNeedsQueueReset(stage) {
			action = kReshapeQueueReset
		}
		*reshapeQueue = append(*reshapeQueue, reshapeQueueItem{action: action})
		*fontCycleQueued = true
	}
	*reshapeQueue = append(*reshapeQueue, reshapeQueueItem{action: kReshapeQueueRange, startIndex: start, numCharacters: end - start})
}

// extractShapeResults goes through the glyphs of one shaped stretch, whose
// text ends at shapeEnd, cluster by cluster. A cluster is .notdef when any of
// its glyphs is glyph 0, is the space glyph standing for U+3000 in a font
// that is not the last, or is kUnmatchedVsGlyphId, which also moves stage on
// (:680-697). Each run of consecutive shaped clusters is
// committed to result as a ShapeResultRun in currentFont; each run of .notdef
// clusters is queued for the next font, or committed too when currentFont is
// the last (HarfBuzzShaper::ExtractShapeResults, :627-787; CommitGlyphs,
// :509-556).
//
// Not ported: the fast path for 64 glyphs and more without .notdef
// (:650-658), which commits the same run.
func (s *HarfBuzzShaper) extractShapeResults(rc *rangeContext, fontCycleQueued *bool, shapeEnd int, currentFont fontPlatformData, glyphs []ShapeResultGlyph, script language.Script, canvasRotation canvasRotationInVertical, stage *fallbackFontStage, result *ShapeResult) {
	numGlyphs := len(glyphs)
	if numGlyphs == 0 {
		return
	}
	isLast := func() bool { return isLastFontToShape(*stage) }
	backward := isBackward(rc.harfBuzzDirection(canvasRotation, script))

	// slice is ComputeSlice (:360-407): the text of glyphs [old, new).
	slice := func(oldGlyphIndex, newGlyphIndex int) (start, end int) {
		if !backward {
			start = glyphs[oldGlyphIndex].CharacterIndex
			if newGlyphIndex == numGlyphs {
				return start, shapeEnd
			}
			return start, glyphs[newGlyphIndex].CharacterIndex
		}
		start = glyphs[newGlyphIndex-1].CharacterIndex
		if oldGlyphIndex == 0 {
			return start, shapeEnd
		}
		return start, glyphs[oldGlyphIndex-1].CharacterIndex
	}
	commit := func(oldGlyphIndex, newGlyphIndex int) {
		start, end := slice(oldGlyphIndex, newGlyphIndex)
		result.insertRun(ShapeResultRun{
			FontPath: currentFont.fontPath, FontSize: currentFont.size, StartIndex: start, NumCharacters: end - start, RTL: backward,
			script: script, canvasRotation: canvasRotation,
			// The slices committed from one stretch do not overlap.
			Glyphs: glyphs[oldGlyphIndex:newGlyphIndex:newGlyphIndex],
		})
	}
	queue := func(oldGlyphIndex, newGlyphIndex int) {
		start, end := slice(oldGlyphIndex, newGlyphIndex)
		queueCharacters(&rc.reshapeQueue, fontCycleQueued, start, end, *stage)
	}

	type clusterResult int
	const (
		kUnknown clusterResult = iota
		kShaped
		kNotDef
	)
	currentClusterResult, previousClusterResult := kUnknown, kUnknown
	previousCluster, currentCluster := 0, 0
	lastChangeGlyphIndex, previousClusterStartGlyphIndex := 0, 0

	for glyphIndex, glyph := range glyphs {
		previousCluster = currentCluster
		currentCluster = glyph.CharacterIndex
		glyphResult := kShaped
		if glyph.Glyph == 0 {
			glyphResult = kNotDef
		} else if !isLast() && strings.HasPrefix(s.text[currentCluster:], string(kIdeographicSpace)) &&
			glyph.Glyph == uint32(GlyphForCharacter(currentFont.fontPath, currentFont.size, kSpace)) {
			glyphResult = kNotDef
		} else if glyph.Glyph == kUnmatchedVsGlyphId {
			*stage = changeStageToVs(*stage)
			glyphResult = kNotDef
		}

		if currentCluster != previousCluster {
			if previousClusterResult != currentClusterResult && previousClusterResult != kUnknown {
				if currentClusterResult == kShaped && !isLast() {
					queue(lastChangeGlyphIndex, previousClusterStartGlyphIndex)
				} else {
					commit(lastChangeGlyphIndex, previousClusterStartGlyphIndex)
				}
				lastChangeGlyphIndex = previousClusterStartGlyphIndex
			}
			previousClusterResult = currentClusterResult
			previousClusterStartGlyphIndex = glyphIndex
			currentClusterResult = glyphResult
		} else if glyphResult == kShaped && (currentClusterResult == kShaped || currentClusterResult == kUnknown) {
			currentClusterResult = kShaped
		} else {
			currentClusterResult = kNotDef
		}
	}

	// End of the run.
	if currentClusterResult != previousClusterResult && previousClusterResult != kUnknown && !isLast() {
		if currentClusterResult == kShaped {
			queue(lastChangeGlyphIndex, previousClusterStartGlyphIndex)
			commit(previousClusterStartGlyphIndex, numGlyphs)
		} else {
			commit(lastChangeGlyphIndex, previousClusterStartGlyphIndex)
			queue(previousClusterStartGlyphIndex, numGlyphs)
		}
	} else if currentClusterResult == kNotDef && !isLast() {
		queue(lastChangeGlyphIndex, numGlyphs)
	} else {
		commit(lastChangeGlyphIndex, numGlyphs)
	}
}

// notdefProbe is a character no font has a glyph for (a noncharacter),
// shaped to read a font's .notdef advance.
const notdefProbe = "\uFFFF"

// glyphShaper is how one kind of text — horizontal, or upright in a
// vertical writing mode — is shaped with one font.
type glyphShaper struct {
	// shapeItem shapes the item of params, whose font it sets, with the
	// params' features after those of the whole text, and returns each glyph
	// with the rune index of its cluster within the params' text (mazarin's
	// ShapedGlyph.Cluster) as its CharacterIndex; false when the font cannot be
	// opened or shaped with.
	shapeItem func(fontPath string, params textshape.ShapingParams) ([]ShapeResultGlyph, bool)
	// unopenedAdvance is the advance of c in a font that cannot be
	// opened: an estimate.
	unopenedAdvance func(fontPath string, c rune) float64
	// notdefOffset is the offset of a .notdef glyph louis14 makes itself,
	// for a character the font is not shaped for; nil when it has none.
	notdefOffset func(fontPath string) (x, y float64)
	// round makes whole pixels of the advances and offsets shapeItem gave the
	// glyphs of a run of text, the params' whole one, for text without subpixel
	// positioning; nil leaves them.
	round func(fontPath, text string, glyphs []ShapeResultGlyph)
}

// shapeRounded is shapeItem as a shape result has its glyphs: without subpixel
// positioning at whole pixels. ShapeRange rounds what HarfBuzz gave it
// (platform/fonts/shaping/harfbuzz_shaper.cc:357-359 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and what reads HarfBuzz's glyphs
// apart from a shape result, as HanKerning does, has them as they are.
func (s glyphShaper) shapeRounded(fontPath string, params textshape.ShapingParams) ([]ShapeResultGlyph, bool) {
	glyphs, ok := s.shapeItem(fontPath, params)
	if ok && s.round != nil && !SubpixelPositioning() {
		s.round(fontPath, params.Text, glyphs)
	}
	return glyphs, ok
}

// shape shapes text, all of one direction, without context: HarfBuzz guesses
// the script and the language, and unless rtl is set the direction too.
func (s glyphShaper) shape(fontPath, text string, rtl bool) ([]ShapeResultGlyph, bool) {
	params := textshape.ShapingParams{Text: text}
	if rtl {
		params.Direction = textshape.RTL
	}
	return s.shapeRounded(fontPath, params)
}

// shapeOrNotdef is shape without rtl, with a .notdef glyph for each
// character where the font cannot be opened or shaped with.
func (s glyphShaper) shapeOrNotdef(fontPath, text string) []ShapeResultGlyph {
	glyphs, ok := s.shape(fontPath, text, false)
	if !ok {
		glyphs = s.notdefGlyphs(fontPath, text, 0, false)
	}
	return glyphs
}

// notdefAdvance is the advance of fontPath's .notdef glyph, for c.
func (s glyphShaper) notdefAdvance(fontPath string, c rune) float64 {
	if glyphs, ok := s.shape(fontPath, notdefProbe, false); ok && len(glyphs) > 0 {
		return glyphs[0].Advance
	}
	return s.unopenedAdvance(fontPath, c)
}

// glyphsBackward reports whether glyphs, shaped for a stretch whose bidi
// level makes it right-to-left or not (rtl), are in descending cluster
// order. glyphShaper.shape lets HarfBuzz guess the direction of a stretch that
// is not right-to-left by its level, and does not say what it guessed: Arabic
// in a stretch taken for left-to-right still comes back last cluster first.
// Glyphs of one cluster have the level's direction.
func glyphsBackward(glyphs []ShapeResultGlyph, rtl bool) bool {
	if len(glyphs) == 0 {
		return rtl
	}
	if first, last := glyphs[0].CharacterIndex, glyphs[len(glyphs)-1].CharacterIndex; first != last {
		return first > last
	}
	return rtl
}

// glyphsAtByteOffsets rewrites the clusters of glyphs, which a glyphShaper
// returned for sub as rune indices, into byte offsets of the text sub
// starts at byte start of.
func glyphsAtByteOffsets(glyphs []ShapeResultGlyph, sub string, start int) []ShapeResultGlyph {
	offsets := runeIndexToByteOffsets(sub)
	for i := range glyphs {
		ri := glyphs[i].CharacterIndex
		if ri < 0 || ri >= len(offsets) {
			ri = len(offsets) - 1
		}
		glyphs[i].CharacterIndex = start + offsets[ri]
	}
	return glyphs
}

// kMaxContext is the number of characters before and after a range that
// HarfBuzz looks at (hb_buffer_t::CONTEXT_LENGTH).
const kMaxContext = 5

// withContext returns the item text[start:end] as ShapingParams, with the
// characters HarfBuzz looks at around it, and the byte offset params.Text
// starts at.
func withContext(text string, start, end int) (params textshape.ShapingParams, textStart int) {
	textStart, textEnd := start, end
	for ; params.ItemOffset < kMaxContext && textStart > 0; params.ItemOffset++ {
		_, size := utf8.DecodeLastRuneInString(text[:textStart])
		textStart -= size
	}
	for i := 0; i < kMaxContext && textEnd < len(text); i++ {
		_, size := utf8.DecodeRuneInString(text[textEnd:])
		textEnd += size
	}
	params.Text = text[textStart:textEnd]
	params.ItemLength = utf8.RuneCountInString(text[start:end])
	return params, textStart
}

// shapeRangeWith returns the shapeRangeFunc of text, which is in the language
// lang. It shapes with upright in a vertical direction, else with
// horizontal, and with ranges, ascending, besides the features of those two.
//
// A character outside the font's unicode-range gets glyph 0 with the font's
// .notdef advance, without being shaped: Blink enforces the range where
// HarfBuzz looks a character's glyph up (HarfBuzzFace::GetScaledFont with
// the range set, :343-345), which louis14 cannot hook in mazzy's shaper, so
// the stretches inside the range are shaped one by one. A selector belongs to
// the character before it, whose range alone counts. For want of the same
// hook the characters whose glyph is kUnmatchedVsGlyphId are found apart from
// the shaping, for which registry is asked for the @font-face fonts
// (unmatchedCharacters).
//
// A font that cannot be opened has no glyphs: every character is .notdef,
// advancing by the shaper's estimate when it is the last font's: the
// unopenedAdvanceRatio estimate, which measureWidth rounds over the whole
// text and this leaves unrounded per character. Without subpixel positioning
// both round it per character.
func shapeRangeWith(text, lang string, registry *FontRegistry, horizontal, upright glyphShaper, ranges []FontFeatureRange) shapeRangeFunc {
	return func(font FontDataForRangeSet, start, end int, direction textshape.Direction, script language.Script, mode variationSelectorMode, hanKerning []FontFeatureRange) []ShapeResultGlyph {
		shaper := horizontal
		if direction == textshape.TTB || direction == textshape.BTT {
			shaper = upright
		}
		// The glyphs of each stretch, in logical order of the stretches.
		var spans [][]ShapeResultGlyph
		for spanStart := start; spanStart < end; {
			spanEnd, inRange := unicodeRangeSpan(font, text, spanStart, end)
			var glyphs []ShapeResultGlyph
			shaped := false
			if inRange {
				params, textStart := withContext(text, spanStart, spanEnd)
				params.Direction, params.ExplicitDirection = direction, true
				params.Script, params.Language = textshape.Script(script), lang
				params.Features = append(itemFeatures(hanKerning, text, spanStart, spanEnd, params.ItemOffset),
					itemFeatures(ranges, text, spanStart, spanEnd, params.ItemOffset)...)
				if glyphs, shaped = shaper.shapeRounded(font.fontPath, params); shaped {
					glyphs = glyphsAtByteOffsets(glyphs, params.Text, textStart)
					setUnmatchedGlyphs(glyphs, unmatchedCharacters(registry, font.fontPath, text[spanStart:spanEnd], mode), spanStart, isBackward(direction))
				}
			}
			if !shaped {
				glyphs = shaper.notdefGlyphs(font.fontPath, text[spanStart:spanEnd], spanStart, !inRange)
				if isBackward(direction) {
					slices.Reverse(glyphs)
				}
			}
			if spanStart == start && spanEnd == end {
				return glyphs
			}
			spans = append(spans, glyphs)
			spanStart = spanEnd
		}
		if isBackward(direction) {
			slices.Reverse(spans)
		}
		return slices.Concat(spans...)
	}
}

// splitFeatureRanges returns the features that are for the whole of text, and
// those for a part of it, whose characters are counted from its start: the
// shaper is given items of the text and counts from the start of each.
func splitFeatureRanges(features []textshape.FontFeature, text string) (whole []textshape.FontFeature, ranges []FontFeatureRange) {
	isRange := func(f textshape.FontFeature) bool { return f.Start != 0 || f.End != 0 }
	if !slices.ContainsFunc(features, isRange) {
		return features, nil
	}
	offsets := runeIndexToByteOffsets(text)
	for _, f := range features {
		if !isRange(f) {
			whole = append(whole, f)
			continue
		}
		end := len(offsets) - 1
		if f.End != 0 {
			end = min(int(f.End), end)
		}
		ranges = append(ranges, FontFeatureRange{Tag: f.Tag, Value: f.Value, Start: offsets[min(int(f.Start), end)], End: offsets[end]})
	}
	return whole, ranges
}

// itemFeatures returns the parts of features, which are ascending, that are in
// text[start:end], for ShapingParams whose Text has the character at start as its
// itemOffset-th.
func itemFeatures(features []FontFeatureRange, text string, start, end, itemOffset int) []textshape.FontFeature {
	if len(features) == 0 {
		return nil
	}
	ofItem := make([]textshape.FontFeature, 0, len(features))
	offset, index := start, itemOffset
	for _, feature := range features {
		featureStart, featureEnd := max(feature.Start, start), min(feature.End, end)
		if featureStart >= featureEnd {
			continue
		}
		index += utf8.RuneCountInString(text[offset:featureStart])
		offset = featureStart
		ofItem = append(ofItem, textshape.FontFeature{
			Tag: feature.Tag, Value: feature.Value,
			Start: uint32(index), End: uint32(index + utf8.RuneCountInString(text[featureStart:featureEnd])),
		})
	}
	return ofItem
}

// unicodeRangeSpan returns the end of the stretch of text[start:end] from
// start whose characters are all inside font's unicode-range or all outside
// it, and which of the two; start is below end, and both are on character
// boundaries. A selector stays with the character before it. A font without
// a unicode-range holds every character, so its text is not walked.
//
// It is a function of its own for speed: inside shapeRangeWith's closure
// the code after the shaping call, even when it did not run, slowed this loop
// over every character by 3% of the time of a page of plain text. Measure
// before moving it back. The compiler finds it too large to inline;
// go:noinline keeps it out of the closure should that change.
//
//go:noinline
func unicodeRangeSpan(font FontDataForRangeSet, text string, start, end int) (spanEnd int, inRange bool) {
	if font.IsEntireRange() {
		return end, true
	}
	first, size := utf8.DecodeRuneInString(text[start:end])
	inRange = font.Contains(first)
	spanEnd = start + size
	for spanEnd < end {
		c, size := utf8.DecodeRuneInString(text[spanEnd:end])
		if font.Contains(c) != inRange && !isUnicodeVariationSelector(c) {
			break
		}
		spanEnd += size
	}
	return spanEnd, inRange
}

// setUnmatchedGlyphs makes the glyphs of each cluster with an unmatched
// character kUnmatchedVsGlyphId. unmatched holds the characters' offsets,
// ascending, from byte start of the text.
func setUnmatchedGlyphs(glyphs []ShapeResultGlyph, unmatched []int, start int, backward bool) {
	if len(unmatched) == 0 {
		return
	}
	// From the end of the text to its start: a cluster has the characters
	// from its own offset up to the cluster after it.
	cluster, clusterUnmatched := -1, false
	for i := range glyphs {
		if !backward {
			i = len(glyphs) - 1 - i
		}
		if g := &glyphs[i]; g.CharacterIndex != cluster {
			cluster, clusterUnmatched = g.CharacterIndex, false
			for len(unmatched) > 0 && start+unmatched[len(unmatched)-1] >= cluster {
				unmatched, clusterUnmatched = unmatched[:len(unmatched)-1], true
			}
		}
		if clusterUnmatched {
			glyphs[i].Glyph = kUnmatchedVsGlyphId
		}
	}
}

// notdefGlyphs returns a .notdef glyph for each character of sub but the
// variation selectors after another, in logical order. sub starts at byte
// start of the text. The advance is that of the font at fontPath if it is
// known to open, else the estimate for each character.
func (s glyphShaper) notdefGlyphs(fontPath, sub string, start int, opens bool) []ShapeResultGlyph {
	var notdef ShapeResultGlyph
	if s.notdefOffset != nil {
		notdef.OffsetX, notdef.OffsetY = s.notdefOffset(fontPath)
	}
	if opens {
		first, _ := utf8.DecodeRuneInString(sub)
		notdef.Advance = s.notdefAdvance(fontPath, first)
	}
	glyphs := make([]ShapeResultGlyph, 0, len(sub))
	for i, c := range sub {
		if i > 0 && isUnicodeVariationSelector(c) {
			// HarfBuzz hides it (hb_ot_hide_default_ignorables).
			continue
		}
		notdef.CharacterIndex = start + i
		if !opens {
			notdef.Advance = s.unopenedAdvance(fontPath, c)
		}
		glyphs = append(glyphs, notdef)
	}
	roundHarfBuzzBufferPositions(glyphs)
	return glyphs
}

// unopenedAdvanceRatio is the advance, in ems per byte of text, estimated
// for a font that cannot be opened.
const unopenedAdvanceRatio = 0.6

// shapeItem shapes the item of params with the font at fontPath, as a
// glyphShaper's shapeItem does, and gives the glyphs the advances and offsets
// of HarfBuzz. Only the advance along the line is set, and HarfBuzz's vertical
// one points up (ShapeResult::ComputeGlyphPositions, platform/fonts/shaping/
// shape_result.cc:1547-1552 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func shapeItem(fontPath string, fontSize float64, features []textshape.FontFeature, params textshape.ShapingParams) ([]ShapeResultGlyph, bool) {
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return nil, false
	}
	params.FontID = m.FontID
	params.Features = append(slices.Clip(features), params.Features...)
	params.Text = SeparatorsAsSpaces(params.Text)
	run, err := getLayout().ShapeText(params)
	if err != nil {
		return nil, false
	}
	glyphs := make([]ShapeResultGlyph, len(run.Glyphs))
	for i := range run.Glyphs {
		// Set field by field: a literal is built apart and copied.
		from, to := &run.Glyphs[i], &glyphs[i]
		to.Glyph, to.CharacterIndex = from.GID, int(from.Cluster)
		to.unsafeToBreakBefore = from.UnsafeToBreak
		to.Advance = harfBuzzPositionToFloat(from.XAdvance - from.YAdvance)
		to.OffsetX, to.OffsetY = harfBuzzPositionToFloat(from.XOffset), -harfBuzzPositionToFloat(from.YOffset)
	}
	return glyphs, true
}

// horizontalGlyphShaper shapes with HarfBuzz at fontSize with the style's
// features; a glyph advances by its horizontal advance.
func horizontalGlyphShaper(fontSize float64, features []textshape.FontFeature) glyphShaper {
	return glyphShaper{unopenedAdvance: func(_ string, c rune) float64 {
		return fontSize * unopenedAdvanceRatio * float64(utf8.RuneLen(c))
	}, shapeItem: func(fontPath string, params textshape.ShapingParams) ([]ShapeResultGlyph, bool) {
		return shapeItem(fontPath, fontSize, features, params)
	}, round: func(fontPath, text string, glyphs []ShapeResultGlyph) {
		simpleFontData{platformData: fontPlatformData{fontPath: fontPath, size: fontSize}}.roundHorizontalPositions(text, glyphs)
	}}
}

// harfBuzzPositionToFloat is HarfBuzzPositionToFloat, for mazarin's 26.6
// numbers.
func harfBuzzPositionToFloat(value int32) float64 { return float64(value) / 64 }

// uprightVerticalGlyphShaper shapes upright text of a vertical writing mode
// top to bottom with the style's features; a glyph advances by its font's
// vertical advance (UprightVerticalAdvances) and is offset by its font's
// vertical origin (GetVerticalTranslationsForGlyph), both with what the font's
// positioning adds, such as that of vhal. A mark the font places on its base
// keeps that place (verticalPositioning). Blink adds no
// vertical feature of its own: it sets the buffer direction (RangeContext::
// HarfBuzzDirection, platform/fonts/shaping/harfbuzz_shaper.cc:250-260;
// hb_buffer_set_direction, :341) and hands the description's features to
// hb_shape_full (:324-352 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// HarfBuzz enables vert for a vertical buffer before it adds those
// features, so the author's value of vert replaces the default. Not passed
// here, as in the horizontal shape: the face's ResolvedFeatures, which
// Blink inserts ahead of the description's (:324-337) and louis14 adds at
// paint (render.Renderer.shapeFeatures).
func uprightVerticalGlyphShaper(fontSize float64, features []textshape.FontFeature) glyphShaper {
	face := func(fontPath string) harfBuzzFace {
		return fontPlatformData{fontPath: fontPath, size: fontSize}.GetHarfBuzzFace()
	}
	// glyphOffset returns the function that gives a glyph of fontPath its
	// offset. HarfBuzz subtracts the glyph's vertical origin, minus this
	// translation (HarfBuzzGetGlyphVerticalOrigin,
	// platform/fonts/shaping/harfbuzz_face.cc:271-291 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), from its offset, which the
	// shape result keeps with y down.
	glyphOffset := func(f harfBuzzFace, vd openTypeVerticalData) func(Glyph) (x, y float64) {
		boundsY := f.glyphBoundsY(vd)
		return func(g Glyph) (x, y float64) {
			translationX, translationY := vd.GetVerticalTranslationsForGlyph(g, boundsY)
			return translationX, -translationY
		}
	}
	return glyphShaper{unopenedAdvance: func(fontPath string, _ rune) float64 {
		return face(fontPath).VerticalData().AdvanceHeight(0)
	}, notdefOffset: func(fontPath string) (x, y float64) {
		f := face(fontPath)
		return glyphOffset(f, f.VerticalData())(0)
	}, round: func(_, _ string, glyphs []ShapeResultGlyph) {
		roundHarfBuzzBufferPositions(glyphs)
	}, shapeItem: func(fontPath string, params textshape.ShapingParams) ([]ShapeResultGlyph, bool) {
		if params.Direction != textshape.BTT {
			params.Direction = textshape.TTB
		}
		glyphs, ok := shapeItem(fontPath, fontSize, features, params)
		if !ok {
			return nil, false
		}
		f := face(fontPath)
		vd := f.VerticalData()
		offset := glyphOffset(f, vd)
		// baseCharacter is the character of the glyph the marks after it are
		// placed on, and (moveX, moveY) what a mark on that glyph is moved by.
		baseCharacter := -1
		var moveX, moveY float64
		positioning := newVerticalPositioning(fontPath, fontSize)
		for i, shaped := range glyphs {
			g := &glyphs[i]
			// HarfBuzz sets the advance of most marks and of a
			// default-ignorable character to zero after it has asked the
			// font for it.
			if shaped.Advance != 0 {
				g.Advance = vd.AdvanceHeight(Glyph(g.Glyph)) + positioning.addedAdvance(shaped)
			}
			sameCluster := shaped.CharacterIndex == baseCharacter
			addedX, addedY := positioning.addedOffset(shaped)
			// The font places a glyph with an offset of its own on the base. It
			// need not be a mark by isMark: Liberation Sans has no class for its
			// dot below.
			if sameCluster && (addedX != 0 || addedY != 0) {
				g.OffsetX += moveX
				g.OffsetY += moveY
			} else {
				g.OffsetX, g.OffsetY = offset(Glyph(g.Glyph))
				g.OffsetX += addedX
				g.OffsetY += addedY
				if !sameCluster || !positioning.isMark(shaped) {
					baseCharacter = shaped.CharacterIndex
					moveX, moveY = g.OffsetX-shaped.OffsetX, g.OffsetY-shaped.OffsetY
				}
			}
			// A mark's offset is less the advances from its base up to it. The
			// base comes first bottom to top too: HarfBuzz reverses the
			// graphemes of such a text and shapes it top to bottom
			// (ensureNativeDirection, go-text/typesetting v0.3.4 harfbuzz/
			// unicode.go:450-496).
			moveY -= g.Advance - shaped.Advance
		}
		return glyphs, true
	}}
}

// verticalPositioning tells what the font's positioning (GPOS) did to the glyphs
// HarfBuzz shaped for a vertical line, and which of them are marks. It has no
// Blink analog: Blink gives HarfBuzz its own vertical metrics (harfbuzz_face.cc:
// 271-291 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and
// mazarin's HarfBuzz takes them from its tables, so the glyphs' are changed
// after shaping, where what the font added has to be kept and a placed mark has
// to follow its base.
type verticalPositioning struct {
	// face is the one of the font HarfBuzz shapes with, nil when
	// faceInCurrentProvider has none: the positioning adds nothing then.
	face  *font.Face
	scale float64 // pixels in a font unit
	// openedScale is simpleFontData.openedScale.
	openedScale float64
	// advance is that of each glyph, in pixels, if the font has no vertical
	// metrics: HarfBuzz takes the height of a line then (Font.getGlyphVAdvance
	// and fontHExtentsWithFallback, go-text/typesetting v0.3.4 harfbuzz/
	// font.go:215 and :328).
	advance float64
}

func newVerticalPositioning(fontPath string, fontSize float64) verticalPositioning {
	face := faceInCurrentProvider(fontPath, fontSize)
	if face == nil {
		return verticalPositioning{}
	}
	// The font is opened at the size to the pixel.
	p := verticalPositioning{
		face: face, scale: math.Round(EffectiveFontSize(fontPath, fontSize)) / float64(face.Upem()),
		openedScale: simpleFontData{platformData: fontPlatformData{fontPath: fontPath, size: fontSize}}.openedScale(),
	}
	if !face.HasVerticalMetrics() {
		height := float32(face.Upem())
		if extents, ok := face.FontHExtents(); ok {
			height = extents.Ascender - extents.Descender
		}
		p.advance = float64(height) * p.scale
	}
	return p
}

// addedAdvance is what the font adds to the glyph's advance.
func (p verticalPositioning) addedAdvance(shaped ShapeResultGlyph) float64 {
	if p.face == nil {
		return 0
	}
	advance := p.advance
	if p.face.HasVerticalMetrics() {
		advance = -float64(p.face.VerticalAdvance(font.GID(shaped.Glyph))) * p.scale
	}
	return p.added(shaped.Advance - advance)
}

// addedOffset is what the font adds to the glyph's offset. HarfBuzz sets the
// offset of a glyph that is placed on another one from the other's, and leaves
// any other glyph at minus its own vertical origin (positionDefault and
// propagateAttachmentOffsets, go-text/typesetting v0.3.4 harfbuzz/
// ot_shape.go:650-672, ot_layout_gpos.go).
func (p verticalPositioning) addedOffset(shaped ShapeResultGlyph) (x, y float64) {
	if p.face == nil {
		return 0, 0
	}
	originX, originY := p.face.GlyphVOrigin(font.GID(shaped.Glyph))
	return p.added(shaped.OffsetX + float64(originX)*p.scale), p.added(shaped.OffsetY - float64(originY)*p.scale)
}

// added returns length, the difference of a glyph's advance or offset from the
// one the font's tables give, at the size asked for; 0 for what is only the
// rounding of HarfBuzz to 1/64ths of a pixel, which an offset goes through twice.
func (p verticalPositioning) added(length float64) float64 {
	if math.Abs(length) <= 2.0/64 {
		return 0
	}
	return length * p.openedScale
}

// isMark reports whether HarfBuzz passes over the glyph when it looks for
// the base of a mark: by the font's glyph classes, or, in a font that has
// none, by the advance HarfBuzz set to zero.
func (p verticalPositioning) isMark(shaped ShapeResultGlyph) bool {
	if p.face == nil || p.face.GDEF.GlyphClassDef == nil {
		return shaped.Advance == 0
	}
	return p.face.GDEF.GlyphProps(tables.GlyphID(shaped.Glyph))&tables.GPMark != 0
}

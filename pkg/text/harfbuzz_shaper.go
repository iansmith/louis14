package text

import (
	"slices"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"

	"github.com/go-text/typesetting/language"

	"mazarin/textshape"
)

// Blink sources named in this file are
// third_party/blink/renderer/platform/fonts/shaping/harfbuzz_shaper.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b unless another file is named.

// reshapeQueueItemAction is Blink's ReshapeQueueItemAction. Not ported:
// kReshapeQueueReset, the second pass that ignores variation selectors.
type reshapeQueueItemAction int

const (
	kReshapeQueueNextFont reshapeQueueItemAction = iota
	kReshapeQueueRange
)

// reshapeQueueItem is Blink's ReshapeQueueItem: a stretch of text to shape
// with the current font, or the mark to go on to the next font.
type reshapeQueueItem struct {
	action        reshapeQueueItemAction
	startIndex    int
	numCharacters int
}

// fallbackFontStage is HarfBuzzShaper::FallbackFontStage without its
// variation selector stages: kLast is the last font, whose .notdef glyphs
// are kept.
type fallbackFontStage int

const (
	kIntermediate fallbackFontStage = iota
	kLast
)

// shapeRangeFunc shapes text[start:end] with font and returns its glyphs in
// visual order, each with the byte offset of its cluster in text, and
// whether that order is backward — descending clusters, the direction of
// HarfBuzz's buffer (hb_buffer_get_direction). A character outside font's
// unicode-range has glyph 0. HarfBuzzShaper::ShapeRange (:311-358) with the
// buffer it fills.
type shapeRangeFunc func(font FontDataForRangeSet, start, end int) (glyphs []ShapeResultGlyph, backward bool)

// harfBuzzShaper shapes a text with the fonts of a FontFallbackIterator:
// Blink's HarfBuzzShaper for one segment, a stretch of one direction (and,
// in Blink, one script and orientation).
type harfBuzzShaper struct {
	text       string
	shapeRange shapeRangeFunc
	// spaceGlyph returns font's glyph for a space
	// (SimpleFontData::SpaceGlyph); nil when ideographic spaces are not
	// looked for.
	spaceGlyph func(font FontDataForRangeSet) uint32
}

// shapeSegment shapes text[start:end] into result
// (HarfBuzzShaper::ShapeSegment, :982-1141). The queue starts with the mark
// for the first font and the whole stretch. Each stretch is shaped with the
// current font; what the font has no glyph for is queued again behind one
// mark for the next font (extractShapeResults), until the iterator is at
// its last font, whose .notdef glyphs stay.
//
// Not ported: small-caps splitting (:1047-1067, :1082-1088), han kerning
// (:1103-1115, :1129-1141), variation selectors and emoji font priority.
func (s *harfBuzzShaper) shapeSegment(start, end int, fallbackIterator *FontFallbackIterator, result *ShapeResult) {
	if start >= end {
		return
	}
	reshapeQueue := []reshapeQueueItem{
		{action: kReshapeQueueNextFont},
		{action: kReshapeQueueRange, startIndex: start, numCharacters: end - start},
	}
	fontCycleQueued := false
	var fallbackCharsHint []rune
	var currentFontDataForRangeSet FontDataForRangeSet
	stage := kIntermediate
	for len(reshapeQueue) > 0 {
		currentQueueItem := reshapeQueue[0]
		reshapeQueue = reshapeQueue[1:]

		if currentQueueItem.action != kReshapeQueueRange {
			var ok bool
			fallbackCharsHint, ok = s.collectFallbackHintChars(reshapeQueue, fallbackIterator.NeedsHintList(), fallbackCharsHint)
			if !ok {
				break
			}
			currentFontDataForRangeSet = fallbackIterator.Next(fallbackCharsHint)
			if !currentFontDataForRangeSet.HasFontData() {
				break
			}
			fontCycleQueued = false
			continue
		}

		if !fallbackIterator.HasNext() {
			stage = kLast
		}
		glyphs, backward := s.shapeRange(currentFontDataForRangeSet, currentQueueItem.startIndex, currentQueueItem.startIndex+currentQueueItem.numCharacters)
		s.extractShapeResults(&reshapeQueue, &fontCycleQueued, currentQueueItem, currentFontDataForRangeSet, glyphs, backward, stage, result)
	}
}

// collectFallbackHintChars gathers the characters of the stretches queued
// up to the next font mark, for FontFallbackIterator.Next to choose a font
// by; false when there are none. Without needsHintList it stops at the
// first character that has a script of its own, which is all system
// fallback needs (HarfBuzzShaper::CollectFallbackHintChars, :789-845).
func (s *harfBuzzShaper) collectFallbackHintChars(reshapeQueue []reshapeQueueItem, needsHintList bool, hint []rune) ([]rune, bool) {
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
// mark for it that a pass over the queue adds (QueueCharacters, :450-469).
func queueCharacters(reshapeQueue *[]reshapeQueueItem, fontCycleQueued *bool, start, end int) {
	if !*fontCycleQueued {
		*reshapeQueue = append(*reshapeQueue, reshapeQueueItem{action: kReshapeQueueNextFont})
		*fontCycleQueued = true
	}
	*reshapeQueue = append(*reshapeQueue, reshapeQueueItem{action: kReshapeQueueRange, startIndex: start, numCharacters: end - start})
}

// extractShapeResults goes through the glyphs of one shaped stretch cluster
// by cluster. A cluster is .notdef when any of its glyphs is glyph 0, or is
// the space glyph standing for U+3000 in a font that is not the last
// (:680-697). Each run of consecutive shaped clusters is committed to
// result as a ShapeResultRun in currentFont; each run of .notdef clusters is
// queued for the next font, or committed too when currentFont is the last
// (HarfBuzzShaper::ExtractShapeResults, :627-787; CommitGlyphs, :509-556).
//
// Not ported: the fast path for 64 glyphs and more without .notdef
// (:650-658), which commits the same run, and kUnmatchedVSGlyphId.
func (s *harfBuzzShaper) extractShapeResults(reshapeQueue *[]reshapeQueueItem, fontCycleQueued *bool, currentQueueItem reshapeQueueItem, currentFont FontDataForRangeSet, glyphs []ShapeResultGlyph, backward bool, stage fallbackFontStage, result *ShapeResult) {
	numGlyphs := len(glyphs)
	if numGlyphs == 0 {
		return
	}
	isLast := stage == kLast
	shapeEnd := currentQueueItem.startIndex + currentQueueItem.numCharacters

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
			FontPath: currentFont.fontPath, StartIndex: start, NumCharacters: end - start, RTL: backward,
			// The slices committed from one stretch do not overlap.
			Glyphs: glyphs[oldGlyphIndex:newGlyphIndex:newGlyphIndex],
		})
	}
	queue := func(oldGlyphIndex, newGlyphIndex int) {
		start, end := slice(oldGlyphIndex, newGlyphIndex)
		queueCharacters(reshapeQueue, fontCycleQueued, start, end)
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

	var spaceGlyph uint32
	if s.spaceGlyph != nil && !isLast {
		spaceGlyph = s.spaceGlyph(currentFont)
	}
	for glyphIndex, glyph := range glyphs {
		previousCluster = currentCluster
		currentCluster = glyph.CharacterIndex
		glyphResult := kShaped
		if glyph.Glyph == 0 {
			glyphResult = kNotDef
		} else if spaceGlyph != 0 && glyph.Glyph == spaceGlyph {
			if c, _ := utf8.DecodeRuneInString(s.text[currentCluster:]); c == kIdeographicSpace {
				glyphResult = kNotDef
			}
		}

		if currentCluster != previousCluster {
			if previousClusterResult != currentClusterResult && previousClusterResult != kUnknown {
				if currentClusterResult == kShaped && !isLast {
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
	if currentClusterResult != previousClusterResult && previousClusterResult != kUnknown && !isLast {
		if currentClusterResult == kShaped {
			queue(lastChangeGlyphIndex, previousClusterStartGlyphIndex)
			commit(previousClusterStartGlyphIndex, numGlyphs)
		} else {
			commit(lastChangeGlyphIndex, previousClusterStartGlyphIndex)
			queue(previousClusterStartGlyphIndex, numGlyphs)
		}
	} else if currentClusterResult == kNotDef && !isLast {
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
	// shape shapes a stretch of text and returns each glyph's id, the rune
	// index of its cluster within the stretch (mazzy's
	// ShapedGlyph.Cluster) and its advance in pixels; false when the font
	// cannot be opened or shaped with.
	shape func(fontPath, text string, rtl bool) ([]ShapeResultGlyph, bool)
	// unopenedAdvance is the advance of c in a font that cannot be
	// opened: an estimate.
	unopenedAdvance func(fontPath string, c rune) float64
	// notdefOffsetY is the OffsetY of a .notdef glyph louis14 makes
	// itself, for a character the font is not shaped for; nil when glyphs
	// have no offset.
	notdefOffsetY func(fontPath string) float64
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
// order. mazzy's shaper lets HarfBuzz guess the direction of a stretch that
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

// shapeRangeWith returns the shapeRangeFunc of text that shapes with shape.
//
// A character outside the font's unicode-range gets glyph 0 with the font's
// .notdef advance, without being shaped: Blink enforces the range where
// HarfBuzz looks a character's glyph up (HarfBuzzFace::GetScaledFont with
// the range set, :343-345), which louis14 cannot hook in mazzy's shaper, so
// the stretches inside the range are shaped one by one.
//
// A font that cannot be opened has no glyphs: every character is .notdef,
// advancing by the shaper's estimate when it is the last font's: the
// unopenedAdvanceRatio estimate, which measureWidth rounds over the whole
// text and this leaves unrounded per character.
//
// The stretches of one call are returned in one direction, the first shaped
// stretch's: a stretch HarfBuzz shaped the other way (glyphsBackward) is
// reversed, so the clusters of the whole range run one way, as
// extractShapeResults needs.
func shapeRangeWith(text string, rtl bool, shape glyphShaper) shapeRangeFunc {
	return func(font FontDataForRangeSet, start, end int) ([]ShapeResultGlyph, bool) {
		// The stretches in logical order, each with its glyphs in the
		// order shaping gave them, which backward tells.
		type span struct {
			glyphs   []ShapeResultGlyph
			backward bool
		}
		var spans []span
		backward, haveDirection := rtl, false
		for spanStart := start; spanStart < end; {
			first, size := utf8.DecodeRuneInString(text[spanStart:end])
			inRange := font.Contains(first)
			spanEnd := spanStart + size
			for spanEnd < end {
				c, size := utf8.DecodeRuneInString(text[spanEnd:end])
				if font.Contains(c) != inRange {
					break
				}
				spanEnd += size
			}
			sub := text[spanStart:spanEnd]
			sp := span{}
			shaped := false
			if inRange {
				if sp.glyphs, shaped = shape.shape(font.fontPath, sub, rtl); shaped {
					sp.glyphs = glyphsAtByteOffsets(sp.glyphs, sub, spanStart)
					sp.backward = glyphsBackward(sp.glyphs, rtl)
					if !haveDirection {
						backward, haveDirection = sp.backward, true
					}
				}
			}
			if !shaped {
				// .notdef glyphs made here, in logical order. The advance
				// is the same for every character unless the font cannot
				// be opened.
				notdef, haveNotdef := 0.0, false
				offsetY := 0.0
				if shape.notdefOffsetY != nil {
					offsetY = shape.notdefOffsetY(font.fontPath)
				}
				for i, c := range sub {
					advance := 0.0
					switch {
					case inRange:
						advance = shape.unopenedAdvance(font.fontPath, c)
					case haveNotdef:
						advance = notdef
					default:
						notdef, haveNotdef = shape.notdefAdvance(font.fontPath, c), true
						advance = notdef
					}
					sp.glyphs = append(sp.glyphs, ShapeResultGlyph{CharacterIndex: spanStart + i, Advance: advance, OffsetY: offsetY})
				}
			}
			spans = append(spans, sp)
			spanStart = spanEnd
		}
		// Visual order: backward, the later text comes first.
		if backward {
			slices.Reverse(spans)
		}
		var all []ShapeResultGlyph
		for _, sp := range spans {
			if sp.backward != backward {
				slices.Reverse(sp.glyphs)
			}
			if len(spans) == 1 {
				return sp.glyphs, backward
			}
			all = append(all, sp.glyphs...)
		}
		return all, backward
	}
}

// unopenedAdvanceRatio is the advance, in ems per byte of text, estimated
// for a font that cannot be opened.
const unopenedAdvanceRatio = 0.6

// horizontalGlyphShaper shapes with HarfBuzz at fontSize with the style's
// features; a glyph advances by its horizontal advance.
func horizontalGlyphShaper(fontSize float64, features []textshape.FontFeature) glyphShaper {
	return glyphShaper{unopenedAdvance: func(_ string, c rune) float64 {
		return fontSize * unopenedAdvanceRatio * float64(utf8.RuneLen(c))
	}, shape: func(fontPath, text string, rtl bool) ([]ShapeResultGlyph, bool) {
		m := openFont(fontPath, fontSize)
		if m.FontID < 0 {
			return nil, false
		}
		params := textshape.ShapingParams{Text: SeparatorsAsSpaces(text), FontID: m.FontID, Features: features}
		if rtl {
			params.Direction = textshape.RTL
		}
		run, err := getLayout().ShapeText(params)
		if err != nil {
			return nil, false
		}
		glyphs := make([]ShapeResultGlyph, len(run.Glyphs))
		for i, g := range run.Glyphs {
			glyphs[i] = ShapeResultGlyph{Glyph: g.GID, CharacterIndex: int(g.Cluster), Advance: float64(g.XAdvance) / 64.0}
		}
		return glyphs, true
	}}
}

// uprightVerticalGlyphShaper shapes upright text of a vertical writing mode
// top to bottom with the style's features; a glyph advances by its font's
// vertical advance (UprightVerticalAdvances) and is offset down the line by
// its font's vertical origin (GetVerticalTranslationsForGlyph; its x, half
// the glyph's advance width, is not kept: paint centres the cluster's
// measured width on the central baseline). Blink adds no vertical
// feature of its own: it sets the buffer direction (RangeContext::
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
	// glyphOffsetY returns the function that gives a glyph of fontPath its
	// offset down the line. HarfBuzz subtracts the glyph's vertical origin,
	// minus this translation (HarfBuzzGetGlyphVerticalOrigin,
	// platform/fonts/shaping/harfbuzz_face.cc:271-291 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), from its offset, which the
	// shape result keeps with y down.
	glyphOffsetY := func(f harfBuzzFace, vd openTypeVerticalData) func(Glyph) float64 {
		boundsY := f.glyphBoundsY(vd)
		return func(g Glyph) float64 {
			_, translationY := vd.GetVerticalTranslationsForGlyph(g, boundsY)
			return -translationY
		}
	}
	return glyphShaper{unopenedAdvance: func(fontPath string, _ rune) float64 {
		return face(fontPath).VerticalData().AdvanceHeight(0)
	}, notdefOffsetY: func(fontPath string) float64 {
		f := face(fontPath)
		return glyphOffsetY(f, f.VerticalData())(0)
	}, shape: func(fontPath, text string, _ bool) ([]ShapeResultGlyph, bool) {
		m := openFont(fontPath, fontSize)
		if m.FontID < 0 {
			return nil, false
		}
		run, err := getLayout().ShapeText(textshape.ShapingParams{Text: SeparatorsAsSpaces(text), FontID: m.FontID, Direction: textshape.TTB, Features: features})
		if err != nil {
			return nil, false
		}
		f := face(fontPath)
		vd := f.VerticalData()
		offsetY := glyphOffsetY(f, vd)
		glyphs := make([]ShapeResultGlyph, len(run.Glyphs))
		for i, g := range run.Glyphs {
			glyphs[i] = ShapeResultGlyph{Glyph: g.GID, CharacterIndex: int(g.Cluster), Advance: vd.AdvanceHeight(Glyph(g.GID)), OffsetY: offsetY(Glyph(g.GID))}
		}
		return glyphs, true
	}}
}

// canvasRotationInVertical is how the canvas is turned to draw a run of
// vertical text: CanvasRotationInVertical (platform/fonts/
// canvas_rotation_in_vertical.h). Not ported: the oblique forms.
type canvasRotationInVertical uint8

const (
	canvasRotationRegular canvasRotationInVertical = iota
	canvasRotationUpright
)

// isUpright is IsCanvasRotationInVerticalUpright.
func (c canvasRotationInVertical) isUpright() bool { return c == canvasRotationUpright }

// rangeContext is what the segments of one call of Shape share: RangeContext
// (:227 @ feb46ee808abee961e9321277b70b55697d3f8ad).
type rangeContext struct {
	font          *Font
	textDirection geometry.Direction
	// directionOfScript makes each segment take the direction of its script
	// instead of textDirection.
	//
	// no Blink analog: Blink always knows the bidi level of a text. Callers
	// of Font.Shape without a DirectionRun do not.
	directionOfScript bool
	// start and end are the text to shape. A segment may be longer.
	start, end   int
	orientation  css.FontOrientation
	reshapeQueue []reshapeQueueItem

	shapeRange shapeRangeFunc
	// fontSize is the size to look a font's space glyph up at.
	fontSize float64
}

// FontDescription is what the shaper needs of a style besides the Font:
// Blink's FontDescription, which a louis14 Font does not hold.
type FontDescription struct {
	Size        float64
	Features    []textshape.FontFeature
	Orientation css.FontOrientation
}

// HarfBuzzShaper shapes a text, or ranges of it. The characters around a
// range are context for it and are not shaped. Mirrors HarfBuzzShaper
// (harfbuzz_shaper.h).
//
// Not ported: ShapeOptions, which only han kerning reads.
type HarfBuzzShaper struct {
	text string
	// is8Bit is String::Is8Bit: the text has no character after U+00FF.
	is8Bit bool
}

func NewHarfBuzzShaper(text string) *HarfBuzzShaper { return &HarfBuzzShaper{text: text} }

func (s *HarfBuzzShaper) Shape(font *Font, description FontDescription, direction geometry.Direction, start, end int) *ShapeResult {
	// LOU-1303: not implemented yet.
	return newShapeResult(start, end-start, direction)
}

func (s *HarfBuzzShaper) ShapeSegments(font *Font, description FontDescription, direction geometry.Direction, start, end int, segments []RunSegmenterRange) *ShapeResult {
	// LOU-1303: not implemented yet.
	return newShapeResult(start, end-start, direction)
}

func (s *HarfBuzzShaper) segments(orientation css.FontOrientation, start, end int) []RunSegmenterRange {
	// LOU-1303: not implemented yet.
	return nil
}

func (s *HarfBuzzShaper) extractShapeResults(rc *rangeContext, fontCycleQueued *bool, shapeEnd int, currentFont FontDataForRangeSet, glyphs []ShapeResultGlyph, script language.Script, canvasRotation canvasRotationInVertical, stage fallbackFontStage, result *ShapeResult) {
	// LOU-1303: not implemented yet.
}

func (rc *rangeContext) harfBuzzDirection(canvasRotation canvasRotationInVertical, script language.Script) textshape.Direction {
	// LOU-1303: not implemented yet.
	return 0
}

func splitUntilNextCaseChange(text string, queue *[]reshapeQueueItem, item *reshapeQueueItem) SmallCapsBehavior {
	// LOU-1303: not implemented yet.
	return SmallCapsSameCase
}

func withContext(text string, start, end int) (params textshape.ShapingParams, textStart int) {
	// LOU-1303: not implemented yet.
	return textshape.ShapingParams{}, 0
}

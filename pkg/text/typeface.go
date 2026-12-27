package text

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"sync"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"mazarin/textshape"
)

// typeface is one font's table data, parsed once: its vertical metrics,
// unitsPerEm and face ascender/descender. It stands in for the SkTypeface that
// Blink's OpenTypeVerticalData reads tables from (CopyOpenTypeTable,
// platform/fonts/opentype/open_type_vertical_data.cc:144-152 @
// 5992657f556bcd9d207a4aca187488462f027cab) and that HarfBuzzFace reads the
// head table from. Like OpenTypeVerticalData, which copies what it reads out
// of the typeface, it keeps only the parsed values, never the font bytes, but
// for the tables of a variable font (variable). No Blink analog for the record
// itself: mazzy's GlyphProvider keeps font bytes private, so louis14 parses
// them itself.
type typeface struct {
	once     sync.Once
	path     string // builtin font file, read on first use; "" when registered
	vertical *openTypeVerticalData
	upem     int
	// ascender and descender are FreeType's FT_FaceRec ascender/descender
	// in font units (sfntFaceAscenderDescender).
	ascender, descender int
	// typoAscender and typoDescender are OS/2 sTypoAscender and
	// -sTypoDescender in font units (typoAscenderAndDescender), 0 when the
	// font has no OS/2 table that long.
	typoAscender, typoDescender int
	// glyphYMax is the top of each glyph's bounds in font units, 0 for a
	// glyph with none (harfBuzzFace.glyphBoundsY). Read only for a font
	// whose vertical origins need it, one with vmtx top side bearings and
	// no VORG; nil otherwise.
	glyphYMax []float64
	// loaded reports whether FreeType would load the face: its sfnt
	// tables parse and head.unitsPerEm is within [16, 16384], the range
	// sfnt_load_face accepts (src/sfnt/sfobjs.c:977-985, FreeType @
	// a5877f48fff8dd6cf8d53c505ce055499376aee2, Chromium's DEPS pin at
	// 5992657f556bcd9d207a4aca187488462f027cab). When false the tables
	// above are unusable and VerticalData falls back to FontMetrics.
	loaded bool
	// integerPPEM is whether FreeType sets the font at a whole number of
	// pixels to the em (hasIntegerPPEM).
	integerPPEM bool
	// italic: see isItalicFace.
	italic bool
	// axes are the font's variation axes, nil when it has none, and variable
	// is the font as go-text reads it, nil when it has no axes or go-text
	// does not load it. mvar is its MVAR table.
	axes     []variationAxis
	variable *font.Font
	mvar     tables.MVAR
	// xHeight and capHeight are OS/2's sxHeight and sCapHeight in font units,
	// 0 when the table has none.
	xHeight, capHeight int
	// avgCharWidth is OS/2's xAvgCharWidth, and xMin and xMax are head's, in
	// font units: Font.CharWidths. 0 without the table.
	avgCharWidth, xMin, xMax int
	// underline is the post table's, nil when the font has none.
	underline *underlineUnits
	// aatFeatures is the feat table of a system font with morx and without
	// GSUB, empty for any other (aatFeaturesOf).
	aatFeatures tables.Feat
	// varied is the font at a variation position, for a typeface makeClone
	// made; nil for any other.
	varied *variedFace
}

// underlineUnits are a post table's underlinePosition, positive above the
// baseline, and underlineThickness, in font units.
type underlineUnits struct {
	position, thickness int
}

// variedFace is a variable font at a position. go-text's face keeps what it
// computes, so it is used by one caller at a time.
type variedFace struct {
	mu   sync.Mutex
	face *font.Face
}

// headUnitsPerEmOffset is the offset of the head table's uint16 unitsPerEm.
const headUnitsPerEmOffset = 18

// copyOpenTypeTable returns the table's bytes, nil when the font has no such
// table or does not parse — as Blink's CopyOpenTypeTable resizes its buffer
// to 0 (open_type_vertical_data.cc:144-152 @
// 5992657f556bcd9d207a4aca187488462f027cab). Table extraction is go-text's
// opentype.Loader.
func copyOpenTypeTable(ld *opentype.Loader, tag uint32) []byte {
	if ld == nil {
		return nil
	}
	b, err := ld.RawTable(opentype.Tag(tag))
	if err != nil {
		return nil
	}
	return b
}

// newRegisteredTypeface parses a registered font buffer at once, so the
// record holds no reference to the buffer.
func newRegisteredTypeface(data []byte) *typeface {
	t := &typeface{}
	t.once.Do(func() { t.parse(data) })
	// Chrome's web font decoder drops morx and feat. The registered fonts of the
	// system have neither. To go once decodeWebFont's callers drop the tables
	// themselves (BlinkOTSContext::GetTableAction, platform/fonts/
	// web_font_decoder.cc:125-179 @
	// feb46ee808abee961e9321277b70b55697d3f8ad, and GetTableAction,
	// src/ots.cc:553-571, OTS @ 46bea9879127d0ff1c6601b078e2ce98e83fcd33).
	t.aatFeatures = tables.Feat{}
	return t
}

// load parses a builtin font file's tables on first use.
func (t *typeface) load() {
	t.once.Do(func() {
		data, _ := os.ReadFile(t.path)
		t.parse(data)
	})
}

// parse reads the vertical metrics, unitsPerEm and ascender/descender from
// font file bytes. Web font containers are decoded first and a collection
// reads its first face, so the tables are those of the typeface Skia
// instantiates: Blink decodes WOFF/WOFF2 before making the SkTypeface
// (DecodeFontWithIft, platform/fonts/web_font_decoder.cc:189 @
// 5992657f556bcd9d207a4aca187488462f027cab) and SkFontMgr opens a
// collection at ttc index 0 unless told otherwise.
func (t *typeface) parse(data []byte) {
	if sfnt, err := decodeWebFont(data); err == nil {
		data = sfnt
	}
	var ld *opentype.Loader
	if lds, err := opentype.NewLoaders(bytes.NewReader(data)); err == nil && len(lds) > 0 {
		ld = lds[0]
	}
	get := func(tag uint32) []byte { return copyOpenTypeTable(ld, tag) }
	head := get(tagHead)
	t.vertical = newOpenTypeVerticalData(get)
	if len(t.vertical.topSideBearings) > 0 {
		t.glyphYMax = glyphYMaxOf(ld)
	}
	t.upem = unitsPerEmFromHead(head)
	t.loaded = isValidUnitsPerEm(rawUnitsPerEm(head))
	t.integerPPEM = hasIntegerPPEM(ld, head)
	os2 := get(tagOS2)
	t.ascender, t.descender = sfntFaceAscenderDescender(get(tagHhea), os2)
	t.typoAscender, t.typoDescender = typoAscenderAndDescender(os2)
	t.italic = isItalicFace(head, os2)
	t.xHeight, t.capHeight = os2XHeightAndCapHeight(os2)
	if len(os2) >= os2XAvgCharWidthOffset+2 {
		t.avgCharWidth = i16(os2, os2XAvgCharWidthOffset)
	}
	if len(head) >= headXMaxOffset+2 {
		t.xMin, t.xMax = i16(head, headXMinOffset), i16(head, headXMaxOffset)
	}
	t.underline = postUnderline(get(tagPost))
	t.aatFeatures = aatFeaturesOf(get)
	if t.axes = getVariationAxes(ld); len(t.axes) > 0 {
		t.variable = newVariableFont(ld)
		t.mvar, _, _ = tables.ParseMVAR(get(tagMVAR))
	}
}

// newVariableFont is the font of ld, nil when go-text does not load it, which
// it may also show by a panic.
func newVariableFont(ld *opentype.Loader) (f *font.Font) {
	defer func() {
		if recover() != nil {
			f = nil
		}
	}()
	f, err := font.NewFont(ld)
	if err != nil {
		return nil
	}
	return f
}

// makeClone returns the typeface at a position of its axes:
// SkTypeface::makeClone, as FontCustomPlatformData::GetFontPlatformData calls
// it (platform/fonts/font_custom_platform_data.cc:261 @
// feb46ee808abee961e9321277b70b55697d3f8ad). What changes with the position is
// the glyphs with their advances and bounds, and the metrics FreeType adds the
// MVAR deltas to, in whole font units: the x-height and cap-height, the
// underline's position and thickness, and the ascender and descender, whichever
// table they came from (tt_apply_mvar, src/truetype/ttgxvar.c:1732-1838 @
// a5877f48fff8dd6cf8d53c505ce055499376aee2). The rest Blink reads from the
// font's tables as they are: the vertical metrics (OpenTypeVerticalData),
// OS/2's typographic ascender and descender
// (SimpleFontData::TypoAscenderAndDescender, platform/fonts/
// simple_font_data.cc:362-374 @ feb46ee808abee961e9321277b70b55697d3f8ad), and
// the average character width and the font's bounds, which FreeType leaves as
// they are too.
func (t *typeface) makeClone(position []textshape.FontVariation) (clone *typeface) {
	clone = &typeface{
		vertical: t.vertical, upem: t.upem, ascender: t.ascender, descender: t.descender,
		typoAscender: t.typoAscender, typoDescender: t.typoDescender,
		glyphYMax: t.glyphYMax, loaded: t.loaded, integerPPEM: t.integerPPEM, italic: t.italic,
		xHeight: t.xHeight, capHeight: t.capHeight,
		avgCharWidth: t.avgCharWidth, xMin: t.xMin, xMax: t.xMax,
		aatFeatures: t.aatFeatures,
	}
	if t.underline != nil {
		underline := *t.underline
		clone.underline = &underline
	}
	clone.once.Do(func() {}) // nothing to load
	if t.variable == nil {
		return clone
	}
	design := make([]float32, len(position))
	for i, axis := range position {
		design[i] = axis.Value
	}
	// go-text indexes the tables of a malformed font without checks.
	defer func() { _ = recover() }()
	coords := t.variable.NormalizeVariations(design)
	face := font.NewFace(t.variable)
	face.SetCoords(coords)
	clone.varied = &variedFace{face: face}
	if t.mvar.ItemVariationStore.AxisCount() != len(coords) {
		return clone
	}
	for _, record := range t.mvar.ValueRecords {
		delta := func() int {
			return int(math.Round(float64(t.mvar.ItemVariationStore.GetDelta(record.Index, coords))))
		}
		switch record.ValueTag {
		case mvarHorizontalAscender:
			clone.ascender += delta()
		case mvarHorizontalDescender:
			clone.descender += delta()
		case mvarXHeight:
			clone.xHeight += delta()
		case mvarCapHeight:
			clone.capHeight += delta()
		case mvarUnderlineOffset:
			if clone.underline != nil {
				clone.underline.position += delta()
			}
		case mvarUnderlineSize:
			if clone.underline != nil {
				clone.underline.thickness += delta()
			}
		}
	}
	return clone
}

// The MVAR value tags hasc, hdsc, xhgt, cpht, undo and unds.
const (
	mvarHorizontalAscender  = 0x68617363
	mvarHorizontalDescender = 0x68647363
	mvarXHeight             = 0x78686774
	mvarCapHeight           = 0x63706874
	mvarUnderlineOffset     = 0x756e646f
	mvarUnderlineSize       = 0x756e6473
)

// The offsets of the OS/2 table's xAvgCharWidth and of the head table's xMin
// and xMax.
const (
	os2XAvgCharWidthOffset = 2
	headXMinOffset         = 36
	headXMaxOffset         = 40
)

// The post table's tag, and the offsets in it of underlinePosition and
// underlineThickness.
const (
	tagPost                      = 0x706f7374
	postUnderlinePositionOffset  = 8
	postUnderlineThicknessOffset = 10
)

// postUnderline reads the underline from a post table, nil for a font without
// one.
func postUnderline(post []byte) *underlineUnits {
	if len(post) < postUnderlineThicknessOffset+2 {
		return nil
	}
	return &underlineUnits{position: i16(post, postUnderlinePositionOffset), thickness: i16(post, postUnderlineThicknessOffset)}
}

// The offsets of the OS/2 table's sxHeight and sCapHeight, which a table of
// version 2 or later has.
const (
	os2SxHeightOffset   = 86
	os2SCapHeightOffset = 88
)

// os2XHeightAndCapHeight reads the two heights from an OS/2 table, 0 for one
// without them.
func os2XHeightAndCapHeight(os2 []byte) (xHeight, capHeight int) {
	if len(os2) < os2SCapHeightOffset+2 || binary.BigEndian.Uint16(os2) < 2 {
		return 0, 0
	}
	return i16(os2, os2SxHeightOffset), i16(os2, os2SCapHeightOffset)
}

// read calls f with the face, and returns false when f panics: go-text indexes
// the tables of a malformed font without checks.
func (v *variedFace) read(f func(*font.Face)) (ok bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	f(v.face)
	return true
}

// advanceWidthUnits is g's advance in font units: that of its variation
// position, not rounded as FreeType rounds it, or the hmtx table's, where a
// glyph at or past the last long metric reads that metric. The font has to be
// OpenType.
func (t *typeface) advanceWidthUnits(g Glyph) (advance float64) {
	if t.varied != nil && t.varied.read(func(face *font.Face) { advance = float64(face.HorizontalAdvance(font.GID(g))) }) {
		return advance
	}
	widths := t.vertical.advanceWidths
	return float64(widths[min(int(g), len(widths)-1)])
}

// glyphTop returns the top of g's bounds in font units, 0 when it has none:
// at the typeface's variation position if it has one, else glyphYMax's.
func (t *typeface) glyphTop(g Glyph) float64 {
	if int(g) >= len(t.glyphYMax) {
		return 0
	}
	var extents font.GlyphExtents
	if t.varied != nil && t.varied.read(func(face *font.Face) { extents, _ = face.GlyphExtents(font.GID(g)) }) {
		return float64(extents.YBearing)
	}
	return t.glyphYMax[g]
}

// maxpNumGlyphsOffset is the offset of the maxp table's uint16 numGlyphs.
const maxpNumGlyphsOffset = 4

// glyphYMaxOf returns the top of the bounds of each of a font's glyphs in
// font units: of its outline in glyf, CFF or CFF2, or of its bitmap, as
// go-text reads them; 0 for a glyph with no bounds, and nil when go-text
// does not load the font.
func glyphYMaxOf(ld *opentype.Loader) []float64 {
	maxp := copyOpenTypeTable(ld, tagMaxp)
	f, err := font.NewFont(ld)
	if err != nil || len(maxp) < maxpNumGlyphsOffset+2 {
		return nil
	}
	face := font.NewFace(f)
	yMax := make([]float64, binary.BigEndian.Uint16(maxp[maxpNumGlyphsOffset:]))
	for g := range yMax {
		if extents, ok := face.GlyphExtents(font.GID(g)); ok {
			yMax[g] = float64(extents.YBearing)
		}
	}
	return yMax
}

// The bits of OS/2 fsSelection and of head's macStyle (at
// headMacStyleOffset) that mark a slanted face.
const (
	os2Italic          = 1 << 0
	os2Oblique         = 1 << 9
	headMacStyleOffset = 44
	macStyleItalic     = 1 << 1
)

// isItalicFace reports whether a face is slanted by its own tables: the
// ITALIC or OBLIQUE bit of OS/2 fsSelection, or without an OS/2 table
// (sfntFaceAscenderDescender has what counts as one) the italic bit of
// head's macStyle. It stands for SkTypeface::isItalic, which Blink asks
// (platform/fonts/skia/font_cache_skia.cc:342 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). That these are the bits
// FreeType and Skia read was not checked against their sources (LOU-1245);
// every bundled face's bit agrees with its file name.
func isItalicFace(head, os2 []byte) bool {
	if len(os2) >= os2Version0Size {
		return binary.BigEndian.Uint16(os2[os2FsSelectionOffset:])&(os2Italic|os2Oblique) != 0
	}
	if len(head) >= headMacStyleOffset+2 {
		return binary.BigEndian.Uint16(head[headMacStyleOffset:])&macStyleItalic != 0
	}
	return false
}

// The offset of the head table's flags, and the one that asks for a whole number
// of pixels to the em.
const (
	headFlagsOffset      = 16
	headFlagsIntegerPPEM = 1 << 3
)

// hasIntegerPPEM reports whether FreeType scales the glyphs of ld, whose head
// table is head, from the size rounded to whole pixels: it does those of a font
// with TrueType outlines that asks for it (tt_size_reset, src/truetype/
// ttobjs.c:1319-1326 @ a5877f48fff8dd6cf8d53c505ce055499376aee2).
func hasIntegerPPEM(ld *opentype.Loader, head []byte) bool {
	return len(head) >= headFlagsOffset+2 &&
		binary.BigEndian.Uint16(head[headFlagsOffset:])&headFlagsIntegerPPEM != 0 &&
		ld.HasTable(tagGlyf)
}

// The unitsPerEm range both FreeType (sfnt_load_face, which refuses a face
// outside it) and HarfBuzz (OT::head::get_upem, which reports 1000 instead)
// accept.
const (
	minUnitsPerEm = 16
	maxUnitsPerEm = 16384
)

// rawUnitsPerEm returns head.unitsPerEm, 0 when the head table is missing
// or short.
func rawUnitsPerEm(head []byte) int {
	if len(head) < headUnitsPerEmOffset+2 {
		return 0
	}
	return int(binary.BigEndian.Uint16(head[headUnitsPerEmOffset:]))
}

func isValidUnitsPerEm(upem int) bool { return upem >= minUnitsPerEm && upem <= maxUnitsPerEm }

// unitsPerEmFromHead returns head.unitsPerEm, or 1000 when the head table is
// missing or the value is outside [16, 16384]. Mirrors HarfBuzz's
// OT::head::get_upem (src/hb-ot-head-table.hh, HarfBuzz main; Chromium pins
// HarfBuzz as a DEPS submodule, outside the Chromium SHA), which
// hb_face_get_upem returns to HarfBuzzFace::UnitsPerEmFromHeadTable
// (platform/fonts/shaping/harfbuzz_face.cc:457-460 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func unitsPerEmFromHead(head []byte) int {
	if upem := rawUnitsPerEm(head); isValidUnitsPerEm(upem) {
		return upem
	}
	return 1000
}

// typefaceKey is the (family, variant) a font buffer is registered under, the
// GlyphProvider's own registration key.
type typefaceKey struct {
	family  string
	variant int32
}

var (
	typefacesMu sync.Mutex
	// registeredTypefaces mirrors the GlyphProvider's registered buffers:
	// last registration wins, as in DirectGlyphProvider.RegisterBuffer.
	registeredTypefaces = map[typefaceKey]*typeface{}
	// fileTypefaces caches builtin font files by path. It outlives
	// typefacesByPath's clears, so a file is never parsed twice.
	fileTypefaces = map[string]*typeface{}
	// typefacesByPath caches typefaceForPath's answer per font path, so the
	// hot path takes no lock; written under typefacesMu, and cleared by
	// every registration.
	typefacesByPath sync.Map
	// typefaceClones holds typefaceForPath's answers for varied paths, by
	// unsized path; the path of an @font-face font names its bytes
	// (registeredFontFamily), so no registration changes one. Animated
	// settings make one for each frame, so they are as many as the open
	// instances at most (maxOpenFontInstances).
	typefaceClones   lruCache[string, *typeface]
	typefaceClonesMu sync.Mutex
)

// registerTypeface records the typeface of a font buffer registered under
// (family, variant), parsed now. A new record replaces the old one
// wholesale, so a re-registered family never serves the previous face's
// tables, and the path lookup cache is dropped with it. Called next to every
// GlyphProvider RegisterBuffer (registerFontBuffer, and registerVendoredFonts
// for csstest.Register).
func registerTypeface(family string, variant int32, data []byte) {
	t := newRegisteredTypeface(data)
	typefacesMu.Lock()
	defer typefacesMu.Unlock()
	registeredTypefaces[typefaceKey{family, variant}] = t
	typefacesByPath.Clear()
}

// registerFontBuffer registers a font buffer with r (a GlyphProvider or
// TextLayout) and records its bytes for typefaceForPath.
func registerFontBuffer(r interface {
	RegisterBuffer(family string, variant int32, data []byte) error
}, family string, variant int32, data []byte) error {
	if err := r.RegisterBuffer(family, variant, data); err != nil {
		return err
	}
	registerTypeface(family, variant, data)
	return nil
}

// typefaceForPath returns the loaded typeface openFont resolves fontPath to:
// a registered buffer first, then the font file at fontPath — the provider's
// own registered-before-filesystem order. A path that is neither yields a
// typeface that did not load (VerticalData then uses FontMetrics). A varied
// path yields the font's typeface at that position.
func typefaceForPath(fontPath string) *typeface {
	if t, ok := typefacesByPath.Load(fontPath); ok {
		t := t.(*typeface)
		t.load()
		return t
	}
	if isVariedFontPath(fontPath) {
		return typefaceClone(UnsizedFontPath(fontPath))
	}
	family, variant := FontPathToFamilyVariant(fontPath)
	filePath := baseFontPath(fontPath)
	typefacesMu.Lock()
	t, ok := registeredTypefaces[typefaceKey{family, variant}]
	if !ok {
		if t, ok = fileTypefaces[filePath]; !ok {
			t = &typeface{path: filePath}
			fileTypefaces[filePath] = t
		}
	}
	typefacesByPath.Store(fontPath, t)
	typefacesMu.Unlock()
	t.load()
	return t
}

// typefaceClone returns the typeface of a varied, unsized path.
func typefaceClone(fontPath string) *typeface {
	typefaceClonesMu.Lock()
	defer typefaceClonesMu.Unlock()
	if t, ok := typefaceClones.Get(fontPath); ok {
		return t
	}
	t := typefaceForPath(baseFontPath(fontPath)).makeClone(fontVariationsOfPath(fontPath))
	if typefaceClones.Len() >= maxOpenFontInstances {
		typefaceClones.RemoveOldest()
	}
	typefaceClones.Put(fontPath, t)
	return t
}

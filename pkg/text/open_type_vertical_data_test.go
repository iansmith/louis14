package text

import (
	"encoding/binary"
	"maps"
	"math"
	"path/filepath"
	"testing"

	"github.com/go-text/typesetting/language"

	"louis14/pkg/css"
	"mazarin/textshape"
)

// TestOpenTypeVerticalData_ValidateTableTest (LOU-424): port of Blink's
// OpenTypeVerticalDataTest.ValidateTableTest (platform/fonts/opentype/
// open_type_vertical_data_test.cc:36-48 @
// 5992657f556bcd9d207a4aca187488462f027cab). Blink's TestTable is a Fixed
// plus an Int16, 6 bytes: a buffer of exactly that size validates, one byte
// short does not, one byte long does. The count rows exercise the count
// argument of open_type::ValidateTable (open_type_types.h:69-74 @ the same
// SHA), which LoadMetrics passes for hmtx and vmtx.
func TestOpenTypeVerticalData_ValidateTableTest(t *testing.T) {
	const sizeofTestTable = 6
	for _, tc := range []struct {
		len, count int
		want       bool
	}{
		{sizeofTestTable, 1, true},
		{sizeofTestTable - 1, 1, false},
		{sizeofTestTable + 1, 1, true},
		{2 * sizeofTestTable, 2, true},
		{2*sizeofTestTable - 1, 2, false},
	} {
		if got := validateTable(make([]byte, tc.len), sizeofTestTable, tc.count); got != tc.want {
			t.Errorf("validateTable(len %d, size %d, count %d) = %v, want %v", tc.len, sizeofTestTable, tc.count, got, tc.want)
		}
	}
}

// metricsHeaderTable returns a 36-byte hhea or vhea table whose last field
// (numberOfHMetrics / numOfLongVerMetrics, offset 34) is n. The layout is
// Blink's HheaTable / VheaTable (open_type_vertical_data.cc:55-89 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func metricsHeaderTable(n uint16) []byte {
	b := make([]byte, 36)
	binary.BigEndian.PutUint16(b[34:], n)
	return b
}

// longMetricsTable returns an hmtx or vmtx table of (advance, side bearing)
// entries, Blink's HmtxTable / VmtxTable::Entry (open_type_vertical_data.cc:
// 91-113 @ 5992657f556bcd9d207a4aca187488462f027cab), side bearings 0.
func longMetricsTable(advances ...uint16) []byte {
	b := make([]byte, 4*len(advances))
	for i, a := range advances {
		binary.BigEndian.PutUint16(b[4*i:], a)
	}
	return b
}

// tableGetter is a CopyOpenTypeTable over an in-memory table map; a missing
// tag returns nil, as CopyOpenTypeTable resizes the buffer to 0.
func tableGetter(tables map[uint32][]byte) func(uint32) []byte {
	return func(tag uint32) []byte { return tables[tag] }
}

// TestOpenTypeVerticalData_AdvanceHeight (LOU-424): with vertical metrics,
// AdvanceHeight is the glyph's vmtx advance (an unsigned 16-bit value) times
// size_per_unit_, and a glyph at or past numOfLongVerMetrics reads the last
// long metric. Mirrors OpenTypeVerticalData::AdvanceHeight
// (platform/fonts/opentype/open_type_vertical_data.cc:289-300 @
// 5992657f556bcd9d207a4aca187488462f027cab). Expected values are hand
// arithmetic at 80px over 1024 units per em.
func TestOpenTypeVerticalData_AdvanceHeight(t *testing.T) {
	v := newOpenTypeVerticalData(tableGetter(map[uint32][]byte{
		tagHhea: metricsHeaderTable(2),
		tagHmtx: longMetricsTable(500, 600),
		tagVhea: metricsHeaderTable(4),
		tagVmtx: longMetricsTable(1024, 0, 256, 40000),
	}))
	v.SetScaleAndFallbackMetrics(80.0/1024, 0, 99)
	if !v.IsOpenType() || !v.HasVerticalMetrics() {
		t.Fatalf("IsOpenType, HasVerticalMetrics = %v, %v; want true, true", v.IsOpenType(), v.HasVerticalMetrics())
	}
	for _, tc := range []struct {
		g    Glyph
		want float64
	}{
		{0, 80},
		{1, 0}, // a real 0 advance, not the height fallback
		{2, 20},
		{3, 3125}, // 40000 read unsigned
		{9, 3125}, // past numOfLongVerMetrics: the last long metric
	} {
		if got := v.AdvanceHeight(tc.g); got != tc.want {
			t.Errorf("AdvanceHeight(%d) = %v, want %v", tc.g, got, tc.want)
		}
	}
}

// TestOpenTypeVerticalData_LoadMetricsGates (LOU-424): every early return of
// OpenTypeVerticalData::LoadMetrics (platform/fonts/opentype/
// open_type_vertical_data.cc:154-240 @
// 5992657f556bcd9d207a4aca187488462f027cab) leaves advance_heights_ empty, so
// HasVerticalMetrics is false and AdvanceHeight returns height_fallback_
// unscaled (:298-299). IsOpenType is true once hhea and hmtx loaded (:158-184).
func TestOpenTypeVerticalData_LoadMetricsGates(t *testing.T) {
	full := func() map[uint32][]byte {
		return map[uint32][]byte{
			tagHhea: metricsHeaderTable(2),
			tagHmtx: longMetricsTable(500, 600),
			tagVhea: metricsHeaderTable(2),
			tagVmtx: longMetricsTable(1000, 1000),
		}
	}
	for _, tc := range []struct {
		name     string
		edit     func(map[uint32][]byte)
		openType bool
	}{
		{"no hhea", func(m map[uint32][]byte) { delete(m, tagHhea) }, false},
		{"numberOfHMetrics 0", func(m map[uint32][]byte) { m[tagHhea] = metricsHeaderTable(0) }, false},
		{"hmtx shorter than numberOfHMetrics", func(m map[uint32][]byte) { m[tagHmtx] = longMetricsTable(500) }, false},
		{"no vhea", func(m map[uint32][]byte) { delete(m, tagVhea) }, true},
		{"short vhea", func(m map[uint32][]byte) { m[tagVhea] = m[tagVhea][:35] }, true},
		{"numOfLongVerMetrics 0", func(m map[uint32][]byte) { m[tagVhea] = metricsHeaderTable(0) }, true},
		{"vmtx shorter than numOfLongVerMetrics", func(m map[uint32][]byte) { m[tagVmtx] = longMetricsTable(1000) }, true},
		{"vhea without vmtx", func(m map[uint32][]byte) { delete(m, tagVmtx) }, true},
	} {
		tables := full()
		tc.edit(tables)
		v := newOpenTypeVerticalData(tableGetter(tables))
		v.SetScaleAndFallbackMetrics(1, 0, 99)
		if v.HasVerticalMetrics() {
			t.Errorf("%s: HasVerticalMetrics = true, want false", tc.name)
		}
		if got := v.AdvanceHeight(0); got != 99 {
			t.Errorf("%s: AdvanceHeight(0) = %v, want the height fallback 99", tc.name, got)
		}
		if v.IsOpenType() != tc.openType {
			t.Errorf("%s: IsOpenType = %v, want %v", tc.name, v.IsOpenType(), tc.openType)
		}
	}
}

// TestOpenTypeVerticalData_HasVerticalMetricsFonts (LOU-424): the vertical
// data a font's HarfBuzzFace builds from the font file. ChTestShortZero.woff
// (WPT css-values resource) has vhea/vmtx: upem 1024, its "0" glyph's vmtx
// advance 256, so 20px at 80px. The builtin Liberation Serif (upem 2048),
// Ahem.ttf (upem 1000) and the other css-values fonts have no vhea/vmtx.
// Table facts from an independent sfnt table read of each file, not from
// louis14 output.
func TestOpenTypeVerticalData_HasVerticalMetricsFonts(t *testing.T) {
	fr := NewFontRegistry()
	shortZero := registerTestFace(t, fr, "LOU424-HVM-ShortZero", "ChTestShortZero.woff", fetchCSSValuesResource)
	exTest := registerTestFace(t, fr, "LOU424-HVM-ExTest", "ExTest.woff", fetchCSSValuesResource)
	icFull := registerTestFace(t, fr, "LOU424-HVM-IcFull", "IcTestFullWidth.woff2", fetchCSSValuesResource)
	zeroW := registerTestFace(t, fr, "LOU424-HVM-ZeroW", "ChTestZeroWidthZero.woff", fetchCSSValuesResource)
	serif := DefaultFontConfig().resolveBuiltinFamily("serif", false, false)

	t.Run("ChTestShortZero", func(t *testing.T) {
		face := fontPlatformData{fontPath: shortZero, size: 80}.GetHarfBuzzFace()
		if got := face.UnitsPerEmFromHeadTable(); got != 1024 {
			t.Errorf("UnitsPerEmFromHeadTable = %d, want 1024", got)
		}
		vd := face.VerticalData()
		if !vd.HasVerticalMetrics() {
			t.Fatal("HasVerticalMetrics = false, want true")
		}
		zero := GlyphForCharacter(shortZero, 80, kDigitZero)
		if zero == 0 {
			t.Fatal("fixture: ChTestShortZero has no '0' glyph")
		}
		if got := vd.AdvanceHeight(zero); got != 20 {
			t.Errorf("AdvanceHeight('0') at 80px = %v, want 20 (256/1024 em)", got)
		}
	})

	for _, tc := range []struct {
		name, path string
		upem       int
	}{
		{"LiberationSerif", serif, 2048},
		{"Ahem.ttf", "../../fonts/Ahem.ttf", 1000},
		{"ExTest", exTest, 0},
		{"IcTestFullWidth", icFull, 0},
		{"ChTestZeroWidthZero", zeroW, 0},
	} {
		face := fontPlatformData{fontPath: tc.path, size: 20}.GetHarfBuzzFace()
		if face.VerticalData().HasVerticalMetrics() {
			t.Errorf("%s: HasVerticalMetrics = true, want false", tc.name)
		}
		if tc.upem != 0 {
			if got := face.UnitsPerEmFromHeadTable(); got != tc.upem {
				t.Errorf("%s: UnitsPerEmFromHeadTable = %d, want %d", tc.name, got, tc.upem)
			}
		}
	}
}

// vorgTable returns a VORG table: version 1.0, defaultVertOriginY, then the
// (glyphIndex, vertOriginY) metrics, Blink's VORGTable
// (open_type_vertical_data.cc:114-133 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). With no metrics the table is
// still sizeof(VORGTable), which holds one metric.
func vorgTable(defaultVertOriginY int16, metrics ...[2]int) []byte {
	b := make([]byte, 8+4*max(len(metrics), 1))
	binary.BigEndian.PutUint16(b, 1)
	binary.BigEndian.PutUint16(b[4:], uint16(defaultVertOriginY))
	binary.BigEndian.PutUint16(b[6:], uint16(len(metrics)))
	for i, m := range metrics {
		binary.BigEndian.PutUint16(b[8+4*i:], uint16(m[0]))
		binary.BigEndian.PutUint16(b[10+4*i:], uint16(int16(m[1])))
	}
	return b
}

// vmtxTable returns a vmtx table of (advance 1000, top side bearing) long
// metrics followed by extra top side bearings.
func vmtxTable(longTopSideBearings, extraTopSideBearings []int16) []byte {
	b := make([]byte, 0, 4*len(longTopSideBearings)+2*len(extraTopSideBearings))
	for _, tsb := range longTopSideBearings {
		b = binary.BigEndian.AppendUint16(b, 1000)
		b = binary.BigEndian.AppendUint16(b, uint16(tsb))
	}
	for _, tsb := range extraTopSideBearings {
		b = binary.BigEndian.AppendUint16(b, uint16(tsb))
	}
	return b
}

// TestOpenTypeVerticalData_GetVerticalTranslationsForGlyph (LOU-1300): the
// translation from a glyph's vertical origin (top centre of its cell) to its
// horizontal one. x is minus half the hmtx advance. y is, in order: the
// glyph's VORG vertOriginY, or the table's default for a glyph without an
// entry and for glyph 0; with vmtx and no VORG, the top of the glyph's
// bounds minus its top side bearing; with neither, minus the fallback
// ascent. Mirrors OpenTypeVerticalData::GetVerticalTranslationsForGlyphs
// (platform/fonts/opentype/open_type_vertical_data.cc:303-358 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Expected values are hand
// arithmetic at 20px over 1000 units per em.
func TestOpenTypeVerticalData_GetVerticalTranslationsForGlyph(t *testing.T) {
	const sizePerUnit = 20.0 / 1000
	horizontal := map[uint32][]byte{
		tagHhea: metricsHeaderTable(2),
		tagHmtx: longMetricsTable(500, 1000),
	}
	with := func(extra map[uint32][]byte) openTypeVerticalData {
		tables := maps.Clone(horizontal)
		maps.Copy(tables, extra)
		v := newOpenTypeVerticalData(tableGetter(tables))
		v.SetScaleAndFallbackMetrics(sizePerUnit, 16.25, 20)
		return *v
	}
	// The top of glyph g's bounds in these fonts: 15+g px above the baseline
	// (SkRect::y() is negative above it).
	boundsY := func(g Glyph) float64 { return -15 - float64(g) }
	type want struct {
		glyph Glyph
		x, y  float64
	}
	for _, tc := range []struct {
		name    string
		data    openTypeVerticalData
		hasVORG bool
		want    []want
	}{
		{"VORG", with(map[uint32][]byte{
			tagVhea: metricsHeaderTable(1),
			tagVmtx: vmtxTable([]int16{100}, nil),
			tagVORG: vorgTable(880, [2]int{0, 700}, [2]int{5, 820}, [2]int{7, -120}),
		}), true, []want{
			{5, -10, -16.4}, // 820 units
			{7, -10, 2.4},   // a negative vertOriginY
			{6, -10, -17.6}, // no entry: the default, 880 units
			{0, -5, -17.6},  // glyph 0 reads the default whatever its entry
		}},
		{"VORG without metrics", with(map[uint32][]byte{
			tagVhea: metricsHeaderTable(1),
			tagVmtx: vmtxTable([]int16{100}, nil),
			tagVORG: vorgTable(880),
		}), true, []want{{3, -10, -17.6}}},
		{"vmtx", with(map[uint32][]byte{
			tagVhea: metricsHeaderTable(2),
			tagVmtx: vmtxTable([]int16{100, 50}, []int16{-25, 200}),
		}), false, []want{
			{0, -5, -17},    // -15 - 100 units
			{1, -10, -17},   // -16 - 50 units
			{2, -10, -16.5}, // the first extra top side bearing, -25 units
			{3, -10, -22},
			{9, -10, -28}, // past the table: the last top side bearing
		}},
		{"no vertical metrics", with(nil), false, []want{{1, -10, -16.25}, {0, -5, -16.25}}},
		{"VORG without vhea is not read", with(map[uint32][]byte{
			tagVORG: vorgTable(880),
		}), false, []want{{1, -10, -16.25}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.data.HasVORG(); got != tc.hasVORG {
				t.Errorf("HasVORG = %v, want %v", got, tc.hasVORG)
			}
			for _, w := range tc.want {
				x, y := tc.data.GetVerticalTranslationsForGlyph(w.glyph, boundsY)
				if math.Abs(x-w.x) > 1e-9 || math.Abs(y-w.y) > 1e-9 {
					t.Errorf("glyph %d: translation (%v, %v), want (%v, %v)", w.glyph, x, y, w.x, w.y)
				}
			}
		})
	}
}

// TestShapeUprightVertical_GlyphOffset (LOU-1300): each glyph of an upright
// vertical shape carries its offset down the line, from the top of its cell
// to its baseline, from its own font: Noto Sans CJK's VORG (the table's
// default, 880 of 1000 units, for the ideograph U+56FD) for the glyph that
// font draws, and Ahem's ascent (800 of 1000 units; Ahem has no vhea) for
// Ahem's. Blink: HarfBuzz subtracts the origin HarfBuzzGetGlyphVerticalOrigin
// returns (platform/fonts/shaping/harfbuzz_face.cc:271-291 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) from the glyph's offset, which
// the shape result keeps (HarfBuzzRunGlyphData's offset). Table facts from an
// independent sfnt read of the font files.
func TestShapeUprightVertical_GlyphOffset(t *testing.T) {
	fc := DefaultFontConfig()
	cjk := fc.FontPathForFamily("Noto Sans CJK SC", weightRequest(false), false, false)
	font := fc.NewFont("Ahem", weightRequest(false), false, true, true, css.FontSynthesisStyleAuto)
	result := font.ShapeUprightVertical("X\u56fd", 20, nil)
	if len(result.Runs) != 2 || result.Runs[1].FontPath != cjk {
		t.Fatalf("fixture: want an Ahem run and a %s run, got %+v", filepath.Base(cjk), result.Runs)
	}
	for i, want := range []float64{16, 17.6} {
		glyphs := result.Runs[i].Glyphs
		if len(glyphs) != 1 {
			t.Fatalf("run %d: glyphs = %+v, want 1", i, glyphs)
		}
		if got := glyphs[0].OffsetY; math.Abs(got-want) > 1e-9 {
			t.Errorf("run %d: OffsetY = %v, want %v", i, got, want)
		}
	}
}

// TestHarfBuzzFace_VerticalTranslationFromVmtx (LOU-1300): a font with vmtx
// and no VORG takes the top of the glyph's bounds, rounded out to whole
// pixels as SkFontGetBoundsForGlyph does for a font without subpixel
// positioning (platform/fonts/skia/skia_text_metrics.cc:144-154 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), minus the top side bearing.
// MPLUS1-Regular_without-cmap14-subset.ttf (WPT css-fonts resource, upem
// 1000) has two glyphs: glyph 1 with yMax 572 and a top side bearing of 308
// (the bare one after vmtx's single long metric), and an empty glyph 0 with
// a top side bearing of -427, whose bounds are empty. Table facts from an
// independent sfnt read of the file. At 20px: floor(-11.44) - 6.16, and
// 0 + 8.54.
func TestHarfBuzzFace_VerticalTranslationFromVmtx(t *testing.T) {
	path := filepath.Join("..", "visualtest", "testdata", "wpt-css3", "css-fonts", "resources", "vs", "MPLUS1-Regular_without-cmap14-subset.ttf")
	face := fontPlatformData{fontPath: path, size: 20}.GetHarfBuzzFace()
	vd := face.VerticalData()
	if !vd.HasVerticalMetrics() || vd.HasVORG() {
		t.Fatalf("fixture: HasVerticalMetrics, HasVORG = %v, %v; want true, false", vd.HasVerticalMetrics(), vd.HasVORG())
	}
	for _, tc := range []struct {
		glyph Glyph
		want  float64
	}{{1, -18.16}, {0, 8.54}} {
		if _, y := vd.GetVerticalTranslationsForGlyph(tc.glyph, face.glyphBoundsY(vd)); math.Abs(y-tc.want) > 1e-9 {
			t.Errorf("glyph %d: translation y = %v, want %v", tc.glyph, y, tc.want)
		}
	}
}

// TestShapeUprightVertical_UnshapedGlyphOffset (LOU-1300): a .notdef glyph
// louis14 makes itself, for a character outside its font's unicode-range or
// of a font that cannot be opened, is still offset by its font's vertical
// origin: Ahem's ascent, 16px at 20px, or the ascent FontAscentFromFont
// gives for a font that cannot be opened.
func TestShapeUprightVertical_UnshapedGlyphOffset(t *testing.T) {
	const missing = "/nonexistent/LOU1300-missing.ttf"
	shape := shapeRangeWith("a", defaultLocale, nil, glyphShaper{}, uprightVerticalGlyphShaper(20, nil), nil)
	for _, tc := range []struct {
		name string
		font FontDataForRangeSet
		want float64
	}{
		{"outside the unicode-range", FontDataForRangeSet{fontPath: DefaultFontConfig().Ahem, ranges: []css.UnicodeRange{{From: 'A', To: 'Z'}}}, 16},
		{"unopenable font", FontDataForRangeSet{fontPath: missing}, FontAscentFromFont(20, missing, nil)},
	} {
		if tc.want <= 0 {
			t.Fatalf("%s: fixture: want an ascent > 0, got %v", tc.name, tc.want)
		}
		if glyphs := shape(tc.font, 0, 1, textshape.TTB, language.Latin, kUseSpecifiedVariationSelector, nil); len(glyphs) != 1 || glyphs[0].OffsetY != tc.want {
			t.Errorf("%s: glyphs = %+v, want one with OffsetY %v", tc.name, glyphs, tc.want)
		}
	}
}

package text

import "encoding/binary"

// openTypeVerticalData holds a typeface's vertical metrics: the vmtx advance
// heights, and the scale and fallback that turn them into pixels at one font
// size. Mirrors Blink's OpenTypeVerticalData (platform/fonts/opentype/
// open_type_vertical_data.h:42-75 @ 5992657f556bcd9d207a4aca187488462f027cab),
// keeping its member and method names: advanceWidths / advanceHeights are
// advance_widths_ / advance_heights_ (:66-67), sizePerUnit / heightFallback
// are size_per_unit_ / height_fallback_ (:72, :74).
//
// topSideBearings, vertOriginY, defaultVertOriginY and ascentFallback are
// top_side_bearings_, vert_origin_y_, default_vert_origin_y_ and
// ascent_fallback_ (open_type_vertical_data.h:68-73 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Not ported, because no louis14 code reads it: vertical_glyph_map_. Pixel
// values are float64, louis14's metric type, where Blink uses float.
type openTypeVerticalData struct {
	advanceWidths      []uint16
	advanceHeights     []uint16
	topSideBearings    []int16
	vertOriginY        map[Glyph]int16
	defaultVertOriginY int16
	sizePerUnit        float64
	ascentFallback     float64
	heightFallback     int
}

// The layout of the tables loadMetrics reads (tags tagHhea, tagHmtx, tagVhea,
// tagVmtx): an hhea / vhea header is a Fixed plus 16 Int16/UInt16 fields,
// sizeof HheaTable / VheaTable, whose last field is the metrics count,
// number_of_h_metrics / num_of_long_ver_metrics; an hmtx / vmtx long metric is
// a UInt16 advance then an Int16 side bearing, HmtxTable / VmtxTable::Entry.
// Mirrors open_type_vertical_data.cc:55-113 @
// 5992657f556bcd9d207a4aca187488462f027cab.
const (
	sizeofMetricsHeaderTable = 36
	metricsHeaderCountOffset = 34
	sizeofLongMetricsEntry   = 4
	// A long metric's side bearing, and the bare Int16 top side bearings
	// that follow vmtx's long metrics.
	longMetricsSideBearingOffset = 2
	sizeofTopSideBearing         = 2
)

// The layout of the VORG table: two UInt16 versions, the Int16
// default_vert_origin_y, the UInt16 num_vert_origin_y_metrics, then the
// metrics, each a UInt16 glyph_index and an Int16 vert_origin_y. Blink's
// VORGTable declares one metric, so sizeof(VORGTable) is the header plus a
// metric. Mirrors open_type_vertical_data.cc:114-133 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
const (
	sizeofVORGHeader                = 8
	vorgDefaultVertOriginYOffset    = 4
	vorgNumVertOriginYMetricsOffset = 6
	sizeofVertOriginYMetrics        = 4
	vertOriginYMetricsYOffset       = 2
	sizeofVORGTable                 = sizeofVORGHeader + sizeofVertOriginYMetrics
)

// newOpenTypeVerticalData loads the vertical metrics of the typeface whose
// tables copyOpenTypeTable returns (nil for a missing table). Mirrors the
// OpenTypeVerticalData constructor, which calls LoadMetrics on the typeface
// (open_type_vertical_data.cc:140-142 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func newOpenTypeVerticalData(copyOpenTypeTable func(tag uint32) []byte) *openTypeVerticalData {
	v := &openTypeVerticalData{}
	v.loadMetrics(copyOpenTypeTable)
	return v
}

// validateTable reports whether buffer holds count records of size bytes.
// Mirrors open_type::ValidateTable (platform/fonts/opentype/
// open_type_types.h:69-74 @ 5992657f556bcd9d207a4aca187488462f027cab).
func validateTable(buffer []byte, size, count int) bool {
	return len(buffer) >= size*count
}

// loadMetrics reads hhea and hmtx (without them the font is not OpenType),
// then vhea (without it the font has no vertical metrics), the optional
// VORG, and vmtx: its advance heights and, when there is no VORG, its top
// side bearings, the long metrics' and then the bare ones that follow them.
// Every invalid or missing table returns early with what loaded so far.
// Mirrors OpenTypeVerticalData::LoadMetrics (open_type_vertical_data.cc:
// 154-278 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): hhea/hmtx :158-184,
// vhea :186-200, VORG :202-221, vmtx :223-243, top side bearings :245-277.
func (v *openTypeVerticalData) loadMetrics(copyOpenTypeTable func(tag uint32) []byte) {
	// metricsCount is the header's number of long metrics, 0 when the
	// header is invalid.
	metricsCount := func(headerTag uint32) int {
		header := copyOpenTypeTable(headerTag)
		if !validateTable(header, sizeofMetricsHeaderTable, 1) {
			return 0
		}
		return int(binary.BigEndian.Uint16(header[metricsHeaderCountOffset:]))
	}
	// advances returns the advance of each of the count long metrics.
	advances := func(metrics []byte, count int) []uint16 {
		if !validateTable(metrics, sizeofLongMetricsEntry, count) {
			return nil
		}
		out := make([]uint16, count)
		for i := range out {
			out[i] = binary.BigEndian.Uint16(metrics[i*sizeofLongMetricsEntry:])
		}
		return out
	}
	countHmtxEntries := metricsCount(tagHhea)
	if countHmtxEntries == 0 {
		return
	}
	if v.advanceWidths = advances(copyOpenTypeTable(tagHmtx), countHmtxEntries); v.advanceWidths == nil {
		return
	}
	countVmtxEntries := metricsCount(tagVhea)
	if countVmtxEntries == 0 {
		return
	}

	// Load VORG. This table is optional.
	if vorg := copyOpenTypeTable(tagVORG); validateTable(vorg, sizeofVORGTable, 1) {
		count := int(binary.BigEndian.Uint16(vorg[vorgNumVertOriginYMetricsOffset:]))
		// RequiredSize (:129-132): sizeof(VORGTable) plus count-1 metrics,
		// so the header alone for a table without metrics.
		if len(vorg) >= sizeofVORGHeader+sizeofVertOriginYMetrics*count {
			v.defaultVertOriginY = int16(i16(vorg, vorgDefaultVertOriginYOffset))
			v.vertOriginY = make(map[Glyph]int16, max(count, 1))
			if count == 0 {
				// Add one entry so that HasVORG becomes true.
				v.vertOriginY[0] = v.defaultVertOriginY
			}
			for i := range count {
				m := vorg[sizeofVORGHeader+sizeofVertOriginYMetrics*i:]
				v.vertOriginY[Glyph(binary.BigEndian.Uint16(m))] = int16(i16(m, vertOriginYMetricsYOffset))
			}
		}
	}

	vmtx := copyOpenTypeTable(tagVmtx)
	if v.advanceHeights = advances(vmtx, countVmtxEntries); v.advanceHeights == nil {
		return
	}

	// VORG is the preferred way to calculate the vertical origin, so load
	// the top side bearings from vmtx only if VORG is missing.
	if v.HasVORG() {
		return
	}
	sizeExtra := len(vmtx) - sizeofLongMetricsEntry*countVmtxEntries
	if sizeExtra%sizeofTopSideBearing != 0 {
		return
	}
	v.topSideBearings = make([]int16, countVmtxEntries+sizeExtra/sizeofTopSideBearing)
	for i := range v.topSideBearings {
		offset := i*sizeofLongMetricsEntry + longMetricsSideBearingOffset
		if i >= countVmtxEntries {
			offset = countVmtxEntries*sizeofLongMetricsEntry + (i-countVmtxEntries)*sizeofTopSideBearing
		}
		v.topSideBearings[i] = int16(i16(vmtx, offset))
	}
}

// SetScaleAndFallbackMetrics sets the font units to pixels scale, and the
// vertical origin and the advance used when the font has no vertical
// metrics. Mirrors OpenTypeVerticalData::SetScaleAndFallbackMetrics
// (open_type_vertical_data.cc:280-286 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (v *openTypeVerticalData) SetScaleAndFallbackMetrics(sizePerUnit, ascent float64, height int) {
	v.sizePerUnit = sizePerUnit
	v.ascentFallback = ascent
	v.heightFallback = height
}

// IsOpenType reports whether hhea and hmtx loaded. Mirrors
// OpenTypeVerticalData::IsOpenType (open_type_vertical_data.h:53 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func (v openTypeVerticalData) IsOpenType() bool { return len(v.advanceWidths) > 0 }

// HasVerticalMetrics reports whether vhea and vmtx loaded. Mirrors
// OpenTypeVerticalData::HasVerticalMetrics (open_type_vertical_data.h:54 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func (v openTypeVerticalData) HasVerticalMetrics() bool { return len(v.advanceHeights) > 0 }

// HasVORG reports whether a VORG table loaded. Mirrors
// OpenTypeVerticalData::HasVORG (open_type_vertical_data.h:65 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (v openTypeVerticalData) HasVORG() bool { return len(v.vertOriginY) > 0 }

// AdvanceHeight is g's vertical advance in pixels: its vmtx advance times the
// scale, where a glyph at or past the last long metric reads that metric; with
// no vertical metrics, the height fallback. Mirrors
// OpenTypeVerticalData::AdvanceHeight (open_type_vertical_data.cc:289-300 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func (v openTypeVerticalData) AdvanceHeight(g Glyph) float64 {
	if n := len(v.advanceHeights); n > 0 {
		return float64(v.advanceHeights[min(int(g), n-1)]) * v.sizePerUnit
	}
	// No vertical info in the font file; use height as advance.
	return float64(v.heightFallback)
}

// GetVerticalTranslationsForGlyph returns the translation, in pixels with y
// down, from g's vertical origin (the top centre of its cell in a vertical
// line) to its horizontal origin (on the baseline, at its left): x is minus
// half its hmtx advance; y is minus its VORG vertOriginY, or the table's
// default for a glyph without an entry and for glyph 0; without VORG, the
// top of the glyph's bounds minus its vmtx top side bearing; and with no
// vertical metrics, minus the ascent fallback. boundsY is the top of the
// glyph's bounds at the font's size, negative above the baseline
// (SkFontGetBoundsForGlyph's SkRect::y()); it is called on the vmtx path
// only. Blink DCHECKs that the font is OpenType; one that is not (louis14:
// a typeface whose tables do not parse) has no advance to halve and takes
// the ascent fallback. Mirrors
// OpenTypeVerticalData::GetVerticalTranslationsForGlyphs for one glyph
// (open_type_vertical_data.cc:303-358 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which HarfBuzzGetGlyphVerticalOrigin,
// its one caller, hands one glyph and negates into the glyph's vertical
// origin (platform/fonts/shaping/harfbuzz_face.cc:271-291 @ the same SHA).
func (v openTypeVerticalData) GetVerticalTranslationsForGlyph(g Glyph, boundsY func(Glyph) float64) (x, y float64) {
	if !v.IsOpenType() {
		return 0, -v.ascentFallback
	}
	x = -float64(v.advanceWidths[min(int(g), len(v.advanceWidths)-1)]) * v.sizePerUnit / 2

	// For Y, try VORG first.
	if v.HasVORG() {
		if g != 0 {
			if vertOriginY, ok := v.vertOriginY[g]; ok {
				return x, -float64(vertOriginY) * v.sizePerUnit
			}
		}
		return x, -float64(v.defaultVertOriginY) * v.sizePerUnit
	}

	// If no VORG, try vmtx next.
	if n := len(v.topSideBearings); n > 0 {
		return x, boundsY(g) - float64(v.topSideBearings[min(int(g), n-1)])*v.sizePerUnit
	}

	// No vertical info in the font file; use ascent as vertical origin.
	return x, -v.ascentFallback
}

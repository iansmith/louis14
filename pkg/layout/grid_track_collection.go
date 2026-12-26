package layout

import (
	"math"
	"slices"
)

// gridLayoutTrackCollection is the sized tracks of one axis of a grid.
// Mirrors GridLayoutTrackCollection (grid_track_collection.h:157-356 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :174 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink keeps sets of tracks and
// their offsets, and derives a set's size from two of them; louis14 has one
// track per set, so a set index is a track index, and keeps a size per track.
type gridLayoutTrackCollection struct {
	// offsets is where each track starts, relative to the content box
	// (Blink's are to the border box).
	offsets, sizes []float64
	// gap is the resolved row-gap or column-gap.
	gap float64
	// gutterSize is the distance between two tracks: the gap and the space
	// the content alignment distributes between them, measured between the
	// first two offsets when there are two (GutterSize,
	// grid_track_collection.h:262 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :269 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	gutterSize float64
	// trackSizes are the track sizing functions, as they resolved at the
	// size the tracks were sized at (TrackSpanProperties in Blink,
	// grid_track_collection.h:35 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Set in a grid with
	// subgrids and in those, and for the rows of any grid in a fragmentation
	// context.
	trackSizes []gridTrackSize
	// extra is set for the tracks a subgrid takes from its parent grid.
	extra subgridExtraMargins
}

// subgridExtraMargins are the extra margins that a subgrid's items get in a
// subgridded axis: the subgrid's margin, border,
// scrollbar and padding at its outer edges (start and end), and half of the
// difference between its gutter and its parent's (gutterDelta) at every
// inner edge. A grid with tracks of its own has none. These are
// GridTrackCollectionBase's accumulated_gutter_size_delta_ and
// accumulated_{start,end}_extra_margin_ (grid_track_collection.h:341-343 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type subgridExtraMargins struct {
	gutterDelta, start, end float64
}

// startExtraMargin is the extra margin at the start of the track at begin
// (StartExtraMargin, grid_track_collection.cc:570-574 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :546-550 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *gridLayoutTrackCollection) startExtraMargin(begin int) float64 {
	if begin > 0 {
		return c.extra.gutterDelta / 2
	}
	return c.extra.start
}

// endExtraMargin is the extra margin at the end of the track before end
// (EndExtraMargin, grid_track_collection.cc:576-581 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :552-557 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *gridLayoutTrackCollection) endExtraMargin(end int) float64 {
	if end < len(c.sizes) {
		return c.extra.gutterDelta / 2
	}
	return c.extra.end
}

// hasNonDefiniteTrack reports whether one of the tracks has no fixed size.
// Mirrors GridLayoutTrackCollection::HasNonDefiniteTrack
// (grid_track_collection.cc:954 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *gridLayoutTrackCollection) hasNonDefiniteTrack() bool {
	return slices.ContainsFunc(c.trackSizes, func(trackSize gridTrackSize) bool {
		_, definite := trackSize.definiteSize()
		return !definite
	})
}

// subgridTrackSpan is where a subgrid takes the tracks of one of its axes
// from: the tracks from begin to end (exclusive) of its parent grid, in
// reverse order when isOppositeDirection. outerStart and outerEnd are the
// subgrid's margin, border, scrollbar and padding at each side, in its own
// direction, and gutter is its gutter size.
type subgridTrackSpan struct {
	begin, end           int
	isOppositeDirection  bool
	outerStart, outerEnd float64
	gutter               float64
}

// createSubgridTrackCollection is the subgrid's collection of the tracks in
// span, which are c's. A subgrid's gutter shares its center with the parent's,
// so a wider one takes from the tracks at both of its sides, and the outermost
// tracks lose the subgrid's margin, border and padding too. Mirrors
// CreateSubgridTrackCollection (grid_track_collection.cc:638-737 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :614-713 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *gridLayoutTrackCollection) createSubgridTrackCollection(span subgridTrackSpan) gridLayoutTrackCollection {
	n := span.end - span.begin
	delta := span.gutter - c.gutterSize
	inheritedStart, inheritedEnd := c.startExtraMargin(span.begin), c.endExtraMargin(span.end)
	if span.isOppositeDirection {
		inheritedStart, inheritedEnd = inheritedEnd, inheritedStart
	}
	sub := gridLayoutTrackCollection{
		gap: span.gutter, gutterSize: span.gutter,
		extra: subgridExtraMargins{
			gutterDelta: delta + c.extra.gutterDelta,
			start:       span.outerStart + inheritedStart, end: span.outerEnd + inheritedEnd,
		},
	}
	sub.sizes = slices.Clone(c.sizes[span.begin:span.end])
	sub.trackSizes = slices.Clone(c.trackSizes[span.begin:span.end])
	if span.isOppositeDirection {
		slices.Reverse(sub.sizes)
		slices.Reverse(sub.trackSizes)
	}
	for i := range n - 1 {
		sub.sizes[i] -= delta / 2
		sub.sizes[i+1] -= delta / 2
	}
	sub.sizes[0] -= span.outerStart
	sub.sizes[n-1] -= span.outerEnd
	sub.offsets = make([]float64, n)
	for i := 1; i < n; i++ {
		sub.offsets[i] = sub.offsets[i-1] + sub.sizes[i-1] + span.gutter
	}
	return sub
}

// equal reports whether the tracks of c have the geometry of other's, those of
// an unknown size included (GridLayoutTrackCollection::operator==,
// grid_track_collection.cc:485-496 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *gridLayoutTrackCollection) equal(other *gridLayoutTrackCollection) bool {
	same := func(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }
	return c.gap == other.gap && c.gutterSize == other.gutterSize && c.extra == other.extra &&
		slices.EqualFunc(c.offsets, other.offsets, same) && slices.EqualFunc(c.sizes, other.sizes, same)
}

// subgridAreaSize is the size of the area of a subgrid that spans the tracks
// from begin to end: with the space distributed between the tracks, unlike
// calculateSetSpanSize (LOU-1412).
func (c *gridLayoutTrackCollection) subgridAreaSize(begin, end int) float64 {
	return c.spanSize(begin, end, c.gutterSize)
}

// calculateSetSpanSize is the size of the tracks from begin to end
// (exclusive), including the gaps between them. Mirrors
// CalculateSetSpanSize (grid_track_collection.cc:601-619 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :577-595 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with two differences: the gap
// does not include the space distributed between the tracks (LOU-1412), and
// the gaps next to a collapsed auto-fit track count, for which Blink has no
// set (gridTracksSpanSize leaves them out). It is never negative: the outer
// tracks of a subgrid can be, when its padding is larger than they are.
func (c *gridLayoutTrackCollection) calculateSetSpanSize(begin, end int) float64 {
	return c.spanSize(begin, end, c.gap)
}

// spanSize is the size of the tracks from begin to end (exclusive) with a
// gutter between every two.
func (c *gridLayoutTrackCollection) spanSize(begin, end int, gutter float64) float64 {
	total := 0.0
	for i := begin; i < end && i < len(c.sizes); i++ {
		total += c.sizes[i]
		if i > begin {
			total += gutter
		}
	}
	return max(0, total)
}

// finalizeSetsGeometry computes the tracks' offsets and gutter from their
// sizes, aligned in available by contentAlign, the value of justify-content
// or align-content. A position alignment applies negative free space too
// (unsafe by default); space-between, -around and -evenly distribute only
// non-negative free space, and are start-aligned with their gaps otherwise.
// Mirrors ComputeFirstSetGeometry
// (grid_track_sizing_algorithm.cc:180-320 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :180-303 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and FinalizeSetsGeometry
// (grid_track_collection.cc:1094 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1056 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *gridLayoutTrackCollection) finalizeSetsGeometry(available float64, contentAlign string) {
	n := len(c.sizes)
	freeSpace := available - c.calculateSetSpanSize(0, n)

	offset := 0.0
	gutter := c.gap
	switch contentAlign {
	case "center":
		offset = freeSpace / 2
	case "end", "flex-end":
		offset = freeSpace
	case "space-between":
		if n > 1 && freeSpace >= 0 {
			gutter += freeSpace / float64(n-1)
		}
	case "space-around":
		if n > 0 && freeSpace >= 0 {
			extra := freeSpace / float64(n)
			offset = extra / 2
			gutter += extra
		}
	case "space-evenly":
		if freeSpace >= 0 {
			extra := freeSpace / float64(n+1)
			offset = extra
			gutter += extra
		}
	}

	c.setOffsets(offset, gutter)
}

// setOffsets computes the tracks' offsets from their sizes, the first one's
// being offset, and their gutter. A track whose size is not known yet takes
// none (CacheDefiniteSetsGeometry and CacheInitializedSetsGeometry,
// grid_track_collection.cc:1051-1092 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *gridLayoutTrackCollection) setOffsets(offset, gutter float64) {
	c.offsets, c.gutterSize = make([]float64, len(c.sizes)), gutter
	for i, size := range c.sizes {
		c.offsets[i] = offset
		if !math.IsNaN(size) {
			offset += size
		}
		offset += gutter
	}
	if len(c.sizes) < 2 {
		return
	}
	// Measured from the offsets rather than set to gutter: they differ by a
	// rounding residue that decides, in placeMainGaps, whether a gap starting
	// at the fragmentainer's end is dropped. Blink's LayoutUnits have none.
	c.gutterSize = c.offsets[1] - c.offsets[0]
	if first := c.sizes[0]; !math.IsNaN(first) {
		c.gutterSize -= first
	}
}

// adjustSingleSetOffset moves the start of a track by delta, and with it the
// end of the track before: that one grows by delta and the moved one shrinks
// by it. index may be the line after the last track. Mirrors
// AdjustSingleSetOffset (grid_track_collection.cc:583-587 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :559-563 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), where a set's size is the
// distance between two set offsets.
func (c *gridLayoutTrackCollection) adjustSingleSetOffset(index int, delta float64) {
	if index > 0 {
		c.sizes[index-1] += delta
	}
	if index < len(c.offsets) {
		c.offsets[index] += delta
		c.sizes[index] -= delta
	}
}

// adjustSetOffsets moves the tracks at and after index by delta: the track
// before it grows by delta. Mirrors AdjustSetOffsets
// (grid_track_collection.cc:589-595 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :565-571 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *gridLayoutTrackCollection) adjustSetOffsets(index int, delta float64) {
	if index > 0 {
		c.sizes[index-1] += delta
	}
	for i := index; i < len(c.offsets); i++ {
		c.offsets[i] += delta
	}
}

// resetGutterKeepingOffsets makes the gutter the gap again, which leaves out
// the space distributed between the tracks, without moving them: a track then
// reaches to where the next one starts, less the gap, and the last one grows as
// much. That is the state of a Blink collection after BuildSets, which sets
// gutter_size_ alone, when no FinalizeSetsGeometry follows
// (grid_track_collection.cc:601-619, :1094, :1120-1135 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *gridLayoutTrackCollection) resetGutterKeepingOffsets() {
	excess := c.gutterSize - c.gap
	for i := range c.sizes {
		c.sizes[i] += excess
	}
	c.gutterSize = c.gap
}

// clone copies the offsets and sizes, which adjustSingleSetOffset and
// adjustSetOffsets write.
func (c gridLayoutTrackCollection) clone() gridLayoutTrackCollection {
	c.offsets, c.sizes = slices.Clone(c.offsets), slices.Clone(c.sizes)
	return c
}

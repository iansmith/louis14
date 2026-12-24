package layout

import "slices"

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
	// first two offsets, or 0 with fewer than two tracks (GutterSize,
	// grid_track_collection.h:262 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :269 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	gutterSize float64
	// trackSizes are the track sizing functions, as they resolved at the
	// size the tracks were sized at (TrackSpanProperties in Blink,
	// grid_track_collection.h:35 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Set for the rows of a grid
	// in a fragmentation context only.
	trackSizes []gridTrackSize
}

// calculateSetSpanSize is the size of the tracks from begin to end
// (exclusive), including the gaps between them. Mirrors
// CalculateSetSpanSize (grid_track_collection.cc:601-619 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :577-595 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with two differences: the gap
// does not include the space distributed between the tracks (LOU-1412), and
// the gaps next to a collapsed auto-fit track count, for which Blink has no
// set (gridTracksSpanSize leaves them out).
func (c *gridLayoutTrackCollection) calculateSetSpanSize(begin, end int) float64 {
	total := 0.0
	for i := begin; i < end && i < len(c.sizes); i++ {
		total += c.sizes[i]
		if i > begin {
			total += c.gap
		}
	}
	return total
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

	c.offsets = make([]float64, n)
	for i, size := range c.sizes {
		c.offsets[i] = offset
		offset += size
		offset += gutter
	}
	// Measured from the offsets rather than set to gutter: they differ by a
	// rounding residue that decides, in placeMainGaps, whether a gap starting
	// at the fragmentainer's end is dropped. Blink's LayoutUnits have none.
	if n > 1 {
		c.gutterSize = c.offsets[1] - c.offsets[0] - c.sizes[0]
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

// clone copies the offsets and sizes, which adjustSingleSetOffset and
// adjustSetOffsets write.
func (c gridLayoutTrackCollection) clone() gridLayoutTrackCollection {
	c.offsets, c.sizes = slices.Clone(c.offsets), slices.Clone(c.sizes)
	return c
}

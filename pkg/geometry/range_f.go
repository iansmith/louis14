package geometry

import "math"

// RangeF is a range between two positions on an axis, gfx::RangeF
// (ui/gfx/range/range_f.h:20 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// Its larger end is excluded. A range may run backwards (Start > End).
type RangeF struct {
	Start, End float64
}

// invalidRangeF mirrors RangeF::InvalidRange (range_f.h:32).
var invalidRangeF = RangeF{Start: math.MaxFloat32, End: math.MaxFloat32}

// ClosedRangeF returns the range that includes both start and end: the
// larger one is moved to the next representable number. Mirrors
// RangeF::ClosedRange (ui/gfx/range/range_f.cc:19-26 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func ClosedRangeF(start, end float64) RangeF {
	if start <= end {
		return RangeF{Start: start, End: math.Nextafter(end, math.Inf(1))}
	}
	return RangeF{Start: math.Nextafter(start, math.Inf(1)), End: end}
}

// IsValid mirrors RangeF::IsValid (range_f.h:42).
func (r RangeF) IsValid() bool { return r != invalidRangeF }

// IsEmpty mirrors RangeF::is_empty (range_f.h:65).
func (r RangeF) IsEmpty() bool { return r.Start == r.End }

// IsReversed mirrors RangeF::is_reversed (range_f.h:64).
func (r RangeF) IsReversed() bool { return r.Start > r.End }

// Min returns the smaller end, RangeF::GetMin (range_f.h:68).
func (r RangeF) Min() float64 { return min(r.Start, r.End) }

// Max returns the larger end, RangeF::GetMax (range_f.h:69).
func (r RangeF) Max() float64 { return max(r.Start, r.End) }

// IsBoundedBy reports whether r lies within o, an empty r at the end of o
// included. Mirrors RangeF::IsBoundedBy (range_f.h:84-87).
func (r RangeF) IsBoundedBy(o RangeF) bool {
	return r.IsValid() && o.IsValid() && r.Min() >= o.Min() && r.Max() <= o.Max()
}

// Contains reports whether o lies within r. Unlike IsBoundedBy, a non-empty
// r does not contain an empty range at its end. Mirrors RangeF::Contains
// (range_f.h:90-94).
func (r RangeF) Contains(o RangeF) bool {
	return o.IsBoundedBy(r) && (o.Max() != r.Max() || o.IsEmpty() == r.IsEmpty())
}

// Intersect returns the part r and o share, never reversed, or an invalid
// range if they share none. Mirrors RangeF::Intersect (range_f.h:99-106).
func (r RangeF) Intersect(o RangeF) RangeF {
	lo, hi := max(r.Min(), o.Min()), min(r.Max(), o.Max())
	if lo < hi || r.Contains(o) || o.Contains(r) {
		return RangeF{Start: lo, End: hi}
	}
	return invalidRangeF
}

// Intersects reports whether r and o share a part. Mirrors
// RangeF::Intersects (range_f.h:78-80).
func (r RangeF) Intersects(o RangeF) bool { return r.Intersect(o).IsValid() }

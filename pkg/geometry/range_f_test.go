package geometry

import "testing"

// The larger end of a range is excluded, but an empty range at the end of
// another one is bounded by it (ui/gfx/range/range_f.h:78-106 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestRangeF(t *testing.T) {
	r := RangeF{Start: 10, End: 20}
	for _, tc := range []struct {
		name                              string
		o                                 RangeF
		contains, isBoundedBy, intersects bool
	}{
		{"itself", r, true, true, true},
		{"inside", RangeF{Start: 12, End: 18}, true, true, true},
		{"reversed inside", RangeF{Start: 18, End: 12}, true, true, true},
		{"across the start", RangeF{Start: 5, End: 15}, false, false, true},
		{"touching the end", RangeF{Start: 20, End: 30}, false, false, false},
		{"empty at the start", RangeF{Start: 10, End: 10}, true, true, true},
		{"empty at the end", RangeF{Start: 20, End: 20}, false, true, false},
		{"invalid", invalidRangeF, false, false, false},
	} {
		if got := r.Contains(tc.o); got != tc.contains {
			t.Errorf("%s: Contains = %v", tc.name, got)
		}
		if got := tc.o.IsBoundedBy(r); got != tc.isBoundedBy {
			t.Errorf("%s: IsBoundedBy = %v", tc.name, got)
		}
		if got := r.Intersects(tc.o); got != tc.intersects {
			t.Errorf("%s: Intersects = %v", tc.name, got)
		}
	}
	if got := r.Intersect(RangeF{Start: 30, End: 15}); got != (RangeF{Start: 15, End: 20}) {
		t.Errorf("Intersect with a reversed range = %v", got)
	}
	if !ClosedRangeF(10, 20).Contains(RangeF{Start: 20, End: 20}) {
		t.Error("a closed range does not contain its end")
	}
}

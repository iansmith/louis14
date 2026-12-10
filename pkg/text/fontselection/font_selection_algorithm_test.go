package fontselection

import "testing"

func value(x float64) FontSelectionValue { return NewFontSelectionValue(x) }

func capabilities(width, slope, weight FontSelectionRange) FontSelectionCapabilities {
	return FontSelectionCapabilities{Width: width, Slope: slope, Weight: weight}
}

func single(x float64) FontSelectionRange { return SingleValueRange(value(x)) }

func rangeOf(from, to float64) FontSelectionRange {
	return FontSelectionRange{Minimum: value(from), Maximum: value(to)}
}

// FontSelectionTypesTest.ValueToString
// (platform/fonts/font_selection_types_test.cc:32-45 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): two fractional bits.
func TestFontSelectionValue(t *testing.T) {
	for _, c := range []struct{ in, want float64 }{
		{42, 42}, {42.81, 42.75}, {42.923456789123456789, 42.75},
		{62.5, 62.5}, {-90, -90}, {1e9, 8191.75}, {-1e9, -8192},
	} {
		if got := value(c.in).Float64(); got != c.want {
			t.Errorf("NewFontSelectionValue(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	if ExtraCondensedWidthValue != value(62.5) || SemiExpandedWidthValue != value(112.5) || BoldThreshold != value(600) {
		t.Errorf("named values do not match their numbers")
	}
}

// The cases of Blink's FontFaceCacheTest (core/css/font_face_cache_test.cc
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which exercise
// FontFaceCache::Get — here BestMatch over the same faces.
func TestBestMatch_FontFaceCacheTest(t *testing.T) {
	normalRange := single(100)
	upright := single(0)
	for _, c := range []struct {
		name    string
		faces   []FontSelectionCapabilities
		request FontSelectionRequest
		want    int
	}{
		// SimpleWidthMatch (:131).
		{"SimpleWidthMatch",
			[]FontSelectionCapabilities{
				capabilities(single(200), upright, single(400)),
				capabilities(single(75), upright, single(400)),
			},
			FontSelectionRequest{Weight: NormalWeightValue, Width: CondensedWidthValue, Slope: NormalSlopeValue}, 1},
		// SimpleWeightMatch (:162): bold takes 900 over 100.
		{"SimpleWeightMatch",
			[]FontSelectionCapabilities{
				capabilities(normalRange, upright, single(900)),
				capabilities(normalRange, upright, single(100)),
			},
			FontSelectionRequest{Weight: BoldWeightValue, Width: NormalWidthValue, Slope: NormalSlopeValue}, 0},
		// WidthRangeMatching (:294): bold is inside 700..800.
		{"WidthRangeMatching",
			[]FontSelectionCapabilities{
				capabilities(normalRange, upright, rangeOf(700, 800)),
				capabilities(normalRange, upright, rangeOf(100, 200)),
			},
			FontSelectionRequest{Weight: BoldWeightValue, Width: NormalWidthValue, Slope: NormalSlopeValue}, 0},
		// WidthRangeMatchingBetween400500 (:336), in its three stages:
		// for 450 the heavy face is matched last, after the lighter one,
		// and after the one slightly bolder than 450.
		{"Between400500, only 600..610",
			[]FontSelectionCapabilities{capabilities(normalRange, upright, rangeOf(600, 610))},
			FontSelectionRequest{Weight: value(450), Width: NormalWidthValue, Slope: NormalSlopeValue}, 0},
		{"Between400500, 415..425 added",
			[]FontSelectionCapabilities{
				capabilities(normalRange, upright, rangeOf(600, 610)),
				capabilities(normalRange, upright, rangeOf(415, 425)),
			},
			FontSelectionRequest{Weight: value(450), Width: NormalWidthValue, Slope: NormalSlopeValue}, 1},
		{"Between400500, 475..485 added",
			[]FontSelectionCapabilities{
				capabilities(normalRange, upright, rangeOf(600, 610)),
				capabilities(normalRange, upright, rangeOf(415, 425)),
				capabilities(normalRange, upright, rangeOf(475, 485)),
			},
			FontSelectionRequest{Weight: value(450), Width: NormalWidthValue, Slope: NormalSlopeValue}, 2},
		// StretchRangeMatching (:401): 105% takes 110%..120% over
		// 65%..70%.
		{"StretchRangeMatching",
			[]FontSelectionCapabilities{
				capabilities(rangeOf(65, 70), upright, single(400)),
				capabilities(rangeOf(110, 120), upright, single(400)),
			},
			FontSelectionRequest{Weight: NormalWeightValue, Width: value(105), Slope: NormalSlopeValue}, 1},
		// ObliqueRangeMatching (:445): italic takes oblique 30..35 over
		// oblique 5..10.
		{"ObliqueRangeMatching",
			[]FontSelectionCapabilities{
				capabilities(normalRange, rangeOf(30, 35), single(400)),
				capabilities(normalRange, rangeOf(5, 10), single(400)),
			},
			FontSelectionRequest{Weight: NormalWeightValue, Width: NormalWidthValue, Slope: ItalicSlopeValue}, 0},
	} {
		if got := BestMatch(c.request, c.faces); got != c.want {
			t.Errorf("%s: BestMatch = %d, want %d", c.name, got, c.want)
		}
	}
}

// The width matching of css-fonts/font-stretch-01 … -18: for each test, the
// two faces' font-stretch (the one that must be chosen first) and the
// element's.
func TestBestMatch_FontStretchWPT(t *testing.T) {
	const (
		ultraCondensed, extraCondensed, condensed, semiCondensed = 50, 62.5, 75, 87.5
		normal                                                   = 100
		semiExpanded, expanded, extraExpanded, ultraExpanded     = 112.5, 125, 150, 200
	)
	for _, c := range []struct {
		name                 string
		want, other, request float64
	}{
		{"font-stretch-01", normal, ultraExpanded, normal},
		{"font-stretch-12", condensed, normal, semiCondensed},
		{"font-stretch-13", normal, condensed, expanded},
		{"font-stretch-14", expanded, normal, semiExpanded},
		{"font-stretch-15", expanded, condensed, semiExpanded},
		{"font-stretch-16", condensed, expanded, normal},
		{"font-stretch-17", condensed, expanded, semiCondensed},
		{"font-stretch-18", extraCondensed, expanded, condensed},
	} {
		request := FontSelectionRequest{Weight: NormalWeightValue, Width: value(c.request), Slope: NormalSlopeValue}
		want := capabilities(single(c.want), single(0), single(400))
		other := capabilities(single(c.other), single(0), single(400))
		for _, order := range [][]FontSelectionCapabilities{{want, other}, {other, want}} {
			if got := order[BestMatch(request, order)]; got != want {
				t.Errorf("%s: width %v chosen, want %v", c.name, got.Width.Minimum.Float64(), c.want)
			}
		}
	}
}

// Width decides before slope, slope before weight
// (FontSelectionAlgorithm::IsBetterMatchForRequest).
func TestBestMatch_AxisOrder(t *testing.T) {
	request := FontSelectionRequest{Weight: BoldWeightValue, Width: CondensedWidthValue, Slope: ItalicSlopeValue}
	faces := []FontSelectionCapabilities{
		capabilities(single(100), single(14), single(700)), // slope and weight match
		capabilities(single(75), single(0), single(400)),   // only width matches
		capabilities(single(75), single(14), single(400)),  // width and slope match
	}
	if got := BestMatch(request, faces[:2]); got != 1 {
		t.Errorf("width over slope and weight: BestMatch = %d, want 1", got)
	}
	if got := BestMatch(request, faces); got != 2 {
		t.Errorf("slope over weight: BestMatch = %d, want 2", got)
	}
	if got := BestMatch(request, nil); got != -1 {
		t.Errorf("no candidates: BestMatch = %d, want -1", got)
	}
	// Equally good candidates: the first is kept.
	if got := BestMatch(NormalRequest, []FontSelectionCapabilities{NormalCapabilities, NormalCapabilities}); got != 0 {
		t.Errorf("equal candidates: BestMatch = %d, want 0", got)
	}
}

// CSS Fonts 4 §5.2 font-weight matching, through WeightDistance: 400 tries
// 500 before lighter weights, 500 tries 400 before heavier ones, a weight
// above 500 goes heavier first and one below 400 lighter first.
func TestBestMatch_Weight(t *testing.T) {
	face := func(weight float64) FontSelectionCapabilities {
		return capabilities(single(100), single(0), single(weight))
	}
	for _, c := range []struct {
		request float64
		faces   []float64
		want    float64
	}{
		{400, []float64{300, 500}, 500},
		{400, []float64{300, 600}, 300},
		{500, []float64{400, 600}, 400},
		{500, []float64{300, 600}, 300},
		{600, []float64{400, 700}, 700},
		{600, []float64{400, 500}, 500},
		{300, []float64{200, 400}, 200},
		{300, []float64{400, 700}, 400},
		{900, []float64{400, 700}, 700},
	} {
		var faces []FontSelectionCapabilities
		for _, w := range c.faces {
			faces = append(faces, face(w))
		}
		request := FontSelectionRequest{Weight: value(c.request), Width: NormalWidthValue, Slope: NormalSlopeValue}
		if got := faces[BestMatch(request, faces)].Weight.Minimum.Float64(); got != c.want {
			t.Errorf("weight %v among %v: %v, want %v", c.request, c.faces, got, c.want)
		}
	}
}

func TestFontSelectionRange(t *testing.T) {
	r := rangeOf(50, 90)
	if !r.IsValid() || !r.IsRange() || !r.Includes(value(50)) || !r.Includes(value(90)) || r.Includes(value(90.25)) {
		t.Errorf("range 50..90: IsValid/IsRange/Includes wrong")
	}
	if single(100).IsRange() {
		t.Errorf("a single value is not a range")
	}
	// A default-constructed FontSelectionCapabilities is {0, 0} on every
	// axis, and Expand grows from there (FontFaceCache's
	// all_faces_boundaries).
	var bounds FontSelectionCapabilities
	bounds.Expand(capabilities(rangeOf(75, 125), rangeOf(-10, 14), single(700)))
	want := capabilities(rangeOf(0, 125), rangeOf(-10, 14), rangeOf(0, 700))
	if bounds != want {
		t.Errorf("Expand from the default: %+v, want %+v", bounds, want)
	}
}

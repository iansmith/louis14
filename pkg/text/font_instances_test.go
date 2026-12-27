package text

import (
	"testing"

	"louis14/pkg/css"

	"mazarin/textshape"
)

// The instances of a variable font take no more than maxOpenFontInstances
// slots of the provider, and one that was closed for another is opened again
// when it is asked for.
func TestFontInstancesOpen(t *testing.T) {
	fr := NewFontRegistry()
	path := registerTestFace(t, fr, "LOU1024-Instances", "NotoSerif-VariableFont_wdth,wght.ttf", fetchTestFont)
	axes := typefaceForPath(path).axes
	varied := func(wght int) string {
		return variedFontPath(path, axes, []css.FontVariationAxis{{Tag: "wght", Value: float64(wght)}})
	}
	tl := textshape.NewTextLayoutWithProvider(CurrentProvider())
	advance := func(id int32) int32 {
		width, err := tl.MeasureText(textshape.ShapingParams{Text: "00", FontID: id, ItemLength: 2})
		if err != nil {
			t.Fatal(err)
		}
		return int32(width)
	}
	var instances FontInstances
	open := func(wght int) int32 {
		metrics, ok := instances.Open(tl, varied(wght), 100)
		if !ok {
			t.Fatalf("wght %d did not open", wght)
		}
		return metrics.FontID
	}
	if _, ok := instances.Open(tl, path, 100); ok {
		t.Error("the path of a font at no position is opened as an instance")
	}

	light, bold := advance(open(100)), advance(open(900))
	if light == bold {
		t.Fatalf("wght 100 and 900 have one advance, %d", light)
	}
	if first, second := open(100), open(100); first != second {
		t.Errorf("an open instance has font IDs %d and %d", first, second)
	}
	ids := map[int32]bool{}
	for i := range 2 * maxOpenFontInstances {
		ids[open(101+i)] = true
		if n := openFontInstances.Len(); n > maxOpenFontInstances {
			t.Fatalf("%d instances are open, more than %d", n, maxOpenFontInstances)
		}
	}
	if len(ids) > maxOpenFontInstances+1 {
		t.Errorf("%d slots were taken, want at most %d", len(ids), maxOpenFontInstances+1)
	}
	if n := len(instances.opened); n > 2*maxOpenFontInstances {
		t.Errorf("%d handles are kept, want at most %d", n, 2*maxOpenFontInstances)
	}
	if got := advance(open(100)); got != light {
		t.Errorf("wght 100 opened again: advance %d, want %d", got, light)
	}
	if got := advance(open(900)); got != bold {
		t.Errorf("wght 900 opened again: advance %d, want %d", got, bold)
	}

	// Another user of the provider with a layout of its own.
	tl = textshape.NewTextLayoutWithProvider(CurrentProvider())
	if got := advance(open(100)); got != light {
		t.Errorf("wght 100 in another layout: advance %d, want %d", got, light)
	}
}

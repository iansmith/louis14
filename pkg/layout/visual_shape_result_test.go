package layout

import (
	"reflect"
	"testing"

	"louis14/pkg/text"
)

// The runs of a right-to-left fragment's shape result move to the offsets
// of the box's reversed text: the last logical run is the first, and a
// run keeps its length in bytes whatever its characters' sizes.
func TestVisualShapeResult(t *testing.T) {
	const logical = "\u05D0\u05D1 1(" // alef bet, space, 1, (
	visual := ReverseAndMirrorRunes(logical)
	if visual != ")1 \u05D1\u05D0" {
		t.Fatalf("test premise: visual text = %q", visual)
	}
	result := &text.ShapeResult{Width: 50, Runs: []text.ShapeResultRun{
		{FontPath: "hebrew", StartIndex: 0, NumCharacters: 4, RTL: true, Width: 20},
		{FontPath: "latin", StartIndex: 4, NumCharacters: 3, RTL: true, Width: 30},
	}}
	got := visualShapeResult(result, logical, visual)
	want := &text.ShapeResult{Width: 50, Runs: []text.ShapeResultRun{
		{FontPath: "latin", StartIndex: 0, NumCharacters: 3, RTL: true, Width: 30},
		{FontPath: "hebrew", StartIndex: 3, NumCharacters: 4, RTL: true, Width: 20},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("visual runs = %+v, want %+v", got.Runs, want.Runs)
	}
}

package text

import (
	"reflect"
	"testing"
)

// OrientationIterator cuts text where the orientation of its characters
// under text-orientation: mixed changes, never before a grapheme extender
// (platform/fonts/orientation_iterator.cc:19-48 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestOrientationIterator(t *testing.T) {
	type run struct {
		text   string
		orient RenderOrientation
	}
	const keep, rotate = OrientationKeep, OrientationRotateSideways
	for _, tc := range []struct {
		text string
		want []run
	}{
		{"", nil},
		{"ab c", []run{{"ab c", rotate}}},
		{"aあb", []run{{"a", rotate}, {"あ", keep}, {"b", rotate}}},
		{"あ\u3099い", []run{{"あ\u3099い", keep}}},
		{"A\u0301", []run{{"A\u0301", rotate}}},
		{"A\u20DD", []run{{"A\u20DD", rotate}}}, // an extender that is upright itself
		{"「漢」、。", []run{{"「漢」、。", keep}}},       // Tr, U, Tr, Tu, Tu
		{"Ａ１©x", []run{{"Ａ１©", keep}, {"x", rotate}}},
		{"ｱｲ", []run{{"ｱｲ", rotate}}}, // halfwidth Katakana
		{"\u1820𠀀", []run{{"\u1820", rotate}, {"𠀀", keep}}},
	} {
		var got []run
		it := NewOrientationIterator(tc.text)
		start := 0
		for {
			limit, orientation, ok := it.Consume()
			if !ok {
				break
			}
			got = append(got, run{tc.text[start:limit], orientation})
			start = limit
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: got %v, want %v", tc.text, got, tc.want)
		}
	}
}

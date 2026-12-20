package css

import "testing"

// contain-intrinsic-size and its longhands take [auto]? [none |
// <length [0,∞]>] per axis; an invalid declaration is dropped whole, so an
// earlier valid one stands (ContainIntrinsicSize::ParseShorthand /
// ConsumeIntrinsicSizeLonghand @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// (#359 review).
func TestContainIntrinsicSizeInvalidDropped(t *testing.T) {
	for _, tc := range []struct {
		prop, value string
	}{
		{"contain-intrinsic-size", "auto"},
		{"contain-intrinsic-size", "10px foo"},
		{"contain-intrinsic-size", "10%"},
		{"contain-intrinsic-size", "-5px"},
		{"contain-intrinsic-size", "10px -5px"},
		{"contain-intrinsic-size", "1px 2px 3px"},
		{"contain-intrinsic-size", "auto auto"},
		{"contain-intrinsic-size", "10"},
		{"contain-intrinsic-width", "-5px"},
		{"contain-intrinsic-width", "30%"},
		{"contain-intrinsic-width", "auto"},
		{"contain-intrinsic-height", "foo"},
	} {
		s := NewStyle()
		expandShorthand(s, "contain-intrinsic-size", "50px 100px")
		expandShorthand(s, tc.prop, tc.value)
		w, wok := s.ContainIntrinsicWidth()
		h, hok := s.ContainIntrinsicHeight()
		if !wok || !hok || w != 50 || h != 100 {
			t.Errorf("%s: %s: got %v,%v (%v,%v), want the earlier 50px 100px to stand", tc.prop, tc.value, w, h, wok, hok)
		}
	}
}

func TestContainIntrinsicSizeValid(t *testing.T) {
	s := NewStyle()
	expandShorthand(s, "contain-intrinsic-size", "auto 10px none")
	if w, ok := s.ContainIntrinsicWidth(); !ok || w != 10 {
		t.Errorf("width = %v,%v, want 10", w, ok)
	}
	if _, ok := s.ContainIntrinsicHeight(); ok {
		t.Errorf("height should be none")
	}
	expandShorthand(s, "contain-intrinsic-width", "inherit")
	if v, _ := s.Get("contain-intrinsic-width"); v != "inherit" {
		t.Errorf("CSS-wide keyword on a longhand = %q, want it kept", v)
	}
	expandShorthand(s, "contain-intrinsic-height", "0")
	if h, ok := s.ContainIntrinsicHeight(); !ok || h != 0 {
		t.Errorf("height = %v,%v, want 0", h, ok)
	}
}

// contain-intrinsic-inline-size and -block-size are the logical longhands
// of contain-intrinsic-width / -height: they map onto the physical one for
// the element's writing-mode, and take the same one-axis grammar
// (css_properties.json5 `contain-intrinsic-inline-size`, `-block-size`:
// direction-aware, resolver "inline" / "block" of the
// contain-intrinsic-size group @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestContainIntrinsicLogicalLonghands(t *testing.T) {
	for _, tc := range []struct {
		name, writingMode string
		width, height     float64
	}{
		{"horizontal", "horizontal-tb", 30, 70},
		{"vertical", "vertical-rl", 70, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewStyle()
			s.Set("writing-mode", tc.writingMode)
			expandShorthand(s, "contain-intrinsic-inline-size", "30px")
			expandShorthand(s, "contain-intrinsic-block-size", "auto 70px")
			resolveDirectionAwareProperties(s)
			w, wok := s.ContainIntrinsicWidth()
			h, hok := s.ContainIntrinsicHeight()
			if !wok || !hok || w != tc.width || h != tc.height {
				t.Errorf("got %v,%v (%v,%v), want %v,%v", w, h, wok, hok, tc.width, tc.height)
			}
		})
	}

	// An invalid value drops the declaration: the earlier one stands.
	for _, value := range []string{"-5px", "30%", "auto", "10px 20px", "foo"} {
		s := NewStyle()
		expandShorthand(s, "contain-intrinsic-inline-size", "30px")
		expandShorthand(s, "contain-intrinsic-inline-size", value)
		resolveDirectionAwareProperties(s)
		if w, ok := s.ContainIntrinsicWidth(); !ok || w != 30 {
			t.Errorf("%q: width = %v,%v, want the earlier 30px to stand", value, w, ok)
		}
	}
}

package css

import "testing"

// The cases are Blink's (core/css/parser/sizes_attribute_parser_test.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); those of sizes=auto on a lazy
// <img>, which needs the image's layout box, are left out.

func sizesTestMediaValues(viewportWidth float64) *MediaValues {
	values := NewMediaValues(viewportWidth, 600)
	values.DeviceWidth, values.DeviceHeight = 500, 500
	values.DevicePixelRatio = 2
	return values
}

func TestSizesAttributeParser(t *testing.T) {
	// want is the effective size for a 500px wide viewport, wide for a
	// 500.5px one (Blink's Basic and FloatViewportWidth).
	for _, tc := range []struct {
		input      string
		want, wide float32
	}{
		{"screen", 500, 500.5},
		{"(min-width:500px)", 500, 500.5},
		{"(min-width:500px) 200px", 200, 200},
		{"(min-width:500px) 50vw", 250, 250.25},
		{"(min-width:500px) 200px, 400px", 200, 200},
		{"400px, (min-width:500px) 200px", 400, 400},
		{"40vw, (min-width:500px) 201px", 200, 200.2},
		{"(min-width:500px) 201px, 40vw", 201, 201},
		{"(min-width:5000px) 40vw, 201px", 201, 201},
		{"(min-width:500px) calc(201px), calc(40vw)", 201, 201},
		{"(min-width:5000px) calc(40vw), calc(201px)", 201, 201},
		{"(min-width:5000px) 200px, 400px", 400, 400},
		{"(blalbadfsdf) 200px, 400px", 400, 400},
		{"0", 0, 0},
		{"-0", 0, 0},
		{"1", 500, 500.5},
		{"300px, 400px", 300, 300},
		{"(min-width:5000px) 200px, (min-width:500px) 400px", 400, 400},
		{"", 500, 500.5},
		{"  ", 500, 500.5},
		{" /**/ ", 500, 500.5},
		{" /**/ 300px", 300, 300},
		{"300px /**/ ", 300, 300},
		{" /**/ (min-width:500px) /**/ 300px", 300, 300},
		{"-100px, 200px", 200, 200},
		{"-50vw, 20vw", 100, 100.1},
		{"50asdf, 200px", 200, 200},
		{"asdf, 200px", 200, 200},
		{"(max-width: 3000px) 200w, 400w", 500, 500.5},
		{",, , /**/ ,200px", 200, 200},
		{"50vw", 250, 250.25},
		{"50vh", 300, 300},
		{"50vmin", 250, 250.25},
		{"50vmax", 300, 300},
		{"5em", 80, 80},
		{"5rem", 80, 80},
		{"calc(40vw*2)", 400, 400.4},
		{"(min-width:5000px) calc(5000px/10), (min-width:500px) calc(1200px/3)", 400, 400},
		{"(min-width:500px) calc(1200/3)", 500, 500.5},
		{"(min-width:500px) calc(1200px/(0px*14))", 500, 500.5},
		{"(max-width: 3000px) 200px, 400px", 200, 200},
		{"(max-width: 3000px) 20em, 40em", 320, 320},
		{"(max-width: 3000px) 0, 40em", 0, 0},
		{"(max-width: 3000px) 0px, 40em", 0, 0},
		{"(max-width: 3000px) 50vw, 40em", 250, 250.25},
		{"(max-width: 3000px) 50px, 40vw", 50, 50},
		{"((),1px", 500, 500.5},
		{"{{},1px", 500, 500.5},
		{"[[],1px", 500, 500.5},
		{"x(x(),1px", 500, 500.5},
		{"(max-width: 3000px) 50.5px, 40vw", 50.5, 50.5},
		{"not (blabla) 50px, 40vw", 200, 200.2},
		{"not (max-width: 100px) 50px, 40vw", 50, 50},
		// Blink's math functions (SizesMathFunctionParser).
		{"min(100vw, 300px)", 300, 300},
		{"max(10px, 2em, 30px)", 32, 32},
		{"clamp(100px, 50vw, 200px)", 200, 200},
		{"calc((100px + 20px) * 2 - 40px / 4)", 230, 230},
		// A negative result clamps to 0 (SizesMathFunctionParser::Calculate).
		{"calc(10px - 20px), 7px", 0, 0},
		{"var(--a), 7px", 7, 7},
		// sizes=auto on no lazy image is the explicit fallback, else 100vw.
		{"auto", 500, 500.5},
		{"auto, 27px", 27, 27},
		{"auto 27px", 500, 500.5},
	} {
		for _, viewport := range []struct {
			width float64
			want  float32
		}{{500, tc.want}, {500.5, tc.wide}} {
			got := newSizesAttributeParser(sizesTestMediaValues(viewport.width), tc.input).Size()
			if got != viewport.want {
				t.Errorf("sizes %q in a %vpx viewport = %v, want %v", tc.input, viewport.width, got, viewport.want)
			}
		}
	}
}

func TestSizesAttributeParserIsAuto(t *testing.T) {
	for input, want := range map[string]bool{"auto": true, "AUTO, 27px": true, "27px": false, "-10px": false, "": false} {
		if got := newSizesAttributeParser(sizesTestMediaValues(500), input).IsAuto(); got != want {
			t.Errorf("sizes %q IsAuto = %v, want %v", input, got, want)
		}
	}
}

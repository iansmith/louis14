package css

import "testing"

// The HTML UA stylesheet gives the headings their font-size and a bold
// weight, and their em margins compute against that size (html.css:187-243 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUserAgentHeadingFont(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html><body>
		<h1 id="h1">a</h1><h2 id="h2">a</h2><h3 id="h3">a</h3>
		<h4 id="h4">a</h4><h5 id="h5">a</h5><h6 id="h6">a</h6>
		<div style="font-size: 20px"><h1 id="h1-in-20">a</h1><h4 id="h4-in-20">a</h4></div>
		</body>`, nil)
	for _, tc := range []struct {
		id           string
		size, margin float64
	}{
		{"h1", 32, 21.44},
		{"h2", 24, 19.92},
		{"h3", 18.72, 18.72},
		{"h4", 16, 21.28},
		{"h5", 13.28, 22.1776},
		{"h6", 10.72, 24.9776},
		{"h1-in-20", 40, 26.8},
		{"h4-in-20", 20, 26.6},
	} {
		style := styleByID(t, styles, tc.id)
		wantFontSize(t, "#"+tc.id, style, tc.size)
		if got := style.GetFontWeight(); got != FontWeightBold {
			t.Errorf("#%s: font-weight = %q, want bold", tc.id, got)
		}
		for _, side := range []string{"margin-top", "margin-bottom"} {
			wantLength(t, "#"+tc.id, style, side, tc.margin)
		}
	}
}

// The heading values are the UA origin's: an author declaration wins,
// `revert` comes back to them, `unset` and `inherit` take the parent's, and
// the font shorthand resets the weight and style it does not set (ConsumeFont,
// core/css/properties/shorthands/shorthands_custom.cc:3277-3355 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :3157-3235 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The sizes, weights and styles
// are Chrome 159's.
func TestAuthorStylesOverUserAgentHeadingFont(t *testing.T) {
	for _, tc := range []struct {
		declarations string
		size         float64
		weight       FontWeight
		style        FontStyle
	}{
		{"font-size: 20px", 20, FontWeightBold, FontStyleNormal},
		{"font-weight: normal", 32, FontWeightNormal, FontStyleNormal},
		{"font-size: inherit", 16, FontWeightBold, FontStyleNormal},
		{"font-size: unset", 16, FontWeightBold, FontStyleNormal},
		{"font-size: initial", 16, FontWeightBold, FontStyleNormal},
		{"font-size: 3em", 48, FontWeightBold, FontStyleNormal},
		{"font-size: 20px; font-size: revert; font-weight: normal; font-weight: revert", 32, FontWeightBold, FontStyleNormal},
		{"font: 20px serif", 20, FontWeightNormal, FontStyleNormal},
		{"font: italic 20px serif", 20, FontWeightNormal, FontStyleItalic},
		{"font: bold 20px serif", 20, FontWeightBold, FontStyleNormal},
		{"--f: 20px serif; font: var(--f)", 20, FontWeightNormal, FontStyleNormal},
		{"font: inherit", 16, FontWeightNormal, FontStyleNormal},
		{"font: unset", 16, FontWeightNormal, FontStyleNormal},
		{"font: initial", 16, FontWeightNormal, FontStyleNormal},
		{"font: caption", 16, FontWeightNormal, FontStyleNormal},
		{"font: revert", 32, FontWeightBold, FontStyleNormal},
		{"all: revert", 32, FontWeightBold, FontStyleNormal},
		{"all: unset", 16, FontWeightNormal, FontStyleNormal},
	} {
		styles := cascadeHTML(t, `<!DOCTYPE html><body>
			<h1 id="attr" style="`+tc.declarations+`">a</h1>
			<style>#sheet { `+tc.declarations+` }</style><h1 id="sheet">a</h1></body>`, nil)
		for _, id := range []string{"attr", "sheet"} {
			style := styleByID(t, styles, id)
			wantFontSize(t, tc.declarations+" #"+id, style, tc.size)
			if got := style.GetFontWeight(); got != tc.weight {
				t.Errorf("%s #%s: font-weight = %q, want %q", tc.declarations, id, got, tc.weight)
			}
			if got := style.GetFontStyle(); got != tc.style {
				t.Errorf("%s #%s: font-style = %q, want %q", tc.declarations, id, got, tc.style)
			}
		}
	}
}

// big, small, sub and sup scale the parent's size, and sub and sup shift the
// baseline (html.css:1691-1712 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :1556-1576 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUserAgentBigSmallSubSup(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html><body>
		<p><big id="big">a</big><small id="small">a</small><sub id="sub">a</sub><sup id="sup">a</sup>
		<small><small id="small-small">a</small></small>
		<sup id="sup-author" style="font-size: 20px; vertical-align: baseline">a</sup></p>
		<h1>a<sup id="sup-in-h1">b</sup></h1>
		<div style="font-size: 20px"><big id="big-in-20">a</big></div>
		</body>`, nil)
	for _, tc := range []struct {
		id    string
		size  float64
		align VerticalAlign
	}{
		{"big", 16 * 1.2, VerticalAlignBaseline},
		{"small", 16 / 1.2, VerticalAlignBaseline},
		{"sub", 16 / 1.2, VerticalAlignSub},
		{"sup", 16 / 1.2, VerticalAlignSuper},
		{"small-small", 16 / 1.2 / 1.2, VerticalAlignBaseline},
		{"sup-author", 20, VerticalAlignBaseline},
		{"sup-in-h1", 32 / 1.2, VerticalAlignSuper},
		{"big-in-20", 24, VerticalAlignBaseline},
	} {
		style := styleByID(t, styles, tc.id)
		wantFontSize(t, "#"+tc.id, style, tc.size)
		if got := style.GetVerticalAlign(); got != tc.align {
			t.Errorf("#%s: vertical-align = %q, want %q", tc.id, got, tc.align)
		}
	}
}

// The generic monospace family's 13/16 applies to the sizes the UA sheet
// gives, as it does to any size that is not absolute
// (FontBuilder::CheckForGenericFamilyChange,
// core/css/resolver/font_builder.cc:329-363 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :328-362 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUserAgentFontSizesInMonospace(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><body>
		<small><code id="code-in-small">a</code></small>
		<h1><code id="code-in-h1">a</code></h1>
		<h1 id="mono-h1" style="font-family: monospace">a</h1>
		</body>`,
		map[string]float64{
			"code-in-small": 16 / 1.2 * 13 / 16,
			"code-in-h1":    26,
			"mono-h1":       26,
		})
}

// Form controls take no weight or style from their parent: html.css gives
// them `font: -webkit-small-control` (:424-437 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :427-440 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a control in a heading is not
// bold, and every control type has that font's size, 13.3333px. An author
// declaration still wins.
func TestUserAgentFormControlFont(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html><body>
		<h1><i><input id="text"><input id="submit" type="submit"><input id="checkbox" type="checkbox"><input id="radio" type="radio">
		<textarea id="textarea"></textarea><select id="select"></select><button id="button">a</button>
		<button id="author" style="font: inherit">a</button></i></h1></body>`, nil)
	for _, tc := range []struct {
		id     string
		weight FontWeight
		style  FontStyle
		size   float64
	}{
		{"text", FontWeightNormal, FontStyleNormal, 13.3333},
		{"submit", FontWeightNormal, FontStyleNormal, 13.3333},
		{"checkbox", FontWeightNormal, FontStyleNormal, 13.3333},
		{"radio", FontWeightNormal, FontStyleNormal, 13.3333},
		{"textarea", FontWeightNormal, FontStyleNormal, 13.3333},
		{"select", FontWeightNormal, FontStyleNormal, 13.3333},
		{"button", FontWeightNormal, FontStyleNormal, 13.3333},
		{"author", FontWeightBold, FontStyleItalic, 32},
	} {
		style := styleByID(t, styles, tc.id)
		if got := style.GetFontWeight(); got != tc.weight {
			t.Errorf("#%s: font-weight = %q, want %q", tc.id, got, tc.weight)
		}
		if got := style.GetFontStyle(); got != tc.style {
			t.Errorf("#%s: font-style = %q, want %q", tc.id, got, tc.style)
		}
		wantFontSize(t, "#"+tc.id, style, tc.size)
	}
}

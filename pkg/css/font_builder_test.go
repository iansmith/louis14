package css

import (
	"math"
	"testing"

	"louis14/pkg/html"
)

// wantFontSizes cascades src and compares the computed font-size of each
// element named in want, by id.
func wantFontSizes(t *testing.T, src string, want map[string]float64) {
	t.Helper()
	styles := cascadeHTML(t, src, nil)
	for id, px := range want {
		if got := styleByID(t, styles, id).GetFontSize(); math.Abs(got-px) > 1e-4 {
			t.Errorf("#%s: font-size = %gpx, want %gpx", id, got, px)
		}
	}
}

// A font-size keyword is a row of Blink's strict table, picked by the default
// size of the family's kind: 16px, or the fixed default 13px when the family
// is the generic monospace. FontSizeFunctions::FontSizeForKeyword
// (core/css/font_size_functions.cc:221-243, kStrictFontSizeTable :71-80, the
// same lines @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 tracks no quirks mode,
// so kQuirksFontSizeTable has no caller (LOU-1176).
func TestFontSizeForKeyword(t *testing.T) {
	for _, tc := range []struct {
		keyword              string
		standard, monospaced float64
	}{
		{"xx-small", 9, 9},
		{"x-small", 10, 10},
		{"small", 13, 12},
		{"medium", 16, 13},
		{"large", 18, 16},
		{"x-large", 24, 20},
		{"xx-large", 32, 26},
		{"xxx-large", 48, 39},
		{"-webkit-xxx-large", 48, 39},
		{"X-Large", 24, 20},
	} {
		wantFontSizes(t, `<!DOCTYPE html><div style="font-size: 40px">
			<div id="standard" style="font-size: `+tc.keyword+`">a</div>
			<div id="monospace" style="font-family: monospace; font-size: `+tc.keyword+`">a</div>
			<pre id="pre" style="font-size: `+tc.keyword+`">a</pre></div>`,
			map[string]float64{"standard": tc.standard, "monospace": tc.monospaced, "pre": tc.monospaced})
	}
}

// With no font-size of their own, the elements the user agent sheet gives
// the monospace family are 13px, and so is what they hold: the keyword
// medium is inherited, and FontBuilder::CheckForGenericFamilyChange
// (core/css/resolver/font_builder.cc:329-363 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :328-362 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) fetches it again for the new
// kind of family.
func TestFontSizeOfUserAgentMonospaceElements(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><body id="body">
		<pre id="pre">a<b id="in-pre">b</b></pre>
		<p id="p"><code id="code">a</code><kbd id="kbd">a</kbd><tt id="tt">a</tt><samp id="samp">a</samp></p>
		<pre><code id="code-in-pre">a</code><span id="serif-in-pre" style="font-family: serif">b</span></pre>
		</body>`,
		map[string]float64{
			"body": 16, "p": 16, "pre": 13, "in-pre": 13, "code": 13, "kbd": 13, "tt": 13, "samp": 13,
			"code-in-pre": 13, "serif-in-pre": 16,
		})
}

// The em margins of a default <pre> are 13px, the case LOU-1176 names, and
// the computed font-size getComputedStyle reads is 13px.
func TestDefaultPreIs13px(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html><pre id="pre">a</pre><p id="p">b</p>`, nil)
	pre := styleByID(t, styles, "pre")
	if got, _ := pre.Get("font-size"); got != "13px" {
		t.Errorf("pre: computed font-size = %q, want %q", got, "13px")
	}
	for _, side := range []string{"margin-top", "margin-bottom"} {
		if got := lengthOf(t, pre, side); got != 13 {
			t.Errorf("pre: %s = %gpx, want 13px (1em)", side, got)
		}
	}
	if got, _ := styleByID(t, styles, "p").Get("font-size"); got != "16px" {
		t.Errorf("p: computed font-size = %q, want %q", got, "16px")
	}
}

// A size that is not absolute and has no keyword is scaled by the ratio of
// the two defaults, 13/16, when the family becomes monospace, and by its
// inverse when it stops being monospace
// (FontBuilder::CheckForGenericFamilyChange, as above). A percentage and a
// font-relative length are as absolute as the parent's size; smaller and
// larger likewise (StyleBuilderConverterBase::ConvertFontSize,
// core/css/resolver/style_builder_converter.cc:926-972 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :924-970 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; FontDescription::LargerSize and
// SmallerSize, platform/fonts/font_description.cc:185-191 @ feb46ee8,
// :193-199 @ a9f50e52).
func TestFontSizeScalesWhenTheGenericFamilyChanges(t *testing.T) {
	const mono = `font-family: monospace; `
	wantFontSizes(t, `<!DOCTYPE html><body>
		<div id="em" style="`+mono+`font-size: 1.5em">a
			<span id="em-inherits">b</span>
			<span id="em-own" style="font-size: 2em">b</span>
			<span id="em-back" style="font-family: serif">b</span>
			<span id="em-back-own" style="font-family: serif; font-size: 2em">b</span>
		</div>
		<div id="percent" style="`+mono+`font-size: 150%">a</div>
		<div id="ex" style="`+mono+`font-size: 2ex">a</div>
		<div id="larger" style="`+mono+`font-size: larger">a</div>
		<div id="smaller" style="`+mono+`font-size: smaller">a</div>
		<div id="larger-standard" style="font-size: larger">a</div>
		<div id="smaller-standard" style="font-size: smaller">a</div>
		<pre><span id="larger-in-pre" style="font-size: larger">a</span><span id="em-in-pre" style="font-size: 2em">a</span></pre>
		<div style="font-size: 2em"><code id="code-in-2em">a</code><span id="family-only" style="`+mono+`">a</span>
			<span id="inherit" style="`+mono+`font-size: inherit">a</span></div>
		<div id="inherit-keyword" style="`+mono+`font-size: inherit">a</div>
		<div id="list" style="font-family: monospace, monospace; font-size: 1.5em">a</div>
		<div id="quoted" style='font-family: "monospace"; font-size: 1.5em'>a</div>
		</body>`,
		map[string]float64{
			"em": 19.5, "em-inherits": 19.5, "em-own": 39, "em-back": 24, "em-back-own": 48,
			"percent": 19.5,
			// 2ex of the parent's font, 16px with no font loaded: 0.5em each.
			"ex":     13,
			"larger": 15.6, "smaller": 16 / 1.2 * 13 / 16,
			"larger-standard": 19.2, "smaller-standard": 16 / 1.2,
			"larger-in-pre": 15.6, "em-in-pre": 26,
			"code-in-2em": 26, "family-only": 26, "inherit": 26,
			"inherit-keyword": 13,
			"list":            24, "quoted": 24,
		})
}

// An absolute size is not scaled: a length that is not font-relative, a rem,
// a math function, and every percentage or font-relative size below one
// (StyleBuilderConverterBase::ConvertFontSize's is_absolute, as above;
// FontBuilder::CheckForGenericFamilyChange returns at IsAbsoluteSize).
func TestAbsoluteFontSizeIsNotScaled(t *testing.T) {
	const mono = `font-family: monospace; `
	wantFontSizes(t, `<!DOCTYPE html><body>
		<div id="px" style="`+mono+`font-size: 20px">a<span id="px-back" style="font-family: serif">b</span></div>
		<div id="pt" style="`+mono+`font-size: 12pt">a</div>
		<div id="rem" style="`+mono+`font-size: 2rem">a</div>
		<div id="calc" style="`+mono+`font-size: calc(1em + 4px)">a</div>
		<div id="vw" style="`+mono+`font-size: 5vw">a</div>
		<div style="font-size: 20px">
			<span id="family-only" style="`+mono+`">a</span>
			<span id="em" style="`+mono+`font-size: 1.5em">a</span>
			<span id="percent" style="`+mono+`font-size: 150%">a</span>
			<span id="larger" style="`+mono+`font-size: larger">a</span>
			<span id="keyword" style="`+mono+`font-size: medium">a</span>
			<code id="code">a</code>
			<span style="font-size: 1.5em"><code id="code-below-em">a</code></span>
		</div>
		</body>`,
		map[string]float64{
			"px": 20, "px-back": 20, "pt": 16, "rem": 32, "calc": 20, "vw": 40,
			"family-only": 20, "em": 30, "percent": 30, "larger": 24, "keyword": 13,
			"code": 20, "code-below-em": 30,
		})
}

// The root element's parent is the initial style, whose family is not
// monospace and whose size is the keyword medium
// (FontBuilder::CreateInitialFont, core/css/resolver/font_builder.cc:687-704
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :686-703 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a monospace root is 13px and
// rem follows it. `font-size: initial` is that keyword again, for the
// element's own family.
func TestFontSizeOfTheRootAndTheInitialValue(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><html id="root" style="font-family: monospace"><body id="body">
		<div id="rem" style="font-size: 2rem">a</div>
		<div id="serif" style="font-family: serif">a</div>
		<div style="font-size: 40px"><span id="initial" style="font-size: initial">a</span>
			<span id="initial-serif" style="font-family: serif; font-size: initial">a</span></div>
		</body></html>`,
		map[string]float64{"root": 13, "body": 13, "rem": 26, "serif": 16, "initial": 13, "initial-serif": 16})
	wantFontSizes(t, `<!DOCTYPE html><html id="root" style="font-family: monospace; font-size: 2em"><body id="body">a</body></html>`,
		map[string]float64{"root": 26, "body": 26})
	wantFontSizes(t, `<!DOCTYPE html><html id="root"><body id="body"><div id="initial" style="font-size: initial">a</div></body></html>`,
		map[string]float64{"root": 16, "body": 16, "initial": 16})
}

// The font shorthand sets the family and the size together; the size is
// computed for the family the same declaration gives.
func TestFontShorthandWithMonospace(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><body>
		<div id="em" style="font: 1em monospace">a</div>
		<div id="medium" style="font: medium monospace">a</div>
		<div id="large" style="font: bold large monospace">a</div>
		<div id="px" style="font: 20px monospace">a</div>
		<div id="percent" style="font: 200%/1 monospace">a</div>
		<pre id="pre" style="font: 1em serif">a</pre>
		</body>`,
		map[string]float64{"em": 13, "medium": 13, "large": 16, "px": 20, "percent": 26, "pre": 16})
}

// A pseudo-element's parent is its originating element.
func TestFontSizeOfMonospacePseudoElement(t *testing.T) {
	doc, err := html.Parse(`<!DOCTYPE html><style>
		#p::before { content: "a"; font-family: monospace }
		#q::before { content: "a"; font-family: monospace; font-size: 2em }
		#pre::before { content: "a" }
		#r::before { content: "a"; font-family: serif }
		</style><p id="p">b</p><p id="q">b</p><pre id="pre">b</pre><pre id="r">b</pre>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)
	sheets := ParseDocumentStylesheets(doc)
	for id, want := range map[string]float64{"p": 13, "q": 26, "pre": 13, "r": 16} {
		node := nodeByID(doc.Root, id)
		before := ComputePseudoElementStyle(node, "before", sheets, 800, 600, styles[node])
		if got := before.GetFontSize(); math.Abs(got-want) > 1e-4 {
			t.Errorf("#%s::before: font-size = %gpx, want %gpx", id, got, want)
		}
	}
}

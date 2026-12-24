package css

import (
	"math"
	"testing"

	"louis14/pkg/html"
)

// mono is the declaration that makes an element's family the generic
// monospace.
const mono = `font-family: monospace; `

// wantFontSize checks the computed font-size of style, which what names.
func wantFontSize(t *testing.T, what string, style *Style, px float64) {
	t.Helper()
	if got := style.GetFontSize(); math.Abs(got-px) > 1e-4 {
		t.Errorf("%s: font-size = %gpx, want %gpx", what, got, px)
	}
}

// wantFontSizes checks the computed font-size of each element of src that
// want names by id.
func wantFontSizes(t *testing.T, src string, want map[string]float64) {
	t.Helper()
	styles := cascadeHTML(t, src, nil)
	for id, px := range want {
		wantFontSize(t, "#"+id, styleByID(t, styles, id), px)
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
// SmallerSize, platform/fonts/font_description.cc:185-191 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :193-199 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontSizeScalesWhenTheGenericFamilyChanges(t *testing.T) {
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

// wantBeforeFontSizes checks the font-size of the ::before of each element of
// src that want names by id.
func wantBeforeFontSizes(t *testing.T, src string, want map[string]float64) {
	t.Helper()
	doc, err := html.Parse(src)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)
	sheets := ParseDocumentStylesheets(doc)
	for id, px := range want {
		node := doc.Root.ElementByID(id)
		wantFontSize(t, "#"+id+"::before", ComputePseudoElementStyle(node, "before", sheets, 800, 600, styles[node]), px)
	}
}

// A pseudo-element's parent is its originating element.
func TestFontSizeOfMonospacePseudoElement(t *testing.T) {
	wantBeforeFontSizes(t, `<!DOCTYPE html><style>
		#p::before { content: "a"; font-family: monospace }
		#q::before { content: "a"; font-family: monospace; font-size: 2em }
		#pre::before { content: "a" }
		#r::before { content: "a"; font-family: serif }
		</style><p id="p">b</p><p id="q">b</p><pre id="pre">b</pre><pre id="r">b</pre>`,
		map[string]float64{"p": 13, "q": 26, "pre": 13, "r": 16})
}

// A size the pseudo-element declares is that declaration's, also when it is
// written as the originating element's computed size is: a px size is
// absolute, where the size it would have inherited is a keyword's or a
// font-relative one and follows the family.
func TestFontSizeDeclaredByPseudoElementIsNotTheInheritedSize(t *testing.T) {
	wantBeforeFontSizes(t, `<!DOCTYPE html><style>
		#p::before { content: "a"; font: 16px monospace }
		#pre::before { content: "a"; font-family: serif; font-size: 13px }
		#q::before { content: "a"; font: 20px monospace }
		</style><p id="p">b</p><pre id="pre">b</pre><p id="q" style="font-size: 1.25em">b</p>`,
		map[string]float64{"p": 16, "pre": 13, "q": 20})
}

// A math function that is a percentage is a percentage: as absolute as the
// parent's size, where every other math function is absolute
// (CSSPrimitiveValue::IsPercentage, core/css/css_primitive_value.cc:195-200 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :194-199 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, is CSSMathFunctionValue's
// category kCalcPercent; StyleBuilderConverterBase::ConvertFontSize takes
// that branch first, core/css/resolver/style_builder_converter.cc:952-958 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :950-956 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontSizeOfPercentageMathFunction(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><body>
		<div id="calc" style="`+mono+`font-size: calc(100%)">a</div>
		<div id="min" style="`+mono+`font-size: min(150%, 200%)">a</div>
		<div id="parent" style="font-size: calc(125%)"><code id="code">a</code></div>
		<div id="mixed" style="`+mono+`font-size: calc(100% + 0px)">a</div>
		<div style="font-size: 20px"><span id="below-absolute" style="`+mono+`font-size: calc(150%)">a</span></div>
		</body>`,
		map[string]float64{"calc": 13, "min": 19.5, "parent": 20, "code": 16.25, "mixed": 16, "below-absolute": 30})
}

// `font-size: math` is the parent's size, as absolute as it is, scaled by
// MathScriptScaleFactor, which is 1 between equal math-depths; louis14 has no
// math-depth (StyleBuilderConverter::ConvertFontSize,
// core/css/resolver/style_builder_converter.cc:983-988 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :981-986 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; MathScriptScaleFactor :857-862,
// :855-860).
func TestFontSizeMath(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><body>
		<div style="font-size: 40px"><span id="absolute" style="`+mono+`font-size: math">a</span></div>
		<div style="font-size: 2em"><span id="relative" style="`+mono+`font-size: math">a</span>
			<span id="standard" style="font-size: math">a</span></div>
		</body>`,
		map[string]float64{"absolute": 40, "relative": 26, "standard": 32})
}

// An animated font-size is a size in px, absolute unless it holds a
// percentage, which is as absolute as the parent's size: a keyword is its
// size for the element's family, a font-relative length is the parent's,
// `initial` is the keyword medium, `inherit` the parent's size, and no size
// carries a keyword (CSSFontSizeInterpolationType::ApplyStandardPropertyValue,
// MaybeConvertKeyword, MaybeConvertInitial and MaybeConvertInherit,
// core/animation/css_font_size_interpolation_type.cc:136-153, :58-82, :92-97
// and :99-107 @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). So an animated em size of a
// monospace element is not scaled, and a child of another family keeps an
// animated keyword's size.
func TestAnimatedFontSizeIsAbsolute(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><style>
		@keyframes em { from { font-size: 1em } to { font-size: 3em } }
		@keyframes same { from, to { font-size: 2em } }
		@keyframes keyword { from, to { font-size: large } }
		@keyframes percent { from, to { font-size: 200% } }
		@keyframes computed { from, to { font-size: 13px } }
		@keyframes shorthand { from, to { font: 2em monospace } }
		@keyframes initial-size { from, to { font-size: initial } }
		@keyframes inherit-size { from, to { font-size: inherit } }
		@keyframes revert-size { from, to { font-size: revert } }
		pre { animation: 1s linear paused }
		</style><body>
		<pre id="em" style="animation-name: em">a</pre>
		<pre id="em-half" style="animation-name: em; animation-delay: -0.5s">a</pre>
		<pre id="same" style="animation-name: same">a</pre>
		<pre id="keyword" style="animation-name: keyword">a<span id="keyword-serif" style="font-family: serif">b</span></pre>
		<pre id="percent" style="animation-name: percent">a</pre>
		<pre id="computed" style="animation-name: computed">a<span id="computed-serif" style="font-family: serif">b</span></pre>
		<div style="font-size: 20px"><pre id="percent-below-absolute" style="animation-name: percent">a</pre></div>
		<pre id="shorthand" style="animation-name: shorthand">a</pre>
		<pre id="initial" style="animation-name: initial-size">a<span id="initial-serif" style="font-family: serif">b</span></pre>
		<pre id="inherit" style="animation-name: inherit-size">a</pre>
		<pre id="revert" style="font-size: 2em; animation-name: revert-size">a</pre>
		<pre><span id="keyword-inherited-family" style="font-family: inherit; animation: keyword 1s linear paused">a</span></pre>
		</body>`,
		map[string]float64{
			"em": 16, "em-half": 32, "same": 32,
			"keyword": 16, "keyword-serif": 16,
			"percent":  26,
			"computed": 13, "computed-serif": 13,
			"percent-below-absolute": 40,
			"shorthand":              32,
			"initial":                13, "initial-serif": 13,
			"inherit": 16,
			// No origin below the author's declares one: unset, the parent's.
			"revert":                   16,
			"keyword-inherited-family": 16,
		})
}

// The underlying value a neutral font-size keyframe reads is the element's
// own specified size, in px
// (CSSFontSizeInterpolationType::MaybeConvertStandardPropertyUnderlyingValue,
// core/animation/css_font_size_interpolation_type.cc:130-134 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), not the parent's size and not
// the declared text. The animation writes it as it writes every size,
// absolute (ApplyStandardPropertyValue, :136-153 at both), so a child of
// another family keeps it.
func TestAnimatedFontSizeUnderlyingValue(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><style>
		@keyframes to { to { font-size: 3em } }
		pre { animation: to 1s linear paused }
		</style><body>
		<pre id="start">a<span id="start-serif" style="font-family: serif">b</span></pre>
		<pre id="half" style="animation-delay: -0.5s">a</pre>
		<pre id="declared" style="font-size: 1.5em">a</pre>
		<pre id="declared-half" style="font-size: 1.5em; animation-delay: -0.5s">a</pre>
		</body>`,
		map[string]float64{
			"start": 13, "start-serif": 13,
			"half":     30.5,                         // (13px + 3 x 16px) / 2
			"declared": 19.5, "declared-half": 33.75, // (19.5px + 48px) / 2
		})
}

// A font-relative length of another property in a keyframe reads the
// element's own font-size, as every length but font-size's does
// (StyleResolverState::CssToLengthConversionData,
// core/css/resolver/style_resolver_state.h:128-133 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :125-130 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), not its parent's.
func TestKeyframeLengthReadsElementFontSize(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html><style>
		@keyframes margin { from { margin-left: 1em } to { margin-left: 3em } }
		</style><body>
		<pre id="margin" style="animation: margin 1s linear -0.5s paused">a</pre>
		<div style="font-size: 20px"><pre id="margin-inherit" style="font-size: inherit; animation: margin 1s linear -0.5s paused">a</pre></div>
		</body>`, nil)
	wantLength(t, "#margin", styleByID(t, styles, "margin"), "margin-left", 26)
	wantLength(t, "#margin-inherit", styleByID(t, styles, "margin-inherit"), "margin-left", 40)
}

// A declaration whose value is no font-size, or a negative one, sets no size:
// Blink's parser drops it (ConsumeFontSize reads a non-negative length or
// percentage, core/css/properties/css_parsing_utils.cc:6179-6194 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :6217-6232 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and FontBuilder::SetSize returns
// before it writes a negative size (core/css/resolver/font_builder.cc:273-290
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :272-289 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). With no other declaration the
// size is the inherited one. A math function is in range whatever it computes
// to: it is clamped. A keyframe with such a declaration declares no
// font-size: it is neutral, and an animation whose keyframes are all so
// leaves the size alone.
func TestFontSizeThatCannotBeSetIsInherited(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><style>
		@keyframes negative { from, to { font-size: -5px } }
		@keyframes negative-from { from { font-size: -5px } to { font-size: 40px } }
		</style><body><div style="font-size: 20px">
		<p id="negative" style="font-size: -5px">a</p>
		<p id="negative-em" style="font-size: -1em">a</p>
		<p id="negative-percent" style="font-size: -50%">a</p>
		<p id="negative-calc" style="font-size: calc(-5px)">a</p>
		<p id="no-size" style="font-size: bogus">a</p>
		<pre id="negative-monospace" style="font-size: -5px">a<span id="negative-serif" style="font-family: serif">b</span></pre>
		<p id="negative-keyframe" style="animation: negative 1s linear paused">a</p>
		<p id="negative-from" style="animation: negative-from 1s linear -0.5s paused">a</p>
		</div><p id="negative-relative" style="`+mono+`font-size: -5px">a</p></body>`,
		map[string]float64{
			"negative": 20, "negative-em": 20, "negative-percent": 20, "no-size": 20,
			"negative-calc":      0,
			"negative-monospace": 20, "negative-serif": 20,
			"negative-keyframe": 20,
			// Halfway from the underlying 20px to 40px.
			"negative-from": 30,
			// The inherited keyword medium, at the monospace family's size.
			"negative-relative": 13,
		})
}

// The root element has no parent, so its style is resolved below the initial
// style (StyleResolver::ApplyBaseStyleNoCache,
// core/css/resolver/style_resolver.cc:2017-2023 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1785-1791 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and that is the parent whose
// font CSSFontSizeInterpolationType reads for an animated size
// (core/animation/css_font_size_interpolation_type.cc:58-82 and :109-128, the
// same lines at both). It is so too in a document without <html>, whose root
// the cascade runs below the synthetic doc.Root style that holds the root's
// own computed font (inheritanceParent). The parent of the root's ::before is
// the root, in either document.
func TestAnimatedFontSizeOfTheRootElement(t *testing.T) {
	const (
		animation = `animation: k 1s linear paused;`
		halfway   = `animation: k 1s linear -0.5s paused;`
	)
	documents := []struct {
		name  string
		parse func(style string) (*html.Document, error)
	}{
		{"svg", func(style string) (*html.Document, error) {
			return html.ParseSVGDocument(`<svg xmlns="http://www.w3.org/2000/svg" id="root">` + style + `<text id="text">a</text></svg>`)
		}},
		{"html", func(style string) (*html.Document, error) {
			return html.Parse(`<!DOCTYPE html><html id="root"><head>` + style + `</head><body><p id="text">a</p></body></html>`)
		}},
	}
	for _, tt := range []struct {
		name, keyframes, root, before string
		wantRoot, wantBefore          float64
	}{
		{"em", "from, to { font-size: 2em }", animation, "", 32, 32},
		{"percent", "from, to { font-size: 200% }", animation, "", 32, 32},
		{"larger below a declared size", "from, to { font-size: larger }", "font-size: 2em; " + animation, "", 19.2, 19.2},
		{"inherit", "from, to { font-size: inherit }", "font-size: 2em; " + animation, "", 16, 16},
		{"revert", "from, to { font-size: revert }", "font-size: 2em; " + animation, "", 16, 16},
		// Halfway from the initial 16px, which no origin declares, to 40px.
		{"revert to a size", "from { font-size: revert } to { font-size: 40px }", halfway, "", 28, 28},
		{"pseudo-element", "from, to { font-size: 2em }", "font-size: 2em;", animation, 32, 64},
		{"root and pseudo-element", "from, to { font-size: 2em }", animation, animation, 32, 64},
	} {
		for _, document := range documents {
			t.Run(tt.name+"/"+document.name, func(t *testing.T) {
				doc, err := document.parse(`<style>
					@keyframes k { ` + tt.keyframes + ` }
					#root { ` + tt.root + ` }
					#root::before { content: "b"; ` + tt.before + ` }
					</style>`)
				if err != nil {
					t.Fatalf("parse: %v", err)
				}
				styles := ApplyStylesToDocument(doc, 800, 600)
				root := doc.Root.ElementByID("root")
				if root == nil {
					t.Fatal("no #root")
				}
				wantFontSize(t, "#root", styles[root], tt.wantRoot)
				wantFontSize(t, "#text", styleByID(t, styles, "text"), tt.wantRoot)
				before := ComputePseudoElementStyle(root, "before", ParseDocumentStylesheets(doc), 800, 600, styles[root])
				wantFontSize(t, "#root::before", before, tt.wantBefore)
			})
		}
	}
}

// The underlying value of an animated font-size is the specified size of the
// element's base style (MaybeConvertStandardPropertyUnderlyingValue,
// core/animation/css_font_size_interpolation_type.cc:130-134, the same lines
// @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In that style sibling-index()
// and sibling-count() are the numbers of the element the style is resolved
// for (CSSMathExpressionSiblingFunction::ComputeDouble,
// core/css/css_math_expression_node.cc:5585-5611 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :5580-5606 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which for a pseudo-element is
// its originating one (NthIndexCache::NthChildIndex and NthLastChildIndex,
// core/dom/nth_index_cache.cc:157-160 and :192-195 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :156-159 and :191-194 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). So a neutral keyframe reads a
// size declared with one, and so does an em in another property's
// interpolating keyframe.
func TestAnimatedFontSizeUnderlyingValueWithTreeCountingFunction(t *testing.T) {
	const src = `<!DOCTYPE html><style>
		@keyframes to-60 { to { font-size: 60px } }
		@keyframes margin { to { margin-left: 2em } }
		p { font-size: calc(10px * sibling-index()) }
		#host::before { content: "b"; font-size: calc(5px * sibling-count()); animation: to-60 1s linear -0.5s paused }
		</style><body><div style="font-size: 20px">
		<p>a</p><p>a</p>
		<p id="start" style="animation: to-60 1s linear paused">a</p>
		<p id="margin" style="animation: margin 1s linear -0.5s paused">a</p>
		<p id="halfway" style="animation: to-60 1s linear -0.5s paused">a</p>
		<p id="host">a</p>
		</div></body>`
	styles := cascadeHTML(t, src, nil)
	// The third child, at its own 30px.
	wantFontSize(t, "#start", styleByID(t, styles, "start"), 30)
	// The fourth child, at its own 40px; margin-left is halfway from 0 to 2em.
	wantFontSize(t, "#margin", styleByID(t, styles, "margin"), 40)
	wantLength(t, "#margin", styleByID(t, styles, "margin"), "margin-left", 40)
	// The fifth child, halfway from its own 50px to 60px.
	wantFontSize(t, "#halfway", styleByID(t, styles, "halfway"), 55)
	// The sixth of six children; its ::before is halfway from 30px to 60px.
	wantFontSize(t, "#host", styleByID(t, styles, "host"), 60)
	wantBeforeFontSizes(t, src, map[string]float64{"host": 45})
}

// A keyframe's font-size that is none is a declaration Blink's parser drops
// (ConsumeFontSize, core/css/properties/css_parsing_utils.cc:6179-6194 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :6217-6232 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so an effect with no other
// font-size does not animate font-size, wherever it is sampled: also at the
// end, where the keyframe declares none. The element's own declaration then
// reads the animated custom property.
func TestKeyframesWithNoValidFontSizeDoNotAnimateIt(t *testing.T) {
	wantFontSizes(t, `<!DOCTYPE html><style>
		@keyframes k { from { font-size: -5px; --x: 40px } to { --x: 40px } }
		p { --x: 10px; font-size: var(--x) }
		</style><body><div style="font-size: 20px">
		<p id="start" style="animation: k 1s linear paused">a</p>
		<p id="halfway" style="animation: k 1s linear -0.5s paused">a</p>
		<p id="end" style="animation: k 1s linear -1s forwards paused">a</p>
		</div></body>`,
		map[string]float64{"start": 40, "halfway": 40, "end": 40})
}

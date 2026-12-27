package layout

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"louis14/pkg/html"
	"louis14/pkg/text"
)

// characterPositionCase is a block 200px wide of the given style in 20px Ahem,
// and where its characters are in Chrome 159.0.8154.59: "字@0+60 X@60+20" is an
// ideograph at 0 that is 60 wide with its share of the justification, and an X
// after it. " | " is between two lines, an annotation line being above its
// base line. "_" is a space, "\t" a tab and "~" the hyphen of a broken line. A
// character has the marks after it with it, and one without a width is left
// out, as are digits: they stand for text that is combined upright.
//
// The content stands for: [] an inline-block 20px square, <property:value> a
// span of that style, and <r>base|annotation</r> a ruby whose annotation is as
// large as its base; <r style> is one with a style.
type characterPositionCase struct {
	style, content, want string
}

// justifyAll justifies every line of a block, the last one too.
const justifyAll = "text-align:justify;text-align-last:justify"

var (
	rubyNotation = regexp.MustCompile(`<r( [^>]*)?>`)
	spanNotation = regexp.MustCompile(`<([a-z-]+:[^>]*)>`)
)

// characterPositionPage returns the page of a characterPositionCase.
func characterPositionPage(style, content string) string {
	content = rubyNotation.ReplaceAllString(content, `<ruby style="$1">`)
	content = spanNotation.ReplaceAllString(content, `<span style="$1">`)
	content = strings.NewReplacer("</>", "</span>", "</r>", "</ruby>", "|", `<rt style="font-size:20px">`,
		"[]", `<i style="display:inline-block;width:20px;height:20px"></i>`).Replace(content)
	return ahemBlockPage("font-size:20px;text-autospace:no-autospace;width:200px;"+style, content)
}

func checkCharacterPositions(t *testing.T, cases []characterPositionCase) {
	t.Helper()
	for _, c := range cases {
		if got := describeLayout(t, characterPositionPage(c.style, c.content), characterPositions); got != c.want {
			t.Errorf("%s {%s}\n got %s\nwant %s", c.content, c.style, got, c.want)
		}
	}
}

// characterPositions returns where the characters of the text boxes in m are,
// in the notation of characterPositionCase, from their shape results.
func characterPositions(m *Box) string {
	var s strings.Builder
	characters := charactersIn(m)
	for i, c := range characters {
		if i > 0 {
			if c.line-characters[i-1].line > 3 {
				s.WriteString(" |")
			}
			s.WriteByte(' ')
		}
		s.WriteString(c.text + "@" + rounded(c.start, 10) + "+" + rounded(c.extent, 10))
	}
	return s.String()
}

// rounded returns v to the nearest of parts in one, without a sign if it is 0.
func rounded(v, parts float64) string {
	return strconv.FormatFloat(math.Round(v*parts)/parts+0, 'f', -1, 64)
}

// characterExtent is a character with the marks after it, its line's position
// across the lines, and where it is along the line. Its glyph is before past
// start, and glyph wide without any spacing.
type characterExtent struct {
	text                               string
	line, start, extent, before, glyph float64
}

// charactersIn returns the characters of the text boxes in m, from m's own
// line-left edge, line by line.
func charactersIn(m *Box) []characterExtent {
	var characters []characterExtent
	for _, b := range paintedTextBoxes(m) {
		writingMode, _ := b.Style.Get("writing-mode")
		vertical := strings.HasPrefix(writingMode, "vertical")
		line, start := b.Y-m.Y, b.X-m.X
		if vertical {
			line, start = -b.X, b.Y-m.Y
		}
		for _, c := range charactersOf(b, vertical) {
			if c.extent == 0 || c.text[0] >= '0' && c.text[0] <= '9' {
				continue
			}
			first, _ := utf8.DecodeRuneInString(c.text)
			c.text = characterNotation.Replace(string(first))
			c.line, c.start = line, start+c.start
			characters = append(characters, c)
		}
	}
	slices.SortStableFunc(characters, func(a, b characterExtent) int {
		return cmp.Or(cmp.Compare(a.line, b.line), cmp.Compare(a.start, b.start))
	})
	return characters
}

var characterNotation = strings.NewReplacer(" ", "_", "\u00A0", "_", "\u2010", "~")

// charactersOf returns the characters of a text box, from its line-left edge. A
// box without a shape result has one, all of its text.
func charactersOf(b *Box, vertical bool) []characterExtent {
	if b.TextShapeResult == nil {
		extent := b.Width
		if vertical {
			extent = b.Height
		}
		return []characterExtent{{text: b.Text, extent: extent, glyph: extent}}
	}
	scale := b.TextFitScale.Factor()
	ends := text.GraphemeClusterEnds(b.Text)
	positions := b.TextShapeResult.CaretPositionsForOffsets(append([]int{0}, ends...), ends)
	before, spacing := map[int]float64{}, map[int]float64{}
	for _, c := range b.TextShapeResult.Clusters() {
		before[c.Start] = c.SpacingBefore * scale
		spacing[c.Start] = (c.SpacingBefore + c.Spacing) * scale
	}
	characters := make([]characterExtent, len(ends))
	start := 0
	for i, end := range ends {
		from, to := positions[i]*scale, positions[i+1]*scale
		extent := math.Abs(to - from)
		characters[i] = characterExtent{text: b.Text[start:end], start: min(from, to), extent: extent, before: before[start], glyph: extent - spacing[start]}
		start = end
	}
	return characters
}

// TestJustification checks which characters justification makes wider for each
// value of text-justify, and that the first and the last of a line stay at its
// edges (JustificationContext::CheckOpportunity, platform/text/
// justification_opportunity.cc:39-133, and ApplyJustificationInternal, core/
// layout/inline/justification_utils.cc:238-313 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestJustification(t *testing.T) {
	checkCharacterPositions(t, []characterPositionCase{
		{justifyAll, `XX XX X`, "X@0+20 X@20+20 _@40+50 X@90+20 X@110+20 _@130+50 X@180+20"},
		{justifyAll, `字字X字`, "字@0+60 字@60+60 X@120+20 字@140+60"},
		{justifyAll, `字 字`, "字@0+90 _@90+90 字@180+20"},
		{justifyAll, `字&shy;字`, "字@0+180 字@180+20"},
		{justifyAll, `字[]字`, "字@0+90 字@110+90"},
		{justifyAll, `X[] X`, "X@0+20 _@40+140 X@180+20"},
		{justifyAll, `X&nbsp;X`, "X@0+20 _@20+160 X@180+20"},
		{justifyAll + ";direction:rtl", `字字X`, "字@0+90 字@90+90 X@180+20"},
		{justifyAll + ";text-justify:inter-character", `XXXX`, "X@0+60 X@60+60 X@120+60 X@180+20"},
		{justifyAll + ";text-justify:inter-character", `X[][]X`, "X@0+80 X@120+80"},
		{justifyAll + ";text-justify:inter-character", `[]XX`, "X@20+160 X@180+20"},
		{justifyAll + ";text-justify:inter-character", `Xe&#x301;X`, "X@0+90 e@90+90 X@180+20"},
		{justifyAll + ";text-justify:inter-word", `字字 字`, "字@0+20 字@20+20 _@40+140 字@180+20"},
		{justifyAll + ";width:70px", `字字&shy;XX`, "字@0+25 字@25+25 ~@50+20 | X@0+20 X@20+20"},
		{justifyAll + ";width:70px;text-justify:inter-character", `XX&shy;XX`, "X@0+25 X@25+25 ~@50+20 | X@0+50 X@50+20"},
		{justifyAll, `X <text-justify:none>X X</> X`, "X@0+20 _@20+50 X@70+20 _@90+20 X@110+20 _@130+50 X@180+20"},
		{justifyAll, `X <text-justify:inter-character>XX</> X`, "X@0+20 _@20+40 X@60+40 X@100+40 _@140+40 X@180+20"},
		{justifyAll + ";text-justify:none", `X X 字字`, "X@0+20 _@20+20 X@40+20 _@60+20 字@80+20 字@100+20"},
		{justifyAll + ";text-justify:inter-character", `X<b style="font-weight:400">X</b>X`, "X@0+90 X@90+90 X@180+20"},
		{justifyAll + ";text-justify:inter-character;letter-spacing:5px", `XXX`, "X@0+87.5 X@87.5+87.5 X@175+25"},
		{justifyAll + ";letter-spacing:5px", `字字字`, "字@0+87.5 字@87.5+87.5 字@175+25"},
		{justifyAll + ";word-spacing:10px", `X X 字`, "X@0+20 _@20+70 X@90+20 _@110+70 字@180+20"},
		{justifyAll + ";text-spacing-trim:normal", `字、（字`, "字@0+63.3 、@63.3+63.3 （@126.7+53.3 字@180+20"},
		{justifyAll + ";text-spacing-trim:normal", `（字字」`, "（@0+60 字@60+60 字@120+60 」@180+20"},
		{justifyAll + ";text-spacing-trim:trim-start", `「字字」、字`, "「@0+30 字@30+40 字@70+40 」@110+30 、@140+40 字@180+20"},
		{justifyAll + ";text-autospace:normal", `字X字字`, "字@0+60.8 X@60.8+22.5 字@83.3+96.7 字@180+20"},
		{justifyAll + ";text-justify:inter-character;text-autospace:normal", `字X字`, "字@0+90 X@90+90 字@180+20"},
		{justifyAll + ";width:100px", `字字字 字字字`, "字@0+20 字@20+20 字@40+20 _@60+20 字@80+20 | 字@0+80 字@80+20"},
		{justifyAll + ";width:90px", `字字字字字字`, "字@0+23.3 字@23.3+23.3 字@46.7+23.3 字@70+20 | 字@0+70 字@70+20"},
		{justifyAll, `字<margin:0 10px>字</>字`, "字@0+80 字@90+80 字@180+20"},
		{justifyAll, `字<padding:0 10px>X</>字`, "字@0+80 X@90+20 字@120+80"},
		{justifyAll + ";white-space:pre-wrap", `字字`, "字@0+180 字@180+20"},
		{justifyAll, `字字<br>XX`, "字@0+180 字@180+20 | X@0+20 X@20+20"},
		{justifyAll, `字<text-combine-upright:all>12</>字`, "字@0+80 字@120+80"},
		{justifyAll + ";text-justify:inter-character", `XX[]`, "X@0+90 X@90+90"},
		{justifyAll, `&#x200b;字&#x200d;字`, "字@0+180 字@180+20"},
		{justifyAll + ";width:90px;hyphens:manual", `X X&shy;XXXX`, "X@0+20 _@20+30 X@50+20 ~@70+20 | X@0+20 X@20+20 X@40+20 X@60+20"},
		{justifyAll + ";width:70px;direction:rtl", `字字&shy;XX`, "字@0+25 字@25+25 ~@50+20 | X@30+20 X@50+20"},
		{justifyAll + ";text-indent:20px", `字字X`, "字@20+80 字@100+80 X@180+20"},
		{justifyAll + ";text-justify:inter-character", `<bdo dir=rtl>XX[]X</bdo>`, "X@0+60 X@80+60 X@140+60"},
		{justifyAll, `字<bdo dir=rtl>字X 字</bdo>字`, "字@0+40 字@40+40 _@80+40 X@120+20 字@140+40 字@180+20"},
		{justifyAll + ";text-justify:inter-character", `<white-space:pre>X  X</>`, "X@0+60 _@60+60 _@120+60 X@180+20"},
		{justifyAll + ";white-space:break-spaces", `字 字`, "字@0+90 _@90+90 字@180+20"},
		{justifyAll + ";text-justify:inter-character", `X&#x200d;X&#x2060;X`, "X@0+90 X@90+90 X@180+20"},
		{justifyAll, `字<wbr>字`, "字@0+180 字@180+20"},
		{justifyAll + ";hyphenate-character:'字'", `字字&shy;字字字字字字字字字`, "字@0+20 字@20+20 字@40+20 字@60+20 字@80+20 字@100+20 字@120+20 字@140+20 字@160+20 字@180+20 | 字@0+20"},
		{"writing-mode:vertical-rl;height:200px;text-align-last:justify;text-orientation:upright", `字X 字`, "字@0+80 X@80+20 _@100+80 字@180+20"},
		{"writing-mode:vertical-rl;height:200px;text-align-last:justify", `X字<text-combine-upright:all>12</>字X`, "X@0+20 字@20+70 字@135+45 X@180+20"},
		{"writing-mode:vertical-rl;height:200px;text-align-last:justify;text-justify:inter-character", `X<text-combine-upright:all>12</>[]X`, "X@0+60 X@140+60"},
	})
}

// TestJustification_Scripts checks how the characters that Ahem does not have,
// whose fallback fonts differ from Chrome's, share the space: Hangul is no
// ideograph, an emoji is one, and Arabic and Devanagari take no space from
// text-justify: inter-character, but give an opportunity before what follows
// them. Each want is the share of each character in Chrome 159 of the space of
// its line, from left to right.
func TestJustification_Scripts(t *testing.T) {
	const interCharacter = ";text-justify:inter-character"
	for _, c := range []characterPositionCase{
		{"", "가나 다", "가0 나0 _1 다0"},
		{interCharacter, "가나 다", "가0.33 나0.33 _0.33 다0"},
		{"", "😀😀", "😀1 😀0"},
		{"", "😀 X", "😀0.5 _0.5 X0"},
		{";direction:rtl", "אב גד הו", "ו0 ה0 _0.5 ד0 ג0 _0.5 ב0 א0"},
		{";direction:rtl", "אב字X", "字1 X0 ב0 א0"},
		{";direction:rtl", "X字אב", "ב0 א0 X0 字1"},
		{interCharacter, "سلا ab", "ا0 ل0 س0 _0.67 a0.33 b0"},
		{interCharacter, "س[]X", "س0 X0.5"},
		{interCharacter, "क्षX", "क1 X0"},
	} {
		lineOf := func(style string) (characters []characterExtent, end float64) {
			characters = charactersIn(findBoxByID(layoutRootTestHTML(t, characterPositionPage(style, c.content)), "m"))
			for _, character := range characters {
				end = max(end, character.start+character.extent)
			}
			return characters, end
		}
		natural, naturalEnd := lineOf(strings.TrimPrefix(c.style, ";") + ";text-align:left")
		justified, end := lineOf(justifyAll + c.style)
		if len(natural) != len(justified) {
			t.Errorf("%s {%s}: %d characters, %d of them justified", c.content, c.style, len(natural), len(justified))
			continue
		}
		var shares []string
		for i, character := range justified {
			shares = append(shares, character.text+rounded((character.extent-natural[i].extent)/(end-naturalEnd), 100))
		}
		if got := strings.Join(shares, " "); got != c.want {
			t.Errorf("%s {%s}\n got %s\nwant %s", c.content, c.style, got, c.want)
		}
	}
}

// TestJustification_Tabs checks that each tab is an opportunity of its own, and
// that a tab is as wide as its stop is far and its share
// (ShapeResult::CreateForTabulationCharacters, platform/fonts/shaping/
// shape_result.cc:2093-2139 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// Chrome 159).
func TestJustification_Tabs(t *testing.T) {
	checkCharacterPositions(t, []characterPositionCase{
		{justifyAll + ";white-space:pre", `X&#9;X X`, "X@0+20 \t@20+140 X@160+20 _@180+20 X@200+20"},
		{justifyAll + ";white-space:pre", `X 字&#9;X 字`, "X@0+20 _@20+20 字@40+20 \t@60+100 X@160+20 _@180+20 字@200+20"},
		{justifyAll + ";white-space:pre;tab-size:2", `X&#9;&#9;&#9;X`, "X@0+20 \t@20+40 \t@60+60 \t@120+60 X@180+20"},
		{justifyAll + ";white-space:pre;tab-size:1", `X&#9;&#9;&#9;`, "X@0+20 \t@20+80 \t@100+80 \t@180+20"},
		{justifyAll + ";text-justify:inter-character;white-space:pre;tab-size:2", `X&#9;&#9;&#9;X`, "X@0+35 \t@35+35 \t@70+55 \t@125+55 X@180+20"},
		{justifyAll + ";white-space:pre;tab-size:2;direction:rtl", `<bdo dir=rtl>X&#9;&#9;&#9;X</bdo>`, "X@0+20 \t@20+40 \t@60+60 \t@120+60 X@180+20"},
		{justifyAll + ";white-space:pre;tab-size:1;direction:rtl", `<bdo dir=rtl>X&#9;&#9;&#9;</bdo>`, "\t@0+60 \t@60+60 \t@120+60 X@180+20"},
		{justifyAll + ";white-space:pre;tab-size:2", `字&#9;字<r>字&#9;字<rt>x</r>`, "x@96+104 | 字@0+32 \t@32+32 字@64+32 字@96+32 \t@128+52 字@180+20"},
	})
}

// TestJustification_LaidOutAgain checks text that is laid out more than once,
// for the size of its box or for another way to break its lines: the glyphs its
// lines share are not made wider by it.
func TestJustification_LaidOutAgain(t *testing.T) {
	checkCharacterPositions(t, []characterPositionCase{
		{justifyAll + ";width:120px;text-wrap:balance", `字字字字字字字`, "字@0+33.3 字@33.3+33.3 字@66.7+33.3 字@100+20 | 字@0+50 字@50+50 字@100+20"},
		{justifyAll + ";width:120px;text-wrap:pretty", `字字X字 XX XXX 字X`, "字@0+33.3 字@33.3+33.3 X@66.7+20 字@86.7+33.3 | X@0+20 X@20+20 _@40+20 X@60+20 X@80+20 X@100+20 | 字@0+100 X@100+20"},
		{justifyAll + ";width:120px;text-wrap:balance", `字X 字字X字 X字字`, "字@0+20 X@20+20 _@40+20 字@60+20 字@80+20 X@100+20 | 字@0+25 _@25+25 X@50+20 字@70+30 字@100+20"},
		{"width:300px;display:flex", `<div style="flex:1;text-align-last:justify">X X字</div><div style="flex:2;text-align-last:justify">X X字</div>`, "X@0+20 _@20+30 X@50+20 字@70+30 X@100+20 _@120+80 X@200+20 字@220+80"},
		{justifyAll, `<table style="width:200px;border-spacing:0;text-align-last:justify"><td style="padding:0">字字X</table>`, "字@0+90 字@90+90 X@180+20"},
		{"text-align-last:justify", `<div>X 字X</div><div style="width:100px">X 字X</div>`, "X@0+20 _@20+80 字@100+80 X@180+20 | X@0+20 _@20+30 字@50+30 X@80+20"},
		{"", `<div style="float:left;text-align-last:justify;min-width:120px">字字 X</div>`, "字@0+33.3 字@33.3+33.3 _@66.7+33.3 X@100+20"},
	})
}

// TestJustification_AnotherWidth lays one document out for viewports of several
// widths with one engine, which keeps what it has shaped.
func TestJustification_AnotherWidth(t *testing.T) {
	doc, err := html.Parse(characterPositionPage("width:auto;"+justifyAll, "X X字<r>字字|x</r>字"))
	if err != nil {
		t.Fatal(err)
	}
	const wide = "x@128+56 | X@0+20 _@20+36 X@56+20 字@76+52 字@128+36 字@164+36 字@200+20"
	const narrow = "x@95.6+45.2 | X@0+20 _@20+25.2 X@45.2+20 字@65.2+30.4 字@95.6+25.2 字@120.8+25.2 字@146+20"
	engine := NewLayoutEngine(0, 600)
	for _, c := range []struct {
		width float64
		want  string
	}{{220, wide}, {166, narrow}, {220, wide}} {
		engine.viewport.width = c.width
		if got := characterPositions(findBoxByID(engine.Layout(doc)[0], "m")); got != c.want {
			t.Errorf("%g wide\n got %s\nwant %s", c.width, got, c.want)
		}
	}
}

// TestJustification_TextFit checks that text-fit scales a line by what
// justification leaves of its room, tabs too.
func TestJustification_TextFit(t *testing.T) {
	checkCharacterPositions(t, []characterPositionCase{
		{justifyAll + ";text-fit:grow", `字字`, "字@0+180 字@180+20"},
		{justifyAll + ";text-fit:grow per-line", `X X字`, "X@0+20 _@20+80 X@100+20 字@120+80"},
		{justifyAll + ";width:60px;text-fit:shrink", `X字字`, "X@0+20 字@20+20 字@40+20"},
		{justifyAll + ";text-fit:grow;white-space:pre;tab-size:2", `X&#9;&#9;X`, "X@0+20 \t@20+70 \t@90+90 X@180+20"},
		{"text-align:justify;text-fit:grow", `字 字<br>X`, "字@0+66.7 _@66.7+66.7 字@133.3+66.7 | X@0+66.7"},
		{"text-align-last:justify;text-fit:grow", `字 字<br>X`, "字@0+200 _@200+200 字@400+200 | X@0+200"},
		{"text-fit:grow;white-space:pre;tab-size:2", `X&#9;&#9;X`, "X@0+40 \t@40+20 \t@60+40 X@100+40"},
		{"text-align-last:justify;text-fit:grow;white-space:pre;tab-size:2", `X&#9;&#9;X<br>XXXXX`, "X@0+40 \t@40+50 \t@90+70 X@160+40 | X@0+40 X@40+40 X@80+40 X@120+40 X@160+40"},
	})
}

// TestJustification_Ruby checks the ruby columns of a justified line, and the
// shorter one of a column's base and annotation, which ruby-align sets in the
// longer one. The first and the last text have the space at their line's edges
// (ApplyLeftAndRightExpansion, core/layout/inline/justification_utils.cc:329-390
// @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestJustification_Ruby(t *testing.T) {
	checkCharacterPositions(t, []characterPositionCase{
		{justifyAll, `<r>字字|x</r>字`, "x@0+110 | 字@0+90 字@90+90 字@180+20"},
		{justifyAll, `字<r>字字|x</r>`, "x@90+110 | 字@0+90 字@90+90 字@180+20"},
		{justifyAll, `字<r>字字|x</r>字`, "x@60+80 | 字@0+60 字@60+60 字@120+60 字@180+20"},
		{justifyAll, `<r>字字|x</r>`, "x@0+200 | 字@0+180 字@180+20"},
		{justifyAll, `<r>字|xxx</r>字`, "x@0+20 x@20+20 x@40+20 | 字@0+60 字@50+150"},
		{justifyAll, `字<r>字|xxx</r>`, "x@140+20 x@160+20 x@180+20 | 字@0+150 字@140+60"},
		{justifyAll, `字<r>字|xxx</r>字`, "x@70+20 x@90+20 x@110+20 | 字@0+80 字@70+60 字@120+80"},
		{justifyAll, `<r>字|xxx</r>`, "x@0+90 x@90+20 x@110+90 | 字@0+200"},
		{justifyAll, `<r>字字|xxx</r>`, "x@0+90 x@90+20 x@110+90 | 字@0+180 字@180+20"},
		{justifyAll, `X <r>字字|xxxx</r> X`, "x@60+20 x@80+20 x@100+20 x@120+20 | X@0+20 _@20+50 字@60+50 字@110+30 _@130+50 X@180+20"},
		{justifyAll, `<r>字字|字字字</r>字`, "字@0+20 字@20+20 字@40+20 | 字@0+30 字@30+30 字@55+145"},
		{justifyAll, `字<r>字字|字</r>字`, "字@60+80 | 字@0+60 字@60+60 字@120+60 字@180+20"},
		{"width:400px", `<r>字字|xxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 | 字@0+50 字@50+30"},
		{"width:400px", `<r>x字|xxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 | x@0+30 字@30+50"},
		{"width:400px", `<r>XX|xxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 | X@0+40 X@40+40"},
		{"width:400px", `<r>X X|xxxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 | X@0+30 _@30+40 X@70+30"},
		{"width:400px", `<r>xxxx|字字</r>`, "字@0+50 字@50+30 | x@0+20 x@20+20 x@40+20 x@60+20"},
		{"width:400px", `<r>xxxxxxxx|字字</r>`, "字@0+120 字@120+40 | x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 x@100+20 x@120+20 x@140+20"},
		{"width:400px", `<r>xxxx|x x</r>`, "x@0+25 _@25+30 x@55+25 | x@0+20 x@20+20 x@40+20 x@60+20"},
		{"width:400px;white-space:pre-wrap", `<r>xxxxxx|x x </r>`, "x@0+30 _@30+40 x@70+20 _@90+30 | x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 x@100+20"},
		{"width:400px", `<r ruby-align:space-between>字字|xxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 | 字@0+60 字@60+20"},
		{"width:400px", `<r ruby-align:start>字字|xxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 | 字@0+20 字@20+60"},
		{"width:400px", `<r ruby-align:center>字字|xxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 | 字@0+40 字@40+40"},
		{"width:400px", `<r ruby-align:space-between>字|xxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 | 字@0+80"},
		{"width:400px", `<r text-justify:inter-character>XX|xxxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 | X@0+65 X@65+35"},
		{"width:400px", `<r text-justify:none>XX|xxxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 | X@0+50 X@50+50"},
		{"width:400px", `<r>字[]字|xxxxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 x@100+20 | 字@0+50 字@70+50"},
		{"width:400px", `<r>[] []|xxxxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 x@100+20 | _@35+50"},
		{"width:400px", `字<r>字字|xxxx</r>字`, "x@10+20 x@30+20 x@50+20 x@70+20 | 字@0+20 字@10+50 字@60+30 字@80+20"},
		{"width:400px", `<font-size:20px><r>字字|<font-size:10px>字字字字字字字字</></r></>`, "字@0+10 字@10+10 字@20+10 字@30+10 字@40+10 字@50+10 字@60+10 字@70+10 | 字@0+50 字@50+30"},
		{"width:400px", `<r><r>字|xxx</r>|xxxxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 x@100+20 | x@0+20 x@20+20 x@40+20 | 字@0+120"},
		{"width:400px", `<r>字<r>字|xxx</r>|xxxxxxxx</r>`, "x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 x@100+20 x@120+20 x@140+20 | x@77.5+20 x@97.5+20 x@117.5+20 | 字@0+87.5 字@77.5+82.5"},
		{justifyAll, `<r><r>字字|x</r>|xxxxxxx</r>字`, "x@0+20 x@20+20 x@40+20 x@60+20 x@80+20 x@100+20 x@120+20 | x@0+90 | 字@0+70 字@70+70 字@130+70"},
		{"width:400px;direction:rtl", `<r>字字|xxxx</r>`, "x@320+20 x@340+20 x@360+20 x@380+20 | 字@320+50 字@370+30"},
		{"width:400px;direction:rtl", `<r>字x字|xxxxxx</r>`, "x@280+20 x@300+20 x@320+20 x@340+20 x@360+20 x@380+20 | 字@280+50 x@330+20 字@350+50"},
		{justifyAll + ";direction:rtl", `字<r>字字|x</r>字`, "x@60+80 | 字@0+60 字@60+60 字@120+60 字@180+20"},
		{justifyAll + ";direction:rtl", `字<r>字|xxx</r>字`, "x@70+20 x@90+20 x@110+20 | 字@0+80 字@70+60 字@120+80"},
		{justifyAll + ";text-justify:inter-character", `X<r>X|xxx</r>X`, "x@70+20 x@90+20 x@110+20 | X@0+80 X@70+60 X@120+80"},
		{justifyAll + ";text-justify:inter-character", `X<r>X|xxx</r>[]X`, "x@55+20 x@75+20 x@95+20 | X@0+65 X@55+60 X@135+65"},
		{justifyAll + ";text-justify:none", `<r>字|xxx</r>字`, "x@0+20 x@20+20 x@40+20 | 字@0+60 字@50+20"},
		{justifyAll + ";width:120px", `<r>字字|x</r>字字字字字`, "x@0+40 | 字@0+20 字@20+20 字@40+20 字@60+20 字@80+20 字@100+20 | 字@0+20"},
		{justifyAll + ";width:130px", `<r>字字|xxx</r>字字字字字`, "x@0+20 x@20+20 x@40+20 | 字@0+30 字@30+30 字@55+30 字@85+25 字@110+20 | 字@0+110 字@110+20"},
		{justifyAll, `<r>字[]|x</r>字`, "x@0+110 | 字@0+90 字@110+90"},
		{justifyAll + ";text-justify:inter-character", `<r>[]X|x</r>X`, "x@0+110 | X@20+160 X@180+20"},
		{justifyAll + ";text-justify:inter-character", `[]<r>[]X|x</r>X`, "x@20+100 | X@40+140 X@180+20"},
		{justifyAll + ";text-indent:20px", `<r>字|xxx</r>`, "x@20+90 x@110+20 x@130+90 | 字@20+200"},
		{justifyAll + ";text-indent:-10px", `<r>字|xxx</r>`, "x@-10+90 x@80+20 x@100+90 | 字@-10+200"},
		{justifyAll + ";text-indent:20px", `<r>字字|x</r>`, "x@20+180 | 字@20+160 字@180+20"},
		{justifyAll + ";text-indent:20px", `字<r>字|xxx</r>`, "x@140+20 x@160+20 x@180+20 | 字@20+130 字@140+60"},
		{justifyAll + ";direction:rtl;text-indent:20px", `<r>字|xxx</r>`, "x@120+20 x@140+20 x@160+20 | 字@120+60"},
		{"text-align:justify", `<r>字字|xxxx</r>字`, "x@0+20 x@20+20 x@40+20 x@60+20 | 字@0+40 字@40+40 字@70+20"},
		{"text-align:justify", `<r>字字|xxxx</r>字<br>X`, "x@0+20 x@20+20 x@40+20 x@60+20 | 字@0+40 字@40+40 字@70+20 | X@0+20"},
		{"text-align:justify;text-align-last:right", `<r>字字|xxxx</r>字<br>X`, "x@110+20 x@130+20 x@150+20 x@170+20 | 字@110+40 字@150+40 字@180+20 | X@180+20"},
	})
}

// TestJustification_RubyOverhang checks lines with a ruby whose annotation
// overhangs the text beside it. The width of a line counts the overhang once
// results are taken off its end again, or a space is off the end of a ruby base,
// so such a line ends before the edge it is aligned to; so does the width of a
// justified ruby base that holds such a ruby, which its annotation is centred
// over (LineInfo::ComputeWidth in LineBreaker::Rewind and
// RemoveTrailingCollapsibleSpace, core/layout/inline/line_breaker.cc:4552,
// :2634-2645, and in JustifyResults, justification_utils.cc:155-156 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestJustification_RubyOverhang(t *testing.T) {
	checkCharacterPositions(t, []characterPositionCase{
		{"text-align:justify", `X<r>字|xxx</r>字<color:red>字</> <color:red>XXXXX</>`, "x@10+20 x@30+20 x@50+20 | X@0+20 字@10+60 字@60+100 字@160+20 | X@0+20 X@20+20 X@40+20 X@60+20 X@80+20"},
		{"text-align:right", `X<r>字|xxx</r>字<color:red>字</> <color:red>XXXXX</>`, "x@90+20 x@110+20 x@130+20 | X@80+20 字@90+60 字@140+20 字@160+20 | X@100+20 X@120+20 X@140+20 X@160+20 X@180+20"},
		{"text-align:center", `X<r>字|xxx</r>字<color:red>字</> <color:red>XXXXX</>`, "x@50+20 x@70+20 x@90+20 | X@40+20 字@50+60 字@100+20 字@120+20 | X@50+20 X@70+20 X@90+20 X@110+20 X@130+20"},
		{"text-align:right", `X<r>字|xxx</r>字<color:red>字</><color:red>XXXXX</>`, "x@10+20 x@30+20 x@50+20 | X@0+20 字@10+60 字@60+20 字@80+20 X@100+20 X@120+20 X@140+20 X@160+20 X@180+20"},
		{justifyAll, `X X<r>字|xxx</r><r>字 |x</r>`, "x@80+20 x@100+20 x@120+20 x@140+50 | X@0+20 _@20+50 X@70+20 字@80+60 字@140+50"},
		{"text-align:right", `X X<r>字|xxx</r><r>字 |x</r>`, "x@110+20 x@130+20 x@150+20 x@170+20 | X@60+20 _@80+20 X@100+20 字@110+60 字@170+20"},
		{"text-align:right", `<r>X<r>字|xxx</r>字 |x</r>`, "x@100+100 | x@110+20 x@130+20 x@150+20 | X@100+20 字@110+60 字@160+20"},
		{justifyAll, `<r>X<r>字|xxx</r>字 |x</r>`, "x@0+200 | x@10+20 x@30+20 x@50+20 | X@0+20 字@10+60 字@60+120"},
		{justifyAll, `<r>字<r>字|xxx</r>字|x</r>字`, "x@0+166.7 | x@43.3+20 x@63.3+20 x@83.3+20 | 字@0+53.3 字@43.3+60 字@93.3+86.7 字@180+20"},
		{justifyAll, `字<r>字<r>字|xxx</r>字|x</r>字`, "x@40+140 | x@70+20 x@90+20 x@110+20 | 字@0+40 字@40+40 字@70+60 字@120+60 字@180+20"},
	})
}

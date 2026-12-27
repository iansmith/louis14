package layout

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/text"
)

// The families of shapeResultFonts beside notoSerifFamily. The letters of the
// first join, U+1038 has no advance of its own in the second after another, the
// third has ligatures over spaces, the fourth has other punctuation in Japanese
// than in English, for some scripts, the fifth kerns an A with the space on
// either side of it, by 11 of 200, and the last joins letters too, and is the
// font of WPT's shaping tests.
const (
	kufiFamily     = "LOU1513Kufi"
	myanmarFamily  = "LOU1513Myanmar"
	ligatureFamily = "LOU1513Ligatures"
	cjkFamily      = "LOU1513CJK"
	kernedSpaces   = "LOU1564KernedSpaces"
	naskhFamily    = "LOU1564Naskh"
)

func shapeResultFonts(t testing.TB) text.FontConfig {
	t.Helper()
	fonts := notoSerifFonts(t)
	registerTestFont(t, fonts, kufiFamily, "NotoKufiArabic-Regular.ttf")
	registerTestFont(t, fonts, myanmarFamily, "NotoSansMyanmar-Regular.ttf")
	registerTestFont(t, fonts, ligatureFamily, "../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/LigatureSymbolsWithSpaces.woff")
	registerTestFont(t, fonts, cjkFamily, "NotoSansCJKsc-Regular.otf")
	registerTestFont(t, fonts, kernedSpaces, "LiberationSerif-Regular.ttf")
	registerTestFont(t, fonts, naskhFamily, "../pkg/visualtest/testdata/wpt-css3/fonts/noto/NotoNaskhArabic-regular.woff2")
	return fonts
}

// layoutTextBoxes lays out a block of 200px notoSerifFamily text that shrinks
// to fit, with style and content, in a wide viewport. style may close the
// block's rule and open another: see firstLine. It returns the block's box and
// the boxes of its text, line by line, each from left to right.
func layoutTextBoxes(t testing.TB, fonts text.FontConfig, style, content string) (block *Box, texts []*Box) {
	t.Helper()
	page := `<!DOCTYPE html><html lang="en"><style>body { margin:0 } #m { float:left; font:200px/1 ` + notoSerifFamily + `;` + style +
		`}</style><div id="m">` + content + `</div>`
	doc, err := html.Parse(page)
	if err != nil {
		t.Fatalf("parse %q: %v", page, err)
	}
	engine := NewLayoutEngine(2000, 600)
	engine.SetFontConfig(fonts)
	root := engine.Layout(doc)[0]
	if block = findBoxByID(root, "m"); block == nil {
		t.Fatalf("%q: no box for #m", page)
	}
	var walk func(box *Box)
	walk = func(box *Box) {
		if box.Text != "" {
			texts = append(texts, box)
		}
		for _, child := range box.Children {
			walk(child)
		}
	}
	walk(root)
	return block, texts
}

// groupLines returns texts by line: a box that is not below the one before, or
// left of it in vertical-rl text, is on its line.
func groupLines(texts []*Box, vertical bool) [][]*Box {
	var lines [][]*Box
	end := math.Inf(-1)
	for _, box := range texts {
		start, size := box.Y, box.Height
		if vertical {
			start, size = -box.X-box.Width, box.Width
		}
		if start+size/2 > end {
			lines = append(lines, nil)
			end = start + size
		}
		lines[len(lines)-1] = append(lines[len(lines)-1], box)
	}
	return lines
}

// textLines returns the widths of texts, grouped by line.
func textLines(texts []*Box) [][]float64 {
	var lines [][]float64
	for _, line := range groupLines(texts, false) {
		var widths []float64
		for _, box := range line {
			widths = append(widths, box.Width)
		}
		lines = append(lines, widths)
	}
	return lines
}

// nearChrome reports whether a length is the one that Chrome has, which rounds
// each advance to a pixel: louis14's may be off by one for each glyph, where
// kerning makes a difference of 16.
func nearChrome(got, want float64) bool { return math.Abs(got-want) <= 2.5 }

// checkTextLines compares the width of the block and those of the text on each
// of its lines with Chrome's.
func checkTextLines(t *testing.T, block *Box, texts []*Box, wantBlock float64, want [][]float64) {
	t.Helper()
	got := textLines(texts)
	if !nearChrome(block.Width, wantBlock) || !slices.EqualFunc(got, want, func(got, want []float64) bool {
		return slices.EqualFunc(got, want, nearChrome)
	}) {
		t.Errorf("a block %.2f wide with lines of %.2f (%q), want %v and %v",
			block.Width, got, textsOf(texts), wantBlock, want)
	}
}

// TestLineBreaker_ItemShapeResults: a line is broken by the shape results of
// the items, which are shaped with their neighbours, and the block that shrinks
// to fit is sized by the same ones, so that its text stays on one line
// (LineBreaker::BreakText and HandleTextForFastMinContent, core/layout/inline/
// line_breaker.cc:1639 and :1884 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// The widths are Chrome 159's, of a page with the same fonts.
func TestLineBreaker_ItemShapeResults(t *testing.T) {
	fonts := shapeResultFonts(t)
	const (
		av       = `<span>A</span><span>V</span>`
		arabic   = `<span>ع</span><span>ع</span><span>ع</span>`
		kufi     = "font-family:" + kufiFamily + ";"
		visarga  = "\u1038"
		breakAll = "width:0;word-break:break-all;"
		ligature = "font-family:" + ligatureFamily + ";"
	)
	for _, c := range []struct {
		name, style, content string
		block                float64
		lines                [][]float64
	}{
		{"kerning over a tag", "", av, 260, [][]float64{{125, 135}}},
		{"kerning over a tag, two words", "", av + ` ` + av, 572, [][]float64{{125, 135, 52, 125, 135}}},
		{"kerning over a tag, min-content", "width:min-content", av + ` ` + av, 260, [][]float64{{125, 135}, {125, 135}}},
		// The opportunity at the soft hyphen is not taken: all of it fits.
		{"kerning over a tag and a soft hyphen", "", `A&shy;<span>V</span>`, 260, [][]float64{{125, 135}}},
		{"kerning over a tag and a soft hyphen, more after it", "", `A&shy;<span>V</span> x`, 428, [][]float64{{125, 135, 168}}},
		{"no kerning of different sizes", "", `A<span style="font-size:100px">V</span>`, 209, [][]float64{{141, 68}}},

		{"ligature over tags", "", `<span>of</span><span>f</span><span>ice</span>`, 520, [][]float64{{315, 0, 205}}},
		{"ligature over a soft hyphen", "", `of&shy;fice`, 520, [][]float64{{520}}},

		// Letters join over a tag also at a bidi level other than 0. The first
		// letter, 103px wide, is the rightmost.
		{"Arabic over tags", kufi, arabic, 345, [][]float64{{123, 119, 103}}},
		{"Arabic over tags, right to left", kufi + "direction:rtl", arabic, 345, [][]float64{{123, 119, 103}}},
		{"Arabic over tags, two lines", kufi + "direction:rtl;width:0", `<span>ع</span><span>ع</span> <span>ع</span>`, 0, [][]float64{{123, 103}, {107}}},

		// Letters do not join over a bidi control that starts or ends an
		// isolate, and do over one of an embedding: HarfBuzz has the text
		// beside an item as its context, with the controls.
		{"Arabic beside an isolate", kufi, `ع<bdi>ع</bdi>`, 214, [][]float64{{107, 107}}},
		{"Arabic on both sides of an isolate", kufi, `ع<bdi>عع</bdi>ع`, 440, [][]float64{{107, 226, 107}}},
		{"Arabic beside a ruby", kufi, `ع<ruby>ع</ruby>`, 214, [][]float64{{107, 107}}},
		// The controls that are characters of the text do not keep Latin letters
		// apart, unless the direction changes. Text of one bidi level is one box.
		{"kerning over an isolate in the text", "", `A&#x2066;V&#x2069; x`, 428, [][]float64{{428}}},
		{"kerning over an isolate in the text, min-content", "width:min-content", `A&#x2066;V&#x2069;`, 260, [][]float64{{260}}},
		{"kerning over a right-to-left isolate in the text", "", `A&#x2067;V&#x2069;A`, 385, [][]float64{{125, 119, 141}}},
		{"kerning over an embedding in the text", "", `A&#x202A;V&#x202C;A`, 385, [][]float64{{385}}},
		{"kerning over two isolates in the text", "", `A&#x2066;&#x2066;V&#x2069;&#x2069;A`, 385, [][]float64{{385}}},
		{"kerning over controls and tags", "", `<span>A&#x2066;</span>V<span>&#x2069;A</span>`, 385, [][]float64{{125, 119, 141}}},
		{"no kerning over an override in the text", "", `A&#x202E;V&#x202C;A`, 417, [][]float64{{141, 135, 141}}},
		{"no kerning over an isolating box", "", `A<bdi>V</bdi>A`, 417, [][]float64{{141, 135, 141}}},
		{"ligature over an isolate in the text", "", `of&#x2066;fice&#x2069; x`, 689, [][]float64{{689}}},
		{"lines beside an isolate in Latin text", breakAll, `A&#x2066;V&#x2069;A`, 0, [][]float64{{141}, {135}, {141}}},
		{"Arabic over an embedding in the text", kufi, `ع&#x202B;ع&#x202C;ع`, 345, [][]float64{{345}}},
		{"Arabic beside an isolate in the text", kufi, `ع&#x2067;ع&#x2069;`, 214, [][]float64{{214}}},
		{"lines beside an isolate in the text", kufi + breakAll, `ع&#x2067;عع&#x2069;ع`, 0, [][]float64{{107}, {103}, {123}, {107}}},
		{"Arabic beside an embedding", kufi, `ع<span style="direction:rtl;unicode-bidi:embed">ع</span>`, 226, [][]float64{{123, 103}}},
		{"Arabic beside an override", kufi, `ع<span style="direction:rtl;unicode-bidi:bidi-override">ع</span>`, 226, [][]float64{{123, 103}}},

		// Only the direction of the embedding counts, and where it changes.
		{"direction without an embedding", "", `A<span style="direction:rtl;unicode-bidi:normal">V</span>`, 260, [][]float64{{125, 135}}},
		{"embedding of the same direction", "", `A<span style="unicode-bidi:embed">V</span>`, 276, [][]float64{{141, 135}}},

		// A line that starts or ends between two characters that are shaped
		// as one has the text there shaped alone, with the text beside it as
		// its context (ShapingLineBreaker::ShapeLine).
		{"lines between kerned characters", "width:200px;word-break:break-all", `AVAV`, 200, [][]float64{{141}, {135}, {141}, {135}}},
		{"lines between joined letters", kufi + breakAll, `ععع`, 0, [][]float64{{103}, {119}, {123}}},
		{"lines between joined letters over tags", kufi + breakAll, arabic, 0, [][]float64{{103}, {119}, {123}}},
		// The space that starts a paragraph is not in Blink's text, so a
		// joiner after it is no part of it.
		{"joiner after a leading space", "", " \u200DAB CD", 592, [][]float64{{592}}},
		{"joiner after a leading space, min-content", "width:min-content", " \u200DAB CD", 272, [][]float64{{272}, {268}}},
		{"joiner after a leading space over a tag", "", "<span> </span>\u200DAB CD", 592, [][]float64{{592}}},
		{"joiner after a leading space over a tag, min-content", "width:min-content", "<span> </span>\u200DAB", 272, [][]float64{{272}}},
		{"joiner after a leading space and a float", "", "<span style=\"float:left\">X</span> \u200DAB CD", 724, [][]float64{{132, 592}}},
		{"joiner after a leading space on a second line", "width:min-content", "X<br> \u200DAB", 272, [][]float64{{132}, {272}}},
		{"joiner after a break opportunity and a space", "", "<wbr> \u200DAB", 272, [][]float64{{272}}},
		{"joiner after a leading space in an isolate", "", "<bdi> \u200DAB</bdi>", 272, [][]float64{{272}}},
		{"joiner after a leading space in ruby", "", "<ruby> \u200DAB<rt></rt></ruby>", 272, [][]float64{{272}}},

		// "daily" is 455 wide without "calendar".
		{"ligature over a space", ligature, `daily calendar`, 130, [][]float64{{130}}},
		{"ligature over a space, two lines", ligature + "width:201px", `daily calendar daily calendar`, 201, [][]float64{{130}, {130}}},
		{"two ligatures over a space", ligature + "width:332px", `daily calendar daily calendar`, 332, [][]float64{{332}}},

		{"characters of no advance on one line", "font-family:" + myanmarFamily, visarga + visarga + visarga, 326, [][]float64{{326}}},

		// The width that a block shrinks to is that of its first line too.
		{"first line of another size", firstLine("font-size:300px"), `A<span>V</span>`, 389, [][]float64{{187, 202}}},
		{"first line of another size, two lines", "width:500px;" + firstLine("font-size:300px"), `A<span>V</span> A<span>V</span>`, 500, [][]float64{{187, 202}, {125, 135}}},
		{"first line of another size, min-content", "width:min-content;" + firstLine("font-size:300px"), `AV AV AV`, 389, [][]float64{{389}, {260}, {260}}},
		// Every line is measured in the first line's style.
		{"first line of another size over a tag, min-content", "width:min-content;" + firstLine("font-size:300px"), `A <span>BCDE</span>`, 785, [][]float64{{211}, {524}}},
		{"first line of another size and a line break", firstLine("font-size:300px"), `A<br>BCDE`, 785, [][]float64{{211}, {524}}},
		{"first line of another size and an indent, min-content", "text-indent:50px;width:min-content;" + firstLine("font-size:300px"), `A BCDE`, 785, [][]float64{{211}, {524}}},
		{"first line of a smaller size over a tag, min-content", "width:min-content;" + firstLine("font-size:100px"), `A <span>BCDE</span>`, 261, [][]float64{{71}, {524}}},
		{"first line of a smaller size and a line break", firstLine("font-size:100px"), `A<br>BCDE`, 261, [][]float64{{71}, {524}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			block, texts := layoutTextBoxes(t, fonts, c.style, c.content)
			checkTextLines(t, block, texts, c.block, c.lines)
		})
	}
}

// TestLineBreaker_AccurateEndPosition: a line that ends before a space keeps the
// kerning of its last letter with the space, unless the end can be seen, for the
// text is aligned to it, or its own element has a background, a border, a shadow
// or a line (NeedsAccurateEndPosition, core/layout/inline/line_breaker.cc:
// 256-269 and :1691-1695 @ feb46ee808abee961e9321277b70b55697d3f8ad). A line
// that starts where the text is not safe to break is shaped again up to where it
// is, which here is past the space that ends the line. The widths are Chrome
// 159's.
func TestLineBreaker_AccurateEndPosition(t *testing.T) {
	fonts := shapeResultFonts(t)
	const content = `A A A`
	inSpan := func(style string) string { return `<span style="` + style + `">` + content + `</span>` }
	kerned := [][]float64{{133}, {144}, {144}}
	accurate := [][]float64{{144}, {144}, {144}}
	for _, c := range []struct {
		name, style, content string
		lines                [][]float64
	}{
		{"start", "", content, kerned},
		{"end", "text-align:end", content, accurate},
		{"center", "text-align:center", content, accurate},
		{"justify", "text-align:justify", content, accurate},
		{"left", "text-align:left", content, kerned},
		{"right", "text-align:right", content, accurate},
		{"left, right to left", "direction:rtl;text-align:left", content, kerned},
		{"right, right to left", "direction:rtl;text-align:right", content, accurate},
		{"start, right to left", "direction:rtl", content, kerned},
		{"match-parent", "text-align:match-parent", content, kerned},
		{"last line centered", "text-align-last:center", content, accurate},
		{"last line at the end", "text-align-last:end", content, accurate},
		{"last line right", "text-align-last:right", content, accurate},
		{"last line left", "text-align-last:left", content, kerned},

		{"background", "", inSpan("background:red"), accurate},
		{"transparent background", "", inSpan("background-color:transparent"), kerned},
		{"border", "", inSpan("border:1px solid"), accurate},
		{"border of no width", "", inSpan("border:0 solid"), kerned},
		{"border image", "", inSpan("border-image:linear-gradient(red,red)"), accurate},
		{"shadow", "", inSpan("box-shadow:0 0 1px red"), accurate},
		{"underline", "", inSpan("text-decoration:underline"), accurate},
		{"underline of the block", "text-decoration:underline", content, accurate},
		{"outline", "", inSpan("outline:1px solid"), kerned},
		{"background of an element around the text's", "", `<span style="background:red"><b style="font-weight:400">` + content + `</b></span>`, kerned},
		{"background of the first line", firstLine("background:red"), content, accurate},

		{"pre-wrap", "white-space:pre-wrap", content, [][]float64{{133, 39}, {144, 39}, {144}}},
		{"pre-wrap, centered", "white-space:pre-wrap;text-align:center", content, [][]float64{{144, 39}, {144, 39}, {144}}},
		{"break-spaces", "white-space:break-spaces", content, [][]float64{{172}, {183}, {144}}},
		{"break-spaces, centered", "white-space:break-spaces;text-align:center", content, [][]float64{{183}, {183}, {144}}},
		{"hyphens", "hyphens:auto", content, [][]float64{{133}, {133}, {144}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			block, texts := layoutTextBoxes(t, fonts, "font-family:"+kernedSpaces+";width:300px;"+c.style, c.content)
			checkTextLines(t, block, texts, 300, c.lines)
		})
	}
}

// TestLineBreaker_JoinedLineEnd: a line that may break at any character ends
// after the letters that fit as the line has them, where the last is joined to
// the next only in the text (ShapingLineBreaker::ShapeLine, platform/fonts/
// shaping/shaping_line_breaker.cc:269-631 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The block is as wide as the first
// four letters are. The widths are Chrome 159's.
func TestLineBreaker_JoinedLineEnd(t *testing.T) {
	fonts := shapeResultFonts(t)
	const naskh = "font-family:" + naskhFamily + ";"
	reference, _ := layoutTextBoxes(t, fonts, naskh, "\uFECB\uFE8E\uFE8B\uFEE0")
	width := fmt.Sprintf("width:%gpx;", reference.Width)
	word := [][]float64{{256}, {93}}
	for _, c := range []struct {
		name, style, content string
		lines                [][]float64
	}{
		{"line-break: anywhere", "line-break:anywhere", "عائلة", word},
		{"line-break: anywhere, right to left", "line-break:anywhere;direction:rtl", "عائلة", word},
		{"word-break: break-all", "word-break:break-all", "عائلة", word},
		{"overflow-wrap: anywhere", "overflow-wrap:anywhere", "عائلة", word},
		{"after a forced break", "line-break:anywhere", "ع<br>عائلة", [][]float64{{121}, {256}, {93}}},
		{"on both sides of a forced break", "line-break:anywhere", "عائ<br>لة", [][]float64{{152}, {124}, {135}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			block, texts := layoutTextBoxes(t, fonts, naskh+width+c.style, c.content)
			checkTextLines(t, block, texts, 256, c.lines)
		})
	}
}

// TestLineBreaker_RetriedLineStart: the second line starts inside the ligature
// of "ffi", so its text is shaped again (ShapingLineBreaker::
// IsStartOfWrappedLine, platform/fonts/shaping/shaping_line_breaker.h:105-107 @
// feb46ee808abee961e9321277b70b55697d3f8ad). It is too high to be between the
// floats, and is broken again below them: a forced break that it ends with is
// not one of the line before it. The numbers are Chrome 159's.
func TestLineBreaker_RetriedLineStart(t *testing.T) {
	fonts := shapeResultFonts(t)
	const floats = `<div style="float:left;width:300px;height:300px"></div>` +
		`<div style="float:left;clear:left;width:780px;height:100px"></div>`
	for _, content := range []string{"mof&shy;fi", "mof&shy;fi<br>", "mof&shy;fi<br>x", "mof&shy;fi\nx"} {
		_, texts := layoutTextBoxes(t, fonts, "width:780px;white-space:pre-wrap", floats+content)
		if len(texts) < 3 {
			t.Fatalf("%q: the text is %q, want 2 lines", content, textsOf(texts))
		}
		for i, want := range []struct{ x, width float64 }{{300, 378}, {678, 62}, {0, 133}} {
			if got := texts[i]; !nearChrome(got.X, want.x) || !nearChrome(got.Width, want.width) {
				t.Errorf("%q: %q is %.2f wide at %.2f, want %v at %v", content, got.Text, got.Width, got.X, want.width, want.x)
			}
		}
		if top := texts[2].Y - texts[0].Y; top != 400 {
			t.Errorf("%q: the second line is %v below the first, want 400", content, top)
		}
	}
}

// TestLineBreaker_LetterSpacing: letter-spaced text has no ligatures, sizes its
// block as wide as its lines are, and has the spacing after its last letter. The
// widths are Chrome 159's.
func TestLineBreaker_LetterSpacing(t *testing.T) {
	fonts := shapeResultFonts(t)
	const (
		wide   = "letter-spacing:30px;"
		narrow = "letter-spacing:-20px;"
	)
	letters := func(spacing float64) [][]float64 {
		return [][]float64{{115 + spacing}, {74 + spacing}, {74 + spacing}, {64 + spacing}, {98 + spacing}, {107 + spacing}}
	}
	for _, c := range []struct {
		name, style, content string
		block                float64
		lines                [][]float64
	}{
		{"ligature", wide, `office`, 712, [][]float64{{712}}},
		{"ligature asked for", wide + "font-variant-ligatures:common-ligatures", `office`, 712, [][]float64{{712}}},
		// An author asks for more than letter-spacing leaves out (FontFeatures::
		// Initialize, platform/fonts/shaping/font_features.cc:52-87 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		{"ligature of font-feature-settings", "font-size:100px;letter-spacing:1px;font-feature-settings:'liga' 1", `office`, 265, [][]float64{{265}}},
		// Letters of a cursive script are not parted, words are.
		{"Arabic", "letter-spacing:10px;font-size:50px;font-family:" + kufiFamily, "سلام عليكم", 266, [][]float64{{266}}},
		{"ligature, word-break: break-all", wide + "width:min-content;word-break:break-all", `office`, 145, letters(30)},
		{"ligature, line-break: anywhere", wide + "width:min-content;line-break:anywhere", `office`, 145, letters(30)},
		{"ligature, overflow-wrap: anywhere", wide + "width:min-content;overflow-wrap:anywhere", `office`, 145, letters(30)},
		{"negative spacing, word-break: break-all", narrow + "width:min-content;word-break:break-all", `office`, 95, letters(-20)},

		// Text of another spacing is shaped apart.
		{"kerning over a tag", "letter-spacing:10px", `A<span>V</span>`, 280, [][]float64{{135, 145}}},
		{"no kerning of different spacing", "", `A<span style="letter-spacing:10px">V</span>`, 286, [][]float64{{141, 145}}},
		{"no kerning of different spacing, both spaced", "letter-spacing:10px", `A<span style="letter-spacing:20px">V</span>`, 306, [][]float64{{151, 155}}},

		{"break opportunity after an isolating box", wide, `<bdi>V</bdi><wbr>A`, 336, [][]float64{{165, 171}}},

		{"soft hyphen before a tag", wide, `AV co&shy;<span>i</span>`, 769, [][]float64{{675, 94}}},
		{"soft hyphen in the text", wide, `ab&shy;cd`, 577, [][]float64{{577}}},
		// The text fits, but not with its last hyphen. The first line's hyphen
		// is a text of its own.
		{"soft hyphen at the end", wide, `ab&shy;cd&shy;`, 577, [][]float64{{296, 62}, {281}}},
		{"soft hyphens before tags", wide, `ab&shy;<span>cd&shy;</span>e`, 714, [][]float64{{296, 281, 137}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			block, texts := layoutTextBoxes(t, fonts, c.style, c.content)
			checkTextLines(t, block, texts, c.block, c.lines)
		})
	}
}

// TestLetterSpacing_GeneratedText: the hyphen and the ellipsis of letter-spaced
// text are not spaced, but have no ligatures either, as the text (HyphenResult::
// Shape, core/layout/inline/hyphen_result.cc:13-24, and LineTruncator::
// SetupEllipsis, line_truncator.cc:109-142 @
// feb46ee808abee961e9321277b70b55697d3f8ad). They are painted as wide as the line
// has them. The width is Chrome 159's; the ligature is 133 wide.
func TestLetterSpacing_GeneratedText(t *testing.T) {
	fonts := notoSerifFonts(t)
	const style = "letter-spacing:30px;width:500px;hyphenate-character:'fi';"
	block, texts := layoutTextBoxes(t, fonts, style, `ab&shy;cd`)
	checkTextLines(t, block, texts, 500, [][]float64{{296, 138}, {281}})
	if hyphen := texts[1]; !nearChrome(hyphen.TextShapeResult.Width, hyphen.Width) {
		t.Errorf("hyphen: painted %.2f wide in a box of %.2f", hyphen.TextShapeResult.Width, hyphen.Width)
	}

	block, texts = layoutTextBoxes(t, fonts, "letter-spacing:30px;width:400px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis", `abcd`)
	ellipsis := texts[len(texts)-1]
	if got, want := text.GetFontFeatures(ellipsis.Style), text.GetFontFeatures(block.Style); !ellipsis.IsEllipsis || !slices.Equal(got, want) {
		t.Errorf("%q: painted with features %v, measured with %v", ellipsis.Text, got, want)
	}
}

// TestFirstLineShapeResults_Boxes: a float, an atomic inline and a positioned
// box on a first line whose text has another font than the block's are placed,
// and have a font of their own, as without one: the line only takes the shape
// results from the first line's items. The numbers are Chrome 159's, where the
// first line is 300px and the block 200px.
func TestFirstLineShapeResults_Boxes(t *testing.T) {
	_, texts := layoutTextBoxes(t, notoSerifFonts(t), "position:relative;width:1400px;"+firstLine("font-size:300px"),
		`A<span>V</span><span style="float:right">X</span><span style="display:inline-block">Y</span><span style="position:absolute">Z</span>A<span>V</span>`)
	want := map[string][][2]float64{ // left edge and width
		"A": {{0, 187}, {514, 187}}, "V": {{187, 202}, {701, 202}},
		"X": {{1268, 132}}, "Y": {{389, 125}}, "Z": {{514, 118}},
	}
	got := map[string][][2]float64{}
	for _, box := range texts {
		got[box.Text] = append(got[box.Text], [2]float64{box.X, box.Width})
	}
	for name, boxes := range want {
		if len(got[name]) != len(boxes) {
			t.Errorf("%s is in %d places, want %d", name, len(got[name]), len(boxes))
			continue
		}
		for i, box := range boxes {
			if !nearChrome(got[name][i][0], box[0]) || !nearChrome(got[name][i][1], box[1]) {
				t.Errorf("%s: left edge and width %.2f, want %v", name, got[name][i], box)
			}
		}
	}
}

// TestLineBreaker_PunctuationIsLatin: text of only Latin letters and general
// punctuation is shaped as Latin text, which decides the glyphs that a font has
// for its language, and other text by its own scripts (InlineNode::
// SegmentScriptRuns, core/layout/inline/inline_node.cc:1246 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The widths are Chrome 159's.
func TestLineBreaker_PunctuationIsLatin(t *testing.T) {
	fonts := shapeResultFonts(t)
	for _, c := range []struct {
		name, style, lang, content string
		width                      float64
	}{
		{"bullet", "", "ja", "•", 68},
		{"bullet", "", "en", "•", 200},
		{"ellipsis", "", "ja", "…", 200},
		{"ellipsis", "", "en", "…", 212},
		{"quotation mark", "", "ja", "“", 95},
		{"dashes", "", "en", "——", 335},
		{"bullet and a Latin Extended letter", "", "ja", "•Œ", 257},
		{"bullet and a Greek letter", "", "ja", "•Ω", 220},
		{"bullet and a Han character", "", "ja", "•试", 268},
		{"reference mark", "", "ja", "※", 200},
		// Only text without bidi takes the shortcut.
		{"bullet, right to left", "direction:rtl;", "ja", "•", 200},
	} {
		t.Run(c.name+" in "+c.lang, func(t *testing.T) {
			block, texts := layoutTextBoxes(t, fonts, c.style+"font-family:"+cjkFamily, `<span lang="`+c.lang+`">`+c.content+`</span>`)
			checkTextLines(t, block, texts, c.width, [][]float64{{c.width}})
		})
	}
}

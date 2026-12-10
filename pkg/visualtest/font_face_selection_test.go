package visualtest

import (
	"fmt"
	"strings"
	"testing"
)

// Which of a family's @font-face rules draws the text is decided by Blink's
// FontSelectionAlgorithm over the faces' FontSelectionCapabilities — width
// first, then slope, then weight (FontFaceCache::FontSelectionQueryResult::
// GetOrCreate, core/css/font_face_cache.cc:227-260;
// FontSelectionAlgorithm::IsBetterMatchForRequest,
// platform/fonts/font_selection_algorithm.cc:137-159 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) — not by declaration order.
//
// Each case declares the family twice, once as Ahem and once as another
// font, and says whether the 40px "X" must be Ahem's square.
func TestRenderHTMLToFileWithBase_FontFaceSelection(t *testing.T) {
	dir := fontFaceFilesDir(t)
	const ahem, other = `src: url(ahem.ttf)`, `src: url(other.ttf)`
	for _, c := range []struct {
		name         string
		first, last  string // descriptors of the two @font-face rules
		style        string // declarations on the <p>
		wantAhem     bool
		bodyStyle    string
		fontShortcut string // replaces the p's `font` shorthand value
		longhands    bool   // the p uses font longhands, not the shorthand
	}{
		// css-fonts/font-stretch-12: semi-condensed takes the narrower face
		// before the normal one is looked at.
		{name: "semi-condensed takes condensed over normal",
			first: ahem + `; font-stretch: condensed`, last: other + `; font-stretch: normal`,
			style: `font-stretch: semi-condensed`, wantAhem: true},
		// css-fonts/font-stretch-13: expanded has no wider face, so the
		// nearest narrower one, normal, is used.
		{name: "expanded takes normal over condensed",
			first: ahem + `; font-stretch: normal`, last: other + `; font-stretch: condensed`,
			style: `font-stretch: expanded`, wantAhem: true},
		{name: "exact width, declared first",
			first: ahem + `; font-stretch: ultra-expanded`, last: other + `; font-stretch: normal`,
			style: `font-stretch: ultra-expanded`, wantAhem: true},
		{name: "no font-stretch is normal",
			first: ahem + `; font-stretch: normal`, last: other + `; font-stretch: ultra-expanded`,
			wantAhem: true},
		{name: "percentage value",
			first: ahem + `; font-stretch: condensed`, last: other + `; font-stretch: normal`,
			style: `font-stretch: 80%`, wantAhem: true},
		{name: "descriptor range contains the request",
			first: ahem + `; font-stretch: 50% 90%`, last: other + `; font-stretch: normal`,
			style: `font-stretch: 80%`, wantAhem: true},
		{name: "descriptor range written backwards",
			first: ahem + `; font-stretch: 90% 50%`, last: other + `; font-stretch: normal`,
			style: `font-stretch: 80%`, wantAhem: true},
		// The p sets its font with longhands: the font shorthand would
		// reset the inherited font-stretch (the case after next).
		{name: "font-stretch is inherited",
			first: ahem + `; font-stretch: condensed`, last: other + `; font-stretch: normal`,
			bodyStyle: `font-stretch: condensed`, longhands: true, wantAhem: true},
		{name: "font shorthand sets font-stretch",
			first: ahem + `; font-stretch: condensed`, last: other + `; font-stretch: normal`,
			fontShortcut: `condensed 40px/1 %s`, wantAhem: true},
		{name: "font shorthand resets font-stretch",
			first: other + `; font-stretch: condensed`, last: ahem + `; font-stretch: normal`,
			bodyStyle: `font-stretch: condensed`, wantAhem: true},
		// Numeric weights are not folded into normal and bold: 400 is the
		// 400 face, not the last declared of 400 and 500.
		{name: "weight 400 takes the 400 face over 500",
			first: ahem + `; font-weight: 400`, last: other + `; font-weight: 500`,
			style: `font-weight: 400`, wantAhem: true},
		{name: "weight 500 takes the 500 face over 400",
			first: ahem + `; font-weight: 500`, last: other + `; font-weight: 400`,
			style: `font-weight: 500`, wantAhem: true},
		{name: "weight 600 takes 700 over 400",
			first: ahem + `; font-weight: 700`, last: other + `; font-weight: 400`,
			style: `font-weight: 600`, wantAhem: true},
		{name: "descriptor weight range contains the request",
			first: ahem + `; font-weight: 300 500`, last: other + `; font-weight: 700`,
			style: `font-weight: 450`, wantAhem: true},
		// Width is compared before weight.
		{name: "width before weight",
			first: ahem + `; font-stretch: condensed; font-weight: 400`, last: other + `; font-stretch: normal; font-weight: 700`,
			style: `font-stretch: condensed; font-weight: 700`, wantAhem: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			family := "Selection" + strings.NewReplacer(" ", "", ",", "", "-", "").Replace(c.name)
			font := `font: 40px/1 ` + family
			switch {
			case c.fontShortcut != "":
				font = `font: ` + fmt.Sprintf(c.fontShortcut, family)
			case c.longhands:
				font = `font-size: 40px; line-height: 1; font-family: ` + family
			}
			page := `<!DOCTYPE html><style>@font-face { font-family: ` + family + `; ` + c.first + ` } ` +
				`@font-face { font-family: ` + family + `; ` + c.last + ` } ` +
				`html, body, p { margin: 0 } body { ` + c.bodyStyle + ` } p { ` + font + `; ` + c.style + ` }</style><p>X</p>`
			if got := isAhemX(renderWithBase(t, dir, 100, 100, page)); got != c.wantAhem {
				t.Errorf("X painted as Ahem's square: %v, want %v", got, c.wantAhem)
			}
		})
	}
}

// Two @font-face rules naming the same file are two faces, each with its
// own unicode-range: FontFace owns its ranges (CSSFontFace::Ranges,
// core/css/css_font_face.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Neither range holds "X", so the family does not serve it and the next
// family does.
func TestRenderHTMLToFileWithBase_FontFaceSameFileOwnUnicodeRange(t *testing.T) {
	dir := fontFaceFilesDir(t)
	page := `<!DOCTYPE html><style>` +
		`@font-face { font-family: SameFileRanges; src: url(ahem.ttf); unicode-range: U+41 } ` +
		`@font-face { font-family: SameFileRanges; src: url(ahem.ttf); unicode-range: U+42 } ` +
		`@font-face { font-family: SameFileRangesNext; src: url(other.ttf) } ` +
		`html, body, p { margin: 0 } p { font: 40px/1 SameFileRanges, SameFileRangesNext }</style><p>X</p>`
	if isAhemX(renderWithBase(t, dir, 100, 100, page)) {
		t.Errorf("X is outside both faces' unicode-range but is painted with their font")
	}
}

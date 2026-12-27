package visualtest

import (
	"image"
	"image/color"
	"reflect"
	"testing"
)

const textFieldStyle = `<!DOCTYPE html><style>
	body { margin: 0 } input { font: 20px Ahem; margin: 0; outline: none }
	input::selection { background: lime; color: blue }
	</style>`

// select() paints the field's ::selection over the text in it, where Chrome
// 159 has it.
func TestTextFieldSelectionPainting(t *testing.T) {
	white, lime, blue := topLayerWhite, topLayerGreen, color.RGBA{0, 0, 255, 255}
	for _, tc := range []struct {
		name, field string
		selected    [2]int // inside the selection's box, over the descender
		beside      [2]int
	}{
		{"text", `<input value=ppp>`, [2]int{10, 6}, [2]int{70, 6}},
		{"right to left", `<input value=ppp style="direction:rtl;width:200px">`, [2]int{150, 6}, [2]int{140, 6}},
		{"tall", `<input value=ppp style="height:80px">`, [2]int{10, 36}, [2]int{10, 20}},
		{"readonly", `<input value=ppp readonly>`, [2]int{10, 6}, [2]int{70, 6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWithBase(t, "", 400, 130, textFieldStyle+tc.field+`<script>document.querySelector("input").select()</script>`)
			assertPixel(t, img, tc.selected[0], tc.selected[1], lime, "background of the selection")
			assertPixel(t, img, tc.selected[0], tc.selected[1]+14, blue, "selected text")
			assertPixel(t, img, tc.beside[0], tc.beside[1], white, "beside the selection")
		})
	}
}

// A field paints no more of its value than there is room for, and of a
// password only marks.
func TestTextFieldValuePainting(t *testing.T) {
	black, white := color.RGBA{0, 0, 0, 255}, topLayerWhite
	img := renderWithBase(t, "", 400, 130, textFieldStyle+`<input size=2 value=xxxxxxxx>`)
	assertPixel(t, img, 10, 10, black, "text")
	assertPixel(t, img, 43, 10, black, "text at the end of the field")
	assertPixel(t, img, 45, 10, white, "padding after the text")
	assertPixel(t, img, 60, 10, white, "outside of the field")

	const password = `<input type=password style="font:20px 'DejaVu Sans'" value=`
	secret := renderWithBase(t, "", 400, 130, textFieldStyle+password+`secret>`)
	other := renderWithBase(t, "", 400, 130, textFieldStyle+password+`WWWWWW>`)
	empty := renderWithBase(t, "", 400, 130, textFieldStyle+password+`"">`)
	if !reflect.DeepEqual(secret, other) {
		t.Error("two passwords of the same length look different")
	}
	if reflect.DeepEqual(secret, empty) {
		t.Error("a password has no marks")
	}
}

// A box-shadow is a look of the author's, which takes a field's flat border
// away (LayoutTheme::IsControlStyled, core/layout/layout_theme.cc:502-507 @
// feb46ee808abee961e9321277b70b55697d3f8ad); `none` is no shadow.
func TestTextFieldBorderWithBoxShadow(t *testing.T) {
	render := func(style string) image.Image {
		return renderWithBase(t, "", 400, 130, textFieldStyle+`<input style="`+style+`">`)
	}
	flat, author := render(""), render("box-shadow:0 0 transparent")
	if !reflect.DeepEqual(render("box-shadow:none"), flat) {
		t.Error("box-shadow: none changes the border")
	}
	if reflect.DeepEqual(author, flat) {
		t.Error("a box-shadow does not change the border")
	}
}

// -webkit-text-security shows a mark for each grapheme cluster of any text,
// as it was before its white space collapsed (LayoutText::SecureText,
// core/layout/layout_text.cc:893-920 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Chrome 159 draws each pair alike.
func TestTextSecurityPainting(t *testing.T) {
	const style = `<!DOCTYPE html><style>
		body { margin: 0; font: 20px/30px DejaVu Sans } .w { width: 100px }
		.m, .c, .q { -webkit-text-security: disc } .c { -webkit-text-security: circle } .q { -webkit-text-security: square }
		.b::before { content: "xy z" } .B::before { content: "••••" }
		.n::before { content: "xy z"; -webkit-text-security: none } .N::before { content: "xy z" }
		.a::after { content: "x" attr(title) } .A::after { content: "•••••" }
		</style>`
	for _, tc := range []struct{ name, masked, shown string }{
		{"child", `<div class=m>ab <b>cd</b> ef</div>`, `<div>•••<b>••</b>•••</div>`},
		{"child without", `<div class=m>ab <b style="-webkit-text-security:none">cd</b> ef</div>`, `<div>•••<b>cd</b>•••</div>`},
		{"circle", `<div class=c>ab c</div>`, `<div>◦◦◦◦</div>`},
		{"square", `<div class=q>ab c</div>`, `<div>■■■■</div>`},
		{"white space", `<div class=m>  ab   cd  </div>`, `<div>•••••••••••</div>`},
		{"white space between blocks", "<div class=m>\n<div>ab</div>\n</div>", `<div><div>••</div></div>`},
		{"white space between inlines", "<div class=m>\n<b>ab</b>\n<b>cd</b>\n</div>", `<div><b>••</b>•<b>••</b>•</div>`},
		{"more white space between inlines", `<div class=m><b>ab</b>  <i>cd</i></div>`, `<div><b>••</b>••<i>••</i></div>`},
		{"white space around a child", "<div class=m>ab\n  cd <span>  ef</span></div>", `<div>••••••••<span>••••</span></div>`},
		{"white space in a flex container", `<div class=m style="display:flex">ab <b>cd</b> </div>`, `<div style="display:flex">•••<b>••</b></div>`},
		{"white space in a table", `<table class=m cellspacing=0 cellpadding=0> <tr> <td> ab </td> <td>cd</td> </tr> </table>`,
			`<table cellspacing=0 cellpadding=0><tr><td>••••</td><td>••</td></tr></table>`},
		{"pre", "<div class=m style='white-space:pre'>a  b\n cd\te</div>", `<div>••••••••••</div>`},
		{"pre-line", "<div class=m style='white-space:pre-line'>a  b\ncd</div>", `<div>•••••••</div>`},
		{"no break between words", `<div class="m w">abc def ghi jkl mno</div>`, `<div class=w>•••••••••••••••••••</div>`},
		{"no break in a word", `<div class="m w">abcdefghijklmnopqrstuv</div>`, `<div class=w>••••••••••••••••••••••</div>`},
		{"br", `<div class=m>ab<br>cd</div>`, `<div>••<br>••</div>`},
		{"justify", `<div class="m w" style="text-align:justify">abc def ghi jkl</div>`, `<div class=w>•••••••••••••••</div>`},
		{"uppercase", `<div class=m style="text-transform:uppercase">straße b</div>`, `<div>•••••••••</div>`},
		{"capitalize", `<div class=m style="text-transform:capitalize">ab cd</div>`, `<div>•••••</div>`},
		{"spacing", `<div class=m style="letter-spacing:3px;word-spacing:9px">ab cd</div>`, `<div style="letter-spacing:3px">•••••</div>`},
		{"clusters", `<div class=m>a&shy;b&nbsp;c&zwnj;d e&#x301;f</div>`, `<div>•••••••••</div>`},
		{"right to left", `<div class=m dir=rtl>אבג de</div>`, `<div dir=rtl>••••••</div>`},
		{"before", `<div class="m b">ab</div>`, `<div class=B>••</div>`},
		{"before without", `<div class="m n">ab</div>`, `<div class=N>••</div>`},
		{"after with an attribute", `<div class="m a" title="pq r">ab</div>`, `<div class=A>••</div>`},
		{"list marker", `<ol class=m style="margin:0"><li>ab</li></ol>`, `<ol style="margin:0;list-style-type:'•••'"><li>••</li></ol>`},
		{"text field", `<div class=m><input value="ab c"></div>`, `<div><input value="••••"></div>`},
		{"button", `<div class=m><button>ab c</button></div>`, `<div><button>••••</button></div>`},
		{"input button", `<div class=m><input type=button value="ab c"></div>`, `<div><input type=button value="••••"></div>`},
		{"textarea", `<div class=m><textarea>ab c</textarea></div>`, `<div><textarea>••••</textarea></div>`},
		{"password in none", `<div style="-webkit-text-security:none"><input type=password value="ab c"></div>`, `<div><input value="••••"></div>`},
		{"password with none", `<input type=password value="ab c" style="-webkit-text-security:none!important">`, `<input value="••••">`},
		{"password with square", `<input type=password value="ab c" style="-webkit-text-security:square">`, `<input value="••••">`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			masked, shown := renderWithBase(t, "", 400, 130, style+tc.masked), renderWithBase(t, "", 400, 130, style+tc.shown)
			if !reflect.DeepEqual(masked, shown) {
				t.Errorf("%s does not look as %s", tc.masked, tc.shown)
			}
		})
	}
}

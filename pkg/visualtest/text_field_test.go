package visualtest

import (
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

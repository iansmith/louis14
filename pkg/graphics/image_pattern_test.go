package graphics

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

	"louis14/pkg/geometry"
)

// testTile is the tile testdata/chrome159/image_pattern.js makes (tilePixel
// there).
func testTile(width, height int, translucent bool) *image.NRGBA {
	tile := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			c := color.NRGBA{R: uint8(37*x + 11*y + 23), G: uint8(91*y + 5*x + 150), B: uint8((x^y)*53 + 77), A: 255}
			if translucent {
				c.A = uint8(60 + 45*x + 30*y)
			}
			tile.SetNRGBA(x, y, c)
		}
	}
	return tile
}

// The pixels a pattern fills a rect of whole pixels with, against the bytes
// getImageData gave in Chrome 159 for the same fill
// (testdata/chrome159/image_pattern.js wrote image_pattern.txt): every
// repetition under a translation, scales up and down, a flip, a rotation
// and a general matrix, over tiles that are opaque and not, one pixel large
// and wider than a span, on a canvas of 260 pixels a row, which Skia shades
// in several spans. On an axis the pattern does not repeat on, the script
// moves the tile to where the rect is. Then tiles one pixel wide and one
// pixel high, which Skia clamps on that axis where the pattern repeats: a
// pattern repeating on both axes is then sampled as one repeating on one.
// Last, rects one row high, of themselves or as the canvas cuts them.
func TestFillRectPattern_Chrome159(t *testing.T) {
	data, err := os.ReadFile("testdata/chrome159/image_pattern.txt")
	if err != nil {
		t.Fatal(err)
	}
	repeatModes := map[string]RepeatMode{
		"repeat": RepeatModeXY, "repeat-x": RepeatModeX, "repeat-y": RepeatModeY, "no-repeat": RepeatModeNone,
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) != 102 {
		t.Fatalf("%d cases, image_pattern.js makes 102", len(lines))
	}
	for _, line := range lines {
		var (
			repetition                string
			tileWidth, tileHeight     int
			translucent               int
			a, b, c, d, e, f          float64
			x, y, width, height       float64
			canvasWidth, canvasHeight int
			pixels                    string
		)
		if _, err := fmt.Sscan(line, &repetition, &tileWidth, &tileHeight, &translucent, &a, &b, &c, &d, &e, &f,
			&x, &y, &width, &height, &canvasWidth, &canvasHeight, &pixels); err != nil {
			t.Fatalf("%.80s: %v", line, err)
		}
		name := line[:strings.LastIndexByte(line, ' ')]
		t.Run(name, func(t *testing.T) {
			want, err := hex.DecodeString(pixels)
			if err != nil || len(want) != 4*canvasWidth*canvasHeight {
				t.Fatalf("%d bytes of pixels: %v", len(want), err)
			}
			repeatMode, ok := repeatModes[repetition]
			if !ok {
				t.Fatalf("repetition %q", repetition)
			}
			dst := image.NewNRGBA(image.Rect(0, 0, canvasWidth, canvasHeight))
			pattern := CreateImagePattern(testTile(tileWidth, tileHeight, translucent != 0), repeatMode)
			FillRectPattern(dst, geometry.NewRectF(x, y, width, height), pattern, geometry.NewAffineTransform(a, b, c, d, e, f))
			differ := 0
			for p := 0; p < len(want); p += 4 {
				g, w := [4]byte(dst.Pix[p:p+4]), [4]byte(want[p:p+4])
				if g == w {
					continue
				}
				if differ++; differ <= 5 {
					t.Errorf("pixel (%d, %d) = %v, Chrome 159 has %v", p/4%canvasWidth, p/4/canvasWidth, g, w)
				}
			}
			if differ > 5 {
				t.Errorf("%d pixels differ", differ)
			}
		})
	}
}

// A partly covered pixel takes the pattern's colour by the area the rect
// covers, as FillRect's does.
func TestFillRectPattern_AreaCoverage(t *testing.T) {
	tile := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	tile.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
	dst := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	FillRectPattern(dst, geometry.NewRectF(0.5, 0, 1.5, 1), CreateImagePattern(tile, RepeatModeXY), geometry.Identity())
	want := image.NewNRGBA(dst.Bounds())
	FillRect(want, geometry.NewRectF(0.5, 0, 1.5, 1), color.NRGBA{R: 200, G: 100, B: 50, A: 255})
	for x := range 3 {
		if got, want := dst.NRGBAAt(x, 0), want.NRGBAAt(x, 0); got != want {
			t.Errorf("pixel %d = %v, a fill with the tile's colour gives %v", x, got, want)
		}
	}
}

// A pattern goes over what the bitmap holds: where the tile is transparent
// the bitmap keeps its pixel.
func TestFillRectPattern_SourceOver(t *testing.T) {
	tile := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	tile.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	dst := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	blue := color.NRGBA{B: 255, A: 255}
	FillRect(dst, geometry.NewRectF(0, 0, 4, 1), blue)
	// Untransformed, every pixel centre is a texel's centre.
	FillRectPattern(dst, geometry.NewRectF(0, 0, 4, 1), CreateImagePattern(tile, RepeatModeNone), geometry.Identity())
	for x, want := range []color.NRGBA{{R: 255, A: 255}, blue, blue, blue} {
		if got := dst.NRGBAAt(x, 0); got != want {
			t.Errorf("pixel %d = %v, want %v", x, got, want)
		}
	}
}

// A pattern without pixels, or under a matrix without an inverse, paints
// nothing, and so does one that does not repeat where its tile is not; a
// rect outside the bitmap is no fill.
func TestFillRectPattern_PaintsNothing(t *testing.T) {
	tile := testTile(4, 3, false)
	whole := geometry.NewRectF(0, 0, 6, 4)
	for _, c := range []struct {
		name        string
		rect        geometry.RectF
		pattern     *ImagePattern
		localMatrix geometry.AffineTransform
	}{
		{"nil image", whole, CreateImagePattern(nil, RepeatModeXY), geometry.Identity()},
		{"empty image", whole, CreateImagePattern(image.NewNRGBA(image.Rect(0, 0, 0, 5)), RepeatModeXY), geometry.Identity()},
		{"singular matrix", whole, CreateImagePattern(tile, RepeatModeXY), geometry.NewAffineTransform(1, 2, 2, 4, 0, 0)},
		{"zero matrix", whole, CreateImagePattern(tile, RepeatModeNone), geometry.NewAffineTransform(0, 0, 0, 0, 0, 0)},
		{"tile outside the rect", whole, CreateImagePattern(tile, RepeatModeNone), geometry.NewAffineTransform(1, 0, 0, 1, 1000.25, -300.5)},
		{"rect outside", geometry.NewRectF(10, 10, 5, 5), CreateImagePattern(tile, RepeatModeXY), geometry.Identity()},
		{"empty rect", geometry.NewRectF(1, 1, 0, 3), CreateImagePattern(tile, RepeatModeXY), geometry.Identity()},
	} {
		dst := image.NewNRGBA(image.Rect(0, 0, 6, 4))
		FillRectPattern(dst, c.rect, c.pattern, c.localMatrix)
		for i, v := range dst.Pix {
			if v != 0 {
				t.Errorf("%s: byte %d of the bitmap is %d, nothing is painted", c.name, i, v)
				break
			}
		}
	}
}

// The tile is a copy: the source's later pixels do not show.
func TestCreateImagePattern_SnapshotsTheSource(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	source.SetNRGBA(0, 0, color.NRGBA{G: 255, A: 255})
	pattern := CreateImagePattern(source, RepeatModeXY)
	source.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	dst := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	FillRectPattern(dst, geometry.NewRectF(0, 0, 2, 1), pattern, geometry.Identity())
	if got, want := dst.NRGBAAt(1, 0), (color.NRGBA{G: 255, A: 255}); got != want {
		t.Errorf("the pattern paints %v, its source held %v when it was made", got, want)
	}
}

// Sources whose colours are not premultiplied give the same tile whatever
// their type: a decoder gives a PNG with a palette as an image.Paletted and
// one of 16 bits a channel as an image.NRGBA64.
func TestCreateImagePattern_SourcesNotPremultiplied(t *testing.T) {
	colours := color.Palette{
		color.NRGBA{R: 1, G: 128, B: 255, A: 128}, color.NRGBA{R: 200, G: 100, B: 50, A: 37},
		color.NRGBA{R: 3, G: 90, B: 201, A: 85}, color.NRGBA{R: 255, G: 254, B: 1, A: 1},
		color.NRGBA{R: 129, G: 2, B: 77, A: 3}, color.NRGBA{R: 5, G: 7, B: 11, A: 127},
	}
	bounds := image.Rect(0, 0, 3, 2)
	plain, paletted, deep := image.NewNRGBA(bounds), image.NewPaletted(bounds, colours), image.NewNRGBA64(bounds)
	for i, c := range colours {
		x, y := i%3, i/3
		plain.Set(x, y, c)
		paletted.SetColorIndex(x, y, uint8(i))
		n := c.(color.NRGBA)
		deep.SetNRGBA64(x, y, color.NRGBA64{R: uint16(n.R) * 0x101, G: uint16(n.G) * 0x101, B: uint16(n.B) * 0x101, A: uint16(n.A) * 0x101})
	}
	want := CreateImagePattern(plain, RepeatModeXY).tile
	for name, source := range map[string]image.Image{"image.Paletted": paletted, "image.NRGBA64": deep} {
		if got := CreateImagePattern(source, RepeatModeXY).tile; !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("the tile of an %s is %x, of an image.NRGBA with the same colours %x", name, got.Pix, want.Pix)
		}
	}
}

// A channel of 16 bits comes to 8 by its high byte, whatever the low one and
// the alpha are, as Chrome 159 reads a PNG of 16 bits a channel
// (pkg/js/testdata/chrome159/canvas_pattern_pixels: rgba16).
func TestCreateImagePattern_SixteenBitsTakesHighByte(t *testing.T) {
	bounds := image.Rect(0, 0, 2, 2)
	plain, deep := image.NewNRGBA(bounds), image.NewNRGBA64(bounds)
	for i, c := range []color.NRGBA64{
		{R: 0xc8c8, G: 0x6400, B: 0x32ff, A: 0x2525}, {R: 0x8000, G: 0x7fff, B: 0x0180, A: 0x0300},
		{R: 0xdeff, G: 0x6f80, B: 0x01ff, A: 0x00ff}, {R: 0x01ff, G: 0x80ff, B: 0xff00, A: 0x8080},
	} {
		x, y := i%2, i/2
		deep.SetNRGBA64(x, y, c)
		plain.SetNRGBA(x, y, color.NRGBA{R: uint8(c.R >> 8), G: uint8(c.G >> 8), B: uint8(c.B >> 8), A: uint8(c.A >> 8)})
	}
	got, want := CreateImagePattern(deep, RepeatModeXY).tile, CreateImagePattern(plain, RepeatModeXY).tile
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Errorf("the tile of an image.NRGBA64 is %x, of an image.NRGBA with its high bytes %x", got.Pix, want.Pix)
	}
}

// A source whose bounds do not start at the origin (a sub-image) is tiled
// from its own corner.
func TestCreateImagePattern_SubImage(t *testing.T) {
	whole := testTile(6, 5, false)
	sub := whole.SubImage(image.Rect(2, 1, 5, 4)).(*image.NRGBA)
	dst := image.NewNRGBA(image.Rect(0, 0, 3, 3))
	FillRectPattern(dst, geometry.NewRectF(0, 0, 3, 3), CreateImagePattern(sub, RepeatModeNone), geometry.Identity())
	for y := range 3 {
		for x := range 3 {
			if got, want := dst.NRGBAAt(x, y), whole.NRGBAAt(x+2, y+1); got != want {
				t.Errorf("pixel (%d, %d) = %v, the sub-image has %v", x, y, got, want)
			}
		}
	}
}

func TestRepeatMode(t *testing.T) {
	for _, c := range []struct {
		mode             RepeatMode
		repeatX, repeatY bool
	}{
		{RepeatModeNone, false, false},
		{RepeatModeX, true, false},
		{RepeatModeY, false, true},
		{RepeatModeXY, true, true},
	} {
		if c.mode.IsRepeatX() != c.repeatX || c.mode.IsRepeatY() != c.repeatY {
			t.Errorf("mode %d repeats on x %v and on y %v, want %v and %v", c.mode, c.mode.IsRepeatX(), c.mode.IsRepeatY(), c.repeatX, c.repeatY)
		}
	}
}

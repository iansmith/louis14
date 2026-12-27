package render

import (
	"errors"
	"image"
	"os"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text"
	"louis14/pkg/text/fontselection"

	"mazarin/textshape"
)

// fullContext is a draw context with a text layout whose provider has no free
// font slot until a font is closed.
type fullContext struct {
	textshape.DrawContext
	layout fullLayout
}

func (c *fullContext) TextLayout() textshape.TextLayout { return &c.layout }

func (c *fullContext) OpenTemporaryFont(family string, variant, size int32) (textshape.FontMetrics, error) {
	return c.layout.OpenTemporaryFont(textshape.OpenFontRequest{Family: family, Variant: variant, Size: size})
}

type fullLayout struct {
	textshape.TextLayout
	closed bool
}

func (l *fullLayout) OpenTemporaryFont(request textshape.OpenFontRequest) (textshape.FontMetrics, error) {
	if !l.closed {
		return textshape.FontMetrics{}, errors.New("no free font slots") // text.fontSlotsExhaustedMessage
	}
	return l.TextLayout.OpenTemporaryFont(request)
}

func (l *fullLayout) CloseTemporaryFont(fontID int32) error {
	l.closed = true
	return l.TextLayout.CloseTemporaryFont(fontID)
}

// A font that is no instance of a variable font takes the slot of the oldest
// instance when the provider has no free one, and is painted.
func TestOpenFontTakesSlotOfInstance(t *testing.T) {
	registry := text.NewFontRegistry()
	const family = "LOU1024-RenderInstances"
	plain, err := registry.RegisterFontFace(css.FontFaceRule{Family: family},
		"../visualtest/testdata/wpt-css3/css-fonts/variations/resources/Inter.var.subset.ttf", os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	request := fontselection.NormalRequest
	request.Weight = fontselection.BoldWeightValue
	bold := text.FontConfig{Registry: registry}.FontPathForFamily(family, request, false, false)
	if bold == plain {
		t.Fatal("test premise: weight 700 has the path of the font at no position")
	}

	r := NewRendererForImage(image.NewRGBA(image.Rect(0, 0, 10, 10)))
	if r.openFont(bold, 20) < 0 {
		t.Fatal("test premise: the instance does not open")
	}
	r.dc = &fullContext{DrawContext: r.dc, layout: fullLayout{TextLayout: r.dc.TextLayout()}}
	if id := r.openFont(plain, 321); id < 0 {
		t.Errorf("the font has ID %d while an instance holds a slot", id)
	}
}

// A font ID that passes to the same font at another size is known by that
// size, also when the new path is a sized one.
func TestRecordFontOfReusedID(t *testing.T) {
	const path = "/instance.ttf"
	sized := fontCacheKey{path: path + "\x1d20\x1d20", size: 20, openedSize: 20}
	if !text.IsSizedFontPath(sized.path) || text.UnsizedFontPath(sized.path) != path {
		t.Fatal("test premise: not a sized path of the font")
	}
	r := NewRendererForImage(image.NewRGBA(image.Rect(0, 0, 10, 10)))
	const id = 5
	r.recordFont(id, fontCacheKey{path: path, size: 16, openedSize: 16})
	r.recordFont(id, sized)
	if got, _ := r.fontKey(id); got != sized {
		t.Errorf("the font ID stands for %+v, want %+v", got, sized)
	}
	// At one size it is one font, and the unsized path stays.
	unsized := fontCacheKey{path: path, size: 20, openedSize: 20}
	r.recordFont(id, unsized)
	r.recordFont(id, sized)
	if got, _ := r.fontKey(id); got != unsized {
		t.Errorf("the font ID stands for %+v, want %+v", got, unsized)
	}
}

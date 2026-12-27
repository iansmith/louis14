package render

import (
	"image"
	"os"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text"
	"louis14/pkg/text/fontselection"

	"mazarin/textshape"
)

// registerVariedFace registers a variable font for family in registry and
// returns its path at no position and at weight 700.
func registerVariedFace(t *testing.T, registry *text.FontRegistry, family string) (plain, bold string) {
	t.Helper()
	plain, err := registry.RegisterFontFace(css.FontFaceRule{Family: family},
		"../visualtest/testdata/wpt-css3/css-fonts/variations/resources/Inter.var.subset.ttf", os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	request := fontselection.NormalRequest
	request.Weight = fontselection.BoldWeightValue
	bold = text.FontConfig{Registry: registry}.FontPathForFamily(family, request, false, false)
	if bold == plain {
		t.Fatal("test premise: weight 700 has the path of the font at no position")
	}
	return plain, bold
}

// A font that is no instance of a variable font takes the slot of the oldest
// instance when the provider has no free one, and is painted.
func TestOpenFontTakesSlotOfInstance(t *testing.T) {
	plain, bold := registerVariedFace(t, text.NewFontRegistry(), "LOU1024-RenderInstances")
	r := NewRendererForImage(image.NewRGBA(image.Rect(0, 0, 10, 10)))
	if r.openFont(bold, 20) < 0 {
		t.Fatal("test premise: the instance does not open")
	}
	// Take the free slots.
	defer r.closeTempFonts()
	family, variant := text.FontPathToFamilyVariant(plain)
	size := int32(1)
	for ; ; size++ {
		metrics, err := r.dc.TextLayout().OpenTemporaryFont(textshape.OpenFontRequest{Family: family, Variant: variant, Size: size})
		if err != nil {
			break
		}
		r.tempFontIDs = append(r.tempFontIDs, metrics.FontID)
	}
	if id := r.openFont(plain, float64(size)); id < 0 {
		t.Errorf("the font has ID %d while an instance holds a slot", id)
	}
}

// An instance opened in a host's own provider is closed there after the
// render, as the other fonts are.
func TestInstanceInOtherProviderIsClosed(t *testing.T) {
	registry := text.NewFontRegistry()
	plain, bold := registerVariedFace(t, registry, "LOU1024-HostProvider")
	defer text.SetTextLayout(text.SharedTextLayout())
	provider := textshape.NewDirectGlyphProvider(os.DevNull)
	r := NewRendererForImageWithProvider(image.NewRGBA(image.Rect(0, 0, 10, 10)), provider)
	if err := registry.ApplyTo(r.dc.TextLayout()); err != nil {
		t.Fatal(err)
	}
	// The providers do not give the instance the same ID.
	family, variant := text.FontPathToFamilyVariant(plain)
	for size := int32(1); size < textshape.MaxFonts; size++ {
		if _, err := provider.OpenFont(textshape.OpenFontRequest{Family: family, Variant: variant, Size: size}); err != nil {
			t.Fatal(err)
		}
	}
	id := r.openFont(bold, 20)
	if id != textshape.MaxFonts-1 {
		t.Fatalf("test premise: the instance has font ID %d", id)
	}
	r.closeTempFonts()
	if provider.Face(id) != nil {
		t.Error("the instance is open after the render")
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

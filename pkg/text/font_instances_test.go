package text

import (
	"errors"
	"os"
	"slices"
	"testing"

	"louis14/pkg/css"

	"mazarin/textshape"
)

// The instances of a variable font take no more than maxOpenFontInstances
// slots of the provider, and one that was closed for another is opened again
// when it is asked for.
func TestFontInstancesOpen(t *testing.T) {
	useOwnFontSlots(t)
	path, varied := registerVariedFace(t, NewFontRegistry(), "LOU1024-Instances", "../../fonts/NotoSerif-VariableFont_wdth,wght.ttf")
	tl := textshape.NewTextLayoutWithProvider(CurrentProvider())
	advance := func(id int32) int32 {
		width, err := tl.MeasureText(textshape.ShapingParams{Text: "00", FontID: id, ItemLength: 2})
		if err != nil {
			t.Fatal(err)
		}
		return int32(width)
	}
	var instances FontInstances
	open := func(wght int) int32 {
		metrics, ok := instances.Open(tl, varied(wght), 100)
		if !ok {
			t.Fatalf("wght %d did not open", wght)
		}
		return metrics.FontID
	}
	if _, ok := instances.Open(tl, path, 100); ok {
		t.Error("the path of a font at no position is opened as an instance")
	}

	light, bold := advance(open(100)), advance(open(900))
	if light == bold {
		t.Fatalf("wght 100 and 900 have one advance, %d", light)
	}
	if first, second := open(100), open(100); first != second {
		t.Errorf("an open instance has font IDs %d and %d", first, second)
	}
	ids := map[int32]bool{}
	for i := range 2 * maxOpenFontInstances {
		ids[open(101+i)] = true
		if n := openFontInstances.Len(); n > maxOpenFontInstances {
			t.Fatalf("%d instances are open, more than %d", n, maxOpenFontInstances)
		}
	}
	if len(ids) > maxOpenFontInstances+1 {
		t.Errorf("%d slots were taken, want at most %d", len(ids), maxOpenFontInstances+1)
	}
	if n := len(instances.opened); n > 2*maxOpenFontInstances {
		t.Errorf("%d handles are kept, want at most %d", n, 2*maxOpenFontInstances)
	}
	if got := advance(open(100)); got != light {
		t.Errorf("wght 100 opened again: advance %d, want %d", got, light)
	}
	if got := advance(open(900)); got != bold {
		t.Errorf("wght 900 opened again: advance %d, want %d", got, bold)
	}

	// Another user of the provider with a layout of its own.
	tl = textshape.NewTextLayoutWithProvider(CurrentProvider())
	if got := advance(open(100)); got != light {
		t.Errorf("wght 100 in another layout: advance %d, want %d", got, light)
	}
}

// variedTestFont is a small font with a wght axis.
const variedTestFont = "../visualtest/testdata/wpt-css3/css-fonts/variations/resources/Inter.var.subset.ttf"

// registerVariedFace registers file, a variable font, for family in fr, and
// returns its path and the function that gives its path at a weight.
func registerVariedFace(t *testing.T, fr *FontRegistry, family, file string) (path string, varied func(wght int) string) {
	t.Helper()
	path = registerTestFace(t, fr, family, file, os.ReadFile)
	axes := typefaceForPath(path).axes
	return path, func(wght int) string {
		return variedFontPath(path, axes, []css.FontVariationAxis{{Tag: "wght", Value: float64(wght)}})
	}
}

// closeFontInstances closes every open instance.
func closeFontInstances() {
	openFontInstancesMu.Lock()
	defer openFontInstancesMu.Unlock()
	for closeOldestFontInstance(getLayout()) {
	}
}

// A font that is no instance of a variable font takes the slot of the oldest
// instance when the provider has no free one.
func TestOpenFontTakesSlotOfInstance(t *testing.T) {
	useOwnFontSlots(t)
	path, varied := registerVariedFace(t, NewFontRegistry(), "LOU1024-FullProvider", variedTestFont)
	if openFont(varied(321), 20).FontID < 0 {
		t.Fatal("test premise: the instance does not open")
	}
	for size := 1; size <= textshape.MaxFonts; size++ {
		if id := openFont(path, float64(size)).FontID; id < 0 {
			t.Errorf("the font has ID %d at size %d while an instance holds a slot", id, size)
		}
	}
	if n := openFontInstances.Len(); n != 0 {
		t.Errorf("%d instances are open, want 0", n)
	}
}

// closeRecorder is a text layout that records the fonts closed through it.
type closeRecorder struct {
	textshape.TextLayout
	closed []int32
}

func (l *closeRecorder) CloseTemporaryFont(fontID int32) error {
	l.closed = append(l.closed, fontID)
	return l.TextLayout.CloseTemporaryFont(fontID)
}

// A layout on a glyph provider of its own (a host's draw context) gets the
// font IDs of that provider, and none of its fonts is closed for an instance
// that is open in CurrentProvider, nor the other way around.
func TestFontInstancesOfOtherProvider(t *testing.T) {
	useOwnFontSlots(t)
	fr := NewFontRegistry()
	path, varied := registerVariedFace(t, fr, "LOU1024-OtherProvider", variedTestFont)
	family, variant := FontPathToFamilyVariant(path)

	provider := textshape.NewDirectGlyphProvider(os.DevNull)
	other := &closeRecorder{TextLayout: textshape.NewTextLayoutWithProvider(provider)}
	if err := fr.ApplyTo(other); err != nil {
		t.Fatal(err)
	}
	// The providers do not give one instance the same ID.
	if _, err := other.OpenTemporaryFont(textshape.OpenFontRequest{Family: family, Variant: variant, Size: 30}); err != nil {
		t.Fatal(err)
	}
	var instances, otherInstances FontInstances
	for i := range maxOpenFontInstances + 6 {
		wght := 101 + i
		if _, ok := instances.Open(getLayout(), varied(wght), 10); !ok {
			t.Fatalf("wght %d did not open", wght)
		}
		metrics, ok := otherInstances.Open(other, varied(wght), 10)
		if !ok {
			t.Fatalf("wght %d did not open in the other provider", wght)
		}
		request := textshape.OpenFontRequest{Family: family, Variant: variant, Size: 10, Variations: fontVariationsOfPath(varied(wght))}
		if want, err := provider.OpenTemporaryFont(request, nil); err != nil || metrics.FontID != want.FontID {
			t.Fatalf("wght %d has font ID %d in the other provider, want %d (%v)", wght, metrics.FontID, want.FontID, err)
		}
	}
	if len(other.closed) > 0 {
		t.Errorf("fonts %v were closed in the other provider", other.closed)
	}
	open := 0
	for id := range int32(textshape.MaxFonts) {
		if CurrentProvider().Face(id) != nil {
			open++
		}
	}
	if open != maxOpenFontInstances {
		t.Errorf("%d instances are open in CurrentProvider, want %d", open, maxOpenFontInstances)
	}

	// The other provider is full: closing an instance does not help there.
	for size := int32(31); ; size++ {
		if _, err := other.OpenTemporaryFont(textshape.OpenFontRequest{Family: family, Variant: variant, Size: size}); err != nil {
			break
		}
	}
	if _, ok := otherInstances.Open(other, varied(800), 10); ok {
		t.Error("an instance opens in a full provider")
	}
	if n := openFontInstances.Len(); n != maxOpenFontInstances {
		t.Errorf("%d instances are open after a font did not open in the other provider, want %d", n, maxOpenFontInstances)
	}
}

// failingLayout is a text layout that opens no font.
type failingLayout struct{ textshape.TextLayout }

func (failingLayout) OpenTemporaryFont(textshape.OpenFontRequest) (textshape.FontMetrics, error) {
	return textshape.FontMetrics{}, errors.New("cannot open the font")
}

// An instance that does not open takes no other's place.
func TestFontInstancesOpenFails(t *testing.T) {
	useOwnFontSlots(t)
	_, varied := registerVariedFace(t, NewFontRegistry(), "LOU1024-FailedInstance", variedTestFont)
	var instances FontInstances
	for i := range maxOpenFontInstances {
		if _, ok := instances.Open(getLayout(), varied(101+i), 10); !ok {
			t.Fatalf("wght %d did not open", 101+i)
		}
	}
	before := slices.Collect(openFontInstances.Values())
	if _, ok := instances.Open(failingLayout{getLayout()}, varied(800), 10); ok {
		t.Fatal("test premise: the instance opens")
	}
	if after := slices.Collect(openFontInstances.Values()); !slices.Equal(after, before) {
		t.Errorf("%d instances are open after one that failed, want %d", len(after), len(before))
	}
}

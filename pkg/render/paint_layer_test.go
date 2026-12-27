package render

import (
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/layout"

	"mazarin/textshape"
)

func styleWithPos(pos string) *css.Style {
	s := css.NewStyle()
	s.Properties["position"] = pos
	return s
}

func styleWithPosZ(pos string, z int) *css.Style {
	s := css.NewStyle()
	s.Properties["position"] = pos
	s.Properties["z-index"] = string(rune('0' + z)) // single digit only
	return s
}

func styleWithOverflow(overflow string) *css.Style {
	s := css.NewStyle()
	s.Properties["overflow"] = overflow
	return s
}

func TestBuildPaintTree_Nil(t *testing.T) {
	layer := BuildPaintTree(nil)
	if layer != nil {
		t.Fatal("expected nil for nil root")
	}
}

func TestBuildPaintTree_AllFlow(t *testing.T) {
	// Root with two non-positioned styled children.
	root := &layout.Box{Style: css.NewStyle()}
	root.Children = []*layout.Box{
		{Style: css.NewStyle(), Parent: root},
		{Style: css.NewStyle(), Parent: root},
	}

	layer := BuildPaintTree(root)
	if len(layer.FlowChildren) != 2 {
		t.Fatalf("expected 2 flow children, got %d", len(layer.FlowChildren))
	}
	if len(layer.NegativeZ) != 0 || len(layer.AutoZero) != 0 || len(layer.PositiveZ) != 0 {
		t.Fatal("expected no z-list children for all-flow tree")
	}
}

func TestBuildPaintTree_PositionedAutoZ(t *testing.T) {
	// Positioned child with z-index:auto escapes to ancestor SC's AutoZero.
	root := &layout.Box{Style: css.NewStyle()}
	child := &layout.Box{
		Style:    styleWithPos("relative"),
		Position: css.PositionRelative,
		Parent:   root,
	}
	root.Children = []*layout.Box{child}

	layer := BuildPaintTree(root)
	if len(layer.FlowChildren) != 0 {
		t.Fatalf("expected 0 flow children, got %d", len(layer.FlowChildren))
	}
	if len(layer.AutoZero) != 1 {
		t.Fatalf("expected 1 AutoZero child, got %d", len(layer.AutoZero))
	}
	if layer.AutoZero[0].Box != child {
		t.Fatal("AutoZero[0] should be the positioned child")
	}
}

func TestBuildPaintTree_StackingContextZIndex(t *testing.T) {
	// Children with explicit z-index create stacking contexts and sort correctly.
	root := &layout.Box{Style: css.NewStyle()}

	negChild := &layout.Box{
		Style:    styleWithPosZ("absolute", 0), // we'll override
		Position: css.PositionAbsolute,
		ZIndex:   -1,
		Parent:   root,
	}
	negChild.Style.Properties["z-index"] = "-1"

	posChild := &layout.Box{
		Style:    styleWithPosZ("relative", 5),
		Position: css.PositionRelative,
		ZIndex:   5,
		Parent:   root,
	}

	zeroChild := &layout.Box{
		Style:    styleWithPosZ("absolute", 0),
		Position: css.PositionAbsolute,
		ZIndex:   0,
		Parent:   root,
	}

	root.Children = []*layout.Box{posChild, negChild, zeroChild}

	layer := BuildPaintTree(root)
	if len(layer.NegativeZ) != 1 {
		t.Fatalf("expected 1 NegativeZ, got %d", len(layer.NegativeZ))
	}
	if len(layer.PositiveZ) != 1 {
		t.Fatalf("expected 1 PositiveZ, got %d", len(layer.PositiveZ))
	}
	if len(layer.AutoZero) != 1 {
		t.Fatalf("expected 1 AutoZero, got %d", len(layer.AutoZero))
	}
	if layer.NegativeZ[0].ZIndex != -1 {
		t.Fatalf("NegativeZ[0].ZIndex = %d, want -1", layer.NegativeZ[0].ZIndex)
	}
	if layer.PositiveZ[0].ZIndex != 5 {
		t.Fatalf("PositiveZ[0].ZIndex = %d, want 5", layer.PositiveZ[0].ZIndex)
	}
}

func TestBuildPaintTree_UnstyedSkipped(t *testing.T) {
	// Unstyled children (line boxes) don't get PaintLayers.
	root := &layout.Box{Style: css.NewStyle()}
	lineBox := &layout.Box{Parent: root} // Style == nil
	styledGrandchild := &layout.Box{Style: css.NewStyle(), Parent: lineBox}
	lineBox.Children = []*layout.Box{styledGrandchild}
	root.Children = []*layout.Box{lineBox}

	layer := BuildPaintTree(root)
	// The styled grandchild should appear as a FlowChild of root's layer
	// (since the line box was skipped).
	if len(layer.FlowChildren) != 1 {
		t.Fatalf("expected 1 flow child (grandchild promoted), got %d", len(layer.FlowChildren))
	}
	if layer.FlowChildren[0].Box != styledGrandchild {
		t.Fatal("FlowChildren[0] should be the styled grandchild")
	}
}

func TestBuildPaintTree_OverflowContainment(t *testing.T) {
	// An overflow clip does not change paint order: a positioned child of an
	// overflow:hidden positioned box joins the stacking context's z-order
	// list after its parent, in tree order, and the clip reaches it through
	// the clip tree (LOU-612).
	root := &layout.Box{Style: css.NewStyle()}
	clipParent := &layout.Box{
		Style:            styleWithOverflow("hidden"),
		OverflowClipAxes: layout.OverflowClipBothAxis, // as layout computes it
		Position:         css.PositionRelative,
		Parent:           root,
	}
	clipParent.Style.Properties["position"] = "relative"
	absChild := &layout.Box{
		Style:    styleWithPos("absolute"),
		Position: css.PositionAbsolute,
		Parent:   clipParent,
	}
	clipParent.Children = []*layout.Box{absChild}
	root.Children = []*layout.Box{clipParent}

	layer := BuildPaintTree(root)
	if len(layer.AutoZero) != 2 {
		t.Fatalf("expected 2 AutoZero (clipParent, absChild), got %d", len(layer.AutoZero))
	}
	if layer.AutoZero[0].Box != clipParent || layer.AutoZero[1].Box != absChild {
		t.Fatal("AutoZero should hold clipParent then absChild")
	}
	if n := len(layer.AutoZero[0].FlowChildren); n != 0 {
		t.Fatalf("clipParent has %d flow children, want 0", n)
	}
}

func TestBuildPaintTree_PositionNormalization(t *testing.T) {
	// Position="" (Go zero value) is normalized to PositionStatic.
	root := &layout.Box{Style: css.NewStyle()}
	child := &layout.Box{Style: css.NewStyle(), Parent: root}
	// child.Position is "" (zero value)
	root.Children = []*layout.Box{child}

	layer := BuildPaintTree(root)
	if layer.Position != css.PositionStatic {
		t.Fatalf("root position = %q, want %q", layer.Position, css.PositionStatic)
	}
	if layer.FlowChildren[0].Position != css.PositionStatic {
		t.Fatalf("child position = %q, want %q", layer.FlowChildren[0].Position, css.PositionStatic)
	}
}

func TestBuildPaintTree_ClipRect(t *testing.T) {
	root := &layout.Box{
		Style:            styleWithOverflow("hidden"),
		OverflowClipAxes: layout.OverflowClipBothAxis, // as layout computes it
		X:                10, Y: 20,
		Width: 100, Height: 80,
		Border: css.BoxEdge{Top: 2, Right: 3, Bottom: 2, Left: 3},
	}

	layer := BuildPaintTree(root)
	if !layer.HasClip {
		t.Fatal("expected HasClip=true")
	}
	wantX, wantY := 13.0, 22.0
	wantW, wantH := 94.0, 76.0
	if layer.ClipRect[0] != wantX || layer.ClipRect[1] != wantY ||
		layer.ClipRect[2] != wantW || layer.ClipRect[3] != wantH {
		t.Fatalf("ClipRect = %v, want [%v %v %v %v]", layer.ClipRect, wantX, wantY, wantW, wantH)
	}
}

// TestFontVariantCaps_EmitsNativeFeatures_RegardlessOfSynthesisGate verifies
// the CSS Fonts 4 §6.6 separation: a font's own small capitals (smcp, c2sc,
// pcap, c2pc, unic, titl) come purely from font-variant-caps, independent of
// font-synthesis-small-caps. Mirrors Blink's CapsFeatureSettingsScopedOverlay
// (platform/fonts/shaping/harfbuzz_shaper.cc:823-857 @
// 5992657f556bcd9d207a4aca187488462f027cab), where the features are those of
// FontDescription::VariantCaps(); synthesis is consulted where the small font
// is selected (OpenTypeCapsSupport::SyntheticSmallCapsAllowed). The font has a
// letter for each of the features, which it alone changes.
func TestFontVariantCaps_EmitsNativeFeatures_RegardlessOfSynthesisGate(t *testing.T) {
	const family, letters = "LOU1313-Fancy", "JKLMNO"
	r, _, _ := recordingRenderer(t)
	useFace(r, css.FontFaceRule{Family: family}, "../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/FontWithFancyFeatures.otf")
	glyphs := func(props map[string]string, features ...textshape.FontFeature) []uint32 {
		props["font-family"] = family
		layer := layerWithStyle(props)
		if len(layer.FontFeatures) != 0 {
			t.Errorf("%v: the features of the font description are %v, want none", props, layer.FontFeatures)
		}
		var ids []uint32
		for _, run := range r.fontOfLayer(layer).Shape(letters, nil, layer.FontSize, features).Runs {
			for _, g := range run.Glyphs {
				ids = append(ids, g.Glyph)
			}
		}
		return ids
	}
	plain := glyphs(map[string]string{})
	for _, tc := range []struct {
		caps         string
		synthAllowed bool
		wantTags     []string
	}{
		{"small-caps", true, []string{"smcp"}},
		{"small-caps", false, []string{"smcp"}}, // synthesis disabled must NOT suppress native smcp
		{"all-small-caps", true, []string{"smcp", "c2sc"}},
		{"all-small-caps", false, []string{"smcp", "c2sc"}},
		{"petite-caps", true, []string{"pcap"}},
		{"all-petite-caps", true, []string{"pcap", "c2pc"}},
		{"unicase", true, []string{"unic"}},
		{"titling-caps", true, []string{"titl"}},
		{"normal", true, nil},
	} {
		props := map[string]string{"font-variant-caps": tc.caps}
		if !tc.synthAllowed {
			props["font-synthesis-small-caps"] = "none"
		}
		var features []textshape.FontFeature
		for _, tag := range tc.wantTags {
			features = append(features, feature(tag, 1))
		}
		got, want := glyphs(props), glyphs(map[string]string{}, features...)
		if !slices.Equal(got, want) {
			t.Errorf("caps=%q synthAllowed=%v: glyphs %v, want those of %v: %v", tc.caps, tc.synthAllowed, got, tc.wantTags, want)
		}
		if changed := !slices.Equal(got, plain); changed != (tc.wantTags != nil) {
			t.Errorf("caps=%q synthAllowed=%v: small capitals: %v, want %v", tc.caps, tc.synthAllowed, changed, tc.wantTags != nil)
		}
	}
}

// TestNewPaintLayer_TextRunPaintsNoBoxDecorations pins that a text-run box
// (box.Text != "") does not pick up the box-shadow or border-image of the
// element whose style it shares. Blink paints box decorations only for box
// fragments — BoxFragmentPainter::PaintBoxDecorationBackgroundWithRectImpl
// (core/paint/box_fragment_painter.cc:1649 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) paints the outset (:1663) and
// inset (:1712, :1717) shadows and the border image; text fragments go
// through TextFragmentPainter, which paints neither. LOU-560 (worklist C11):
// inset-box-shadow-scroll's ref painted #inner's inset shadow behind every
// line of text.
func TestNewPaintLayer_TextRunPaintsNoBoxDecorations(t *testing.T) {
	s := css.NewStyle()
	s.Set("box-shadow", "10px 10px green inset")
	s.Set("border-image-source", "linear-gradient(red, red)")

	elem := newPaintLayer(&layout.Box{Style: s, Width: 100, Height: 50})
	if len(elem.BoxShadows) != 1 || elem.BorderImageGenerated == "" {
		t.Fatalf("element box: got %d shadows, border-image %q; want 1 shadow and a generated border image",
			len(elem.BoxShadows), elem.BorderImageGenerated)
	}

	run := newPaintLayer(&layout.Box{Style: s, Text: "Passes", Width: 40, Height: 16})
	if len(run.BoxShadows) != 0 {
		t.Errorf("text run: got %d box shadows, want 0", len(run.BoxShadows))
	}
	if run.BorderImageSource != nil || run.BorderImageGenerated != "" {
		t.Errorf("text run: got border image (source %v, generated %q), want none",
			run.BorderImageSource, run.BorderImageGenerated)
	}
}

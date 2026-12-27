package css

import "testing"

// hintedStyle computes the style of a tag element with one attribute and no
// author rules.
func hintedStyle(tag, name, value string) *Style {
	return ComputeStyle(newElement(tag, map[string]string{name: value}), nil, 800, 600, nil)
}

// The width and height attributes of <iframe>, <embed> and <object> are, as
// <img>'s, dimension values (HTMLElement::AddHTMLLengthToStyle, core/html/
// html_element.cc:4117 @ feb46ee808abee961e9321277b70b55697d3f8ad, from
// HTMLIFrameElement's, HTMLPlugInElement's and HTMLImageElement's
// CollectStyleForPresentationAttribute). Every expected value was read from
// Chrome 159.
func TestEmbeddedContentAttributeLengths(t *testing.T) {
	for _, tag := range []string{"iframe", "embed", "object"} {
		for _, tc := range []struct{ value, want string }{
			{"100", "100px"},
			{"100abc", "100px"},
			{"100px", "100px"},
			{" 40", "40px"},
			{"1.5", "1.5px"},
			{"50%", "50%"},
			{"0", "0px"},
			{"abc", ""},
			{"", ""},
			{"-5", ""},
			{"+40", ""},
			{".5", ""},
			{"2*", ""},
		} {
			for _, name := range []string{"width", "height"} {
				if got, _ := hintedStyle(tag, name, tc.value).Get(name); got != tc.want {
					t.Errorf("<%s %s=%q>: %s %q, want %q", tag, name, tc.value, name, got, tc.want)
				}
			}
		}
	}
}

// The align attribute of the same elements floats them or aligns them on the
// line (HTMLElement::ApplyAlignmentAttributeToStyle, core/html/
// html_element.cc:1136 @ feb46ee808abee961e9321277b70b55697d3f8ad). Every
// expected value was read from Chrome 159.
func TestEmbeddedContentAlignAttribute(t *testing.T) {
	for _, tag := range []string{"iframe", "embed", "object", "img"} {
		for _, tc := range []struct{ value, float, verticalAlign string }{
			{"left", "left", "top"},
			{"RIGHT", "right", "top"},
			{"top", "", "top"},
			{"middle", "", "-webkit-baseline-middle"},
			{"center", "", "-webkit-baseline-middle"},
			{"Center", "", "-webkit-baseline-middle"},
			{"bottom", "", "baseline"},
			{"texttop", "", "text-top"},
			{"absmiddle", "", "middle"},
			{"abscenter", "", "middle"},
			{"absbottom", "", "bottom"},
			{"baseline", "", ""},
			{"justify", "", ""},
			{"", "", ""},
		} {
			style := hintedStyle(tag, "align", tc.value)
			float, _ := style.Get("float")
			verticalAlign, _ := style.Get("vertical-align")
			margin, _ := style.Get("margin-left")
			if float != tc.float || verticalAlign != tc.verticalAlign || margin != "" {
				t.Errorf("<%s align=%q>: float %q vertical-align %q margin-left %q, want %q %q and no margin",
					tag, tc.value, float, verticalAlign, margin, tc.float, tc.verticalAlign)
			}
		}
	}
}

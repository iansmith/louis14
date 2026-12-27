package css

import (
	"testing"

	"louis14/pkg/html"
)

// The elements html.css's hidden-elements rule names have display: none
// (core/html/resources/html.css:1070-1074 @
// feb46ee808abee961e9321277b70b55697d3f8ad). <noscript> has no box either,
// scripting being on (HTMLNoScriptElement::LayoutObjectIsNeeded,
// core/html/html_no_script_element.cc:43-47 @ same SHA).
func TestHiddenElementsUserAgentStyle(t *testing.T) {
	for _, tag := range []string{"area", "base", "basefont", "datalist", "head", "link", "meta", "noembed", "noframes", "param", "rp", "script", "style", "template", "title", "noscript"} {
		st := ComputeStyle(&html.Node{Type: html.ElementNode, TagName: tag}, nil, 800, 600, nil)
		if got := st.GetDisplay(); got != DisplayNone {
			t.Errorf("<%s> display = %v, want none", tag, got)
		}
	}
}

// The hidden attribute is a presentational hint (HTMLElement::
// CollectStyleForPresentationAttribute, core/html/html_element.cc:419-428 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so any author declaration wins
// over it, and `revert` goes back past it. The wanted values are Chrome 159's.
func TestHiddenAttribute(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		want      DisplayType
	}{
		{"div", `<div id=t hidden>x</div>`, DisplayNone},
		{"span", `<span id=t hidden>x</span>`, DisplayNone},
		{"section", `<section id=t hidden>x</section>`, DisplayNone},
		{"br", `<br id=t hidden>`, DisplayNone},
		{"img", `<img id=t hidden>`, DisplayNone},
		{"input", `<input id=t hidden>`, DisplayNone},
		{"button", `<button id=t hidden>x</button>`, DisplayNone},
		{"table", `<table id=t hidden><tr><td>x</table>`, DisplayNone},
		{"list item", `<ul><li id=t hidden>x</ul>`, DisplayNone},
		{"open dialog", `<dialog id=t open hidden>x</dialog>`, DisplayNone},
		{"custom element", `<x-y id=t hidden>x</x-y>`, DisplayNone},
		{"any other value", `<div id=t hidden=false>x</div>`, DisplayNone},
		{"style attribute", `<div id=t hidden style="display:block">x</div>`, DisplayBlock},
		{"style sheet", `<style>div { display: flex }</style><div id=t hidden>x</div>`, DisplayFlex},
		{"universal selector", `<style>* { display: inline-block }</style><div id=t hidden>x</div>`, DisplayInlineBlock},
		{"revert", `<div id=t hidden style="display:revert">x</div>`, DisplayBlock},
		{"all revert", `<style>#t { all: revert }</style><div id=t hidden>x</div>`, DisplayBlock},
		{"revert through var", `<div id=t hidden style="display:var(--m, revert)">x</div>`, DisplayBlock},
		{"revert-layer through var", `<div id=t hidden style="display:var(--m, revert-layer)">x</div>`, DisplayNone},
		// The custom property reverts itself here, so display is unset.
		{"var of a reverted custom property", `<div id=t hidden style="--d:revert; display:var(--d)">x</div>`, DisplayInline},
		{"revert of a span", `<span id=t hidden style="display:revert">x</span>`, DisplayInline},
		{"revert-layer in a sheet", `<style>#t { display: revert-layer }</style><div id=t hidden>x</div>`, DisplayNone},
		{"revert-layer in the style attribute", `<div id=t hidden style="display:revert-layer">x</div>`, DisplayNone},
		{"SVG element", `<svg id=t hidden></svg>`, DisplayInline},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := styleByID(t, cascadeHTML(t, tc.doc, nil), "t")
			if got := st.GetDisplay(); got != tc.want {
				t.Errorf("display = %v, want %v", got, tc.want)
			}
		})
	}
}

// hidden=until-found hides with content-visibility instead, and leaves the box
// (html_element.cc:420-423 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHiddenUntilFoundAttribute(t *testing.T) {
	for _, value := range []string{"until-found", "UNTIL-Found"} {
		st := styleByID(t, cascadeHTML(t, `<div id=t hidden=`+value+`>x</div>`, nil), "t")
		if cv, _ := st.Get("content-visibility"); cv != "hidden" || st.GetDisplay() != DisplayBlock {
			t.Errorf("hidden=%s: display %v content-visibility %q, want block hidden", value, st.GetDisplay(), cv)
		}
	}
	st := styleByID(t, cascadeHTML(t, `<div id=t hidden=until-found style="content-visibility:visible">x</div>`, nil), "t")
	if cv, _ := st.Get("content-visibility"); cv != "visible" {
		t.Errorf("author content-visibility = %q, want visible", cv)
	}
}

// A hidden <embed> keeps its box, at no size (HTMLEmbedElement::
// CollectStyleForPresentationAttribute, core/html/html_embed_element.cc:81-93 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHiddenEmbedElement(t *testing.T) {
	for _, tc := range []struct {
		name, embed, width, height string
	}{
		{"hidden", `<embed id=t hidden>`, "0px", "0px"},
		{"until-found", `<embed id=t hidden=until-found>`, "0px", "0px"},
		{"over the size attributes", `<embed id=t width=100 height=50 hidden>`, "0px", "0px"},
		{"under the author's size", `<embed id=t hidden style="width:40px;height:30px">`, "40px", "30px"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := styleByID(t, cascadeHTML(t, tc.embed, nil), "t")
			w, _ := st.Get("width")
			h, _ := st.Get("height")
			cv, _ := st.Get("content-visibility")
			if st.GetDisplay() != DisplayInline || w != tc.width || h != tc.height || cv == "hidden" {
				t.Errorf("display %v size %q x %q content-visibility %q, want inline %s x %s and not hidden", st.GetDisplay(), w, h, cv, tc.width, tc.height)
			}
		})
	}
}

// html.css gives a table `text-indent: initial` (:248-254 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so neither it nor its cells take
// their ancestors' indent.
func TestTableTextIndentUserAgentStyle(t *testing.T) {
	const doc = `<div style="text-indent:40px"><table id=t><tr><td id=c>x</table></div>`
	for _, tc := range []struct {
		name, sheet string
		want        float64
	}{
		{"user agent", "", 0},
		{"author inherit", `<style>table { text-indent: inherit }</style>`, 40},
		{"author value", `<style>table { text-indent: 5px }</style>`, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			styles := cascadeHTML(t, tc.sheet+doc, nil)
			for _, id := range []string{"t", "c"} {
				if got, _ := styleByID(t, styles, id).GetTextIndent(); got != tc.want {
					t.Errorf("#%s text-indent = %v, want %v", id, got, tc.want)
				}
			}
		})
	}
}

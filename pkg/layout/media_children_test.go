package layout

import (
	"slices"
	"testing"
)

// A replaced element's box has no child from the document (see
// html.Node.TakesLayoutChildren).
func TestReplacedElementChildrenNotLaidOut(t *testing.T) {
	for _, markup := range []string{
		`<audio controls>fallback text</audio>`,
		`<audio controls><source src="a.ogg">fallback text</audio>`,
		`<audio controls><div style="float:left">floated</div></audio>`,
		`<audio controls><div style="position:absolute">positioned</div></audio>`,
		`<video><source src="a.webm"><track src="a.vtt">fallback text</video>`,
		`<style>video::before { content: "before" }</style><video></video>`,
		`<iframe>fallback text</iframe>`,
	} {
		root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0">`+markup+`</body>`)
		if texts := collectTextBoxes(root, nil); len(texts) != 0 {
			t.Errorf("%s: %d text boxes, first %q", markup, len(texts), texts[0].Text)
		}
	}
}

// An element of another namespace with one of those names is not replaced.
func TestForeignElementNamedVideoKeepsChildren(t *testing.T) {
	root := layoutRootTestHTML(t, `<!DOCTYPE html><body><math><video>text</video></math></body>`)
	if texts := collectTextBoxes(root, nil); len(texts) != 1 {
		t.Errorf("math video: %d text boxes, want 1", len(texts))
	}
}

// A list item with no box takes no part in a reversed list's numbering.
func TestListItemInReplacedElementNotCounted(t *testing.T) {
	root := layoutRootTestHTML(t, `<!DOCTYPE html><ol reversed><li>a</li><video><li>b</li></video></ol>`)
	var texts []string
	for _, box := range collectTextBoxes(root, nil) {
		texts = append(texts, box.Text)
	}
	if want := []string{"1. ", "a"}; !slices.Equal(texts, want) {
		t.Errorf("texts %q, want %q", texts, want)
	}
}

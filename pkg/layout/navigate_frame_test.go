package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/weborigin"
)

const (
	navigatePageURL = "http://a.test/page.html"
	navigateSrcURL  = "http://a.test/src.html"
)

// navigateFrameTest is a page at navigatePageURL of an <iframe id=f> whose src
// is navigateSrcURL, a document with a #src. It has been laid out once. fetched
// are the URLs its frames were loaded from.
type navigateFrameTest struct {
	doc     *html.Document
	owner   *html.Node
	engine  *LayoutEngine
	fetched []string
}

// newNavigateFrameTest returns the test, whose frames find docs, by URL, too:
// HTML, or a PNG when the URL says so.
func newNavigateFrameTest(t *testing.T, docs map[string]string) *navigateFrameTest {
	t.Helper()
	doc, err := html.Parse(`<!doctype html><body><iframe id="f" src="` + navigateSrcURL + `"></iframe>`)
	if err != nil {
		t.Fatal(err)
	}
	doc.Source, doc.BaseDir = html.FrameSource{URL: navigatePageURL}, navigatePageURL
	doc.CommitSecurityOrigin(weborigin.SecurityOrigin{})
	test := &navigateFrameTest{doc: doc, owner: doc.Root.ElementByID("f"), engine: NewLayoutEngine(400, 400)}
	test.engine.SetDocumentFetcher(func(uri string) (string, string, error) {
		test.fetched = append(test.fetched, uri)
		if uri == navigateSrcURL {
			return `<p id="src">`, "", nil
		}
		content, ok := docs[uri]
		if !ok {
			return "", "", fmt.Errorf("no document %q", uri)
		}
		if strings.HasSuffix(uri, ".png") {
			return content, "image/png", nil
		}
		return content, "", nil
	})
	test.engine.Layout(doc)
	return test
}

// navigate navigates the frame to url.
func (test *navigateFrameTest) navigate(t *testing.T, url string) {
	t.Helper()
	if !test.engine.NavigateFrame(test.owner, url) {
		t.Fatalf("the frame did not navigate to %s", url)
	}
}

// expectShown lays the page out, and expects the frame to show the document
// of url with an element of id, or any element if that is "", and the frames
// to have been loaded from fetched so far.
func (test *navigateFrameTest) expectShown(t *testing.T, url, id string, fetched ...string) {
	t.Helper()
	test.engine.Layout(test.doc)
	shown := test.owner.NestedDocument
	if shown == nil {
		t.Fatalf("the frame has no document, want that of %s", url)
	}
	if shown.Source.URL != url {
		t.Errorf("the frame shows %q, want %q", shown.Source.URL, url)
	}
	if id != "" && shown.Root.ElementByID(id) == nil {
		t.Errorf("the document of %s in the frame has no #%s", url, id)
	}
	if CurrentContentDocument(test.owner, test.doc.BaseDir) != shown || AwaitsContentDocument(test.owner, test.doc.BaseDir) {
		t.Errorf("the document of %s the frame shows is not its current one", url)
	}
	if !slices.Equal(test.fetched, fetched) {
		t.Errorf("loaded %q, want %q", test.fetched, fetched)
	}
}

// A document that script navigated a frame to stays in it on later layout
// passes, though the owner's src names another, until the src is set again,
// even to the same value: that navigates the frame there
// (HTMLFrameElementBase::SetLocation,
// core/html/html_frame_element_base.cc:220-224 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestNavigateFrame_StaysUntilSourceIsSet(t *testing.T) {
	const src, to = navigateSrcURL, "http://a.test/to.html"
	test := newNavigateFrameTest(t, map[string]string{to: `<p id="to">`})
	test.expectShown(t, src, "src", src)
	test.navigate(t, to)
	test.expectShown(t, to, "to", src, to)
	test.owner.Attributes["name"] = "n"
	FrameOwnerAttributeSet(test.owner, "name")
	test.expectShown(t, to, "to", src, to)
	test.owner.Attributes["src"] = src
	FrameOwnerAttributeSet(test.owner, "src")
	test.expectShown(t, src, "src", src, to, src)
}

// A frame whose document cannot be fetched shows an error page in Blink, not
// the document it had and not that of its src.
func TestNavigateFrame_FailedFetchLeavesEmptyDocument(t *testing.T) {
	const missing = "http://a.test/missing.html"
	test := newNavigateFrameTest(t, nil)
	test.navigate(t, missing)
	test.expectShown(t, missing, "", navigateSrcURL, missing)
	if test.owner.NestedDocument.Root.ElementByID("src") != nil {
		t.Error("the frame shows the document of its src")
	}
}

// about:blank is an empty document that is not fetched.
func TestNavigateFrame_AboutBlank(t *testing.T) {
	test := newNavigateFrameTest(t, nil)
	test.navigate(t, "about:blank")
	test.expectShown(t, "about:blank", "", navigateSrcURL)
}

// An image is shown in an image document, as one that a src names is.
func TestNavigateFrame_Image(t *testing.T) {
	const image = "http://a.test/image.png"
	test := newNavigateFrameTest(t, map[string]string{image: "bytes"})
	test.navigate(t, image)
	test.expectShown(t, image, "", navigateSrcURL, image)
	if got := test.owner.NestedDocument.MIMEType; got != "image/png" {
		t.Errorf("the document's type is %q", got)
	}
}

// A frame does not navigate to a URL that two of the documents around it have,
// the page's included (NavigationRequest::IsSelfReferentialURL,
// content/browser/renderer_host/navigation_request.cc:9793-9826 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and keeps its document. The src
// of its owner does not load one either. Its own URL, and one that a single
// document around it has, are no hindrance.
func TestNavigateFrame_SelfReferentialURL(t *testing.T) {
	const src, page = navigateSrcURL, navigatePageURL
	test := newNavigateFrameTest(t, map[string]string{
		page: `<p id="page"><iframe id="srcdoc" srcdoc="<p>"></iframe><iframe id="self" src="` + page + `"></iframe>`,
	})
	test.navigate(t, src)
	test.navigate(t, page)
	test.expectShown(t, page, "page", src, src, page)
	inner := test.owner.NestedDocument.Root.ElementByID("srcdoc")
	before := inner.NestedDocument
	if before == nil {
		t.Fatal("the inner frame has no document")
	}
	if test.engine.NavigateFrame(inner, page) || inner.NestedDocument != before {
		t.Error("the inner frame navigated to the URL of both documents around it")
	}
}

package layout

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"louis14/pkg/html"
	"louis14/pkg/images"
	urlpkg "louis14/pkg/url"
)

// A frame whose response is an image holds an ImageDocument
// (ImageDocument::CreateDocumentStructure, core/html/image_document.cc:252-338
// @ feb46ee808abee961e9321277b70b55697d3f8ad). The expected trees, titles,
// sizes and modes are Chrome 159's for the same frames.

// frameWith lays out a page with one 120x110 frame whose src is uri, which the
// document fetcher answers with content of type mimeType. The image fetcher
// serves nothing: the image of an ImageDocument comes from that response. It
// also returns the URLs the image fetcher was asked for.
func frameWith(t *testing.T, uri, mimeType string, content []byte) (*html.Document, []*Box, []string) {
	t.Helper()
	engine := NewLayoutEngine(400, 400)
	engine.SetDocumentFetcher(func(got string) (string, string, error) {
		if got != uri {
			return "", "", fmt.Errorf("no document %q", got)
		}
		return string(content), mimeType, nil
	})
	var requested []string
	engine.SetImageFetcher(images.BytesFetcher(func(got string) ([]byte, error) {
		requested = append(requested, got)
		return nil, fmt.Errorf("no image %q", got)
	}))
	doc, err := html.Parse(`<!doctype html><body><iframe width="120" height="110" style="border:0" src="` + uri + `"></iframe></body>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	boxes := engine.Layout(doc)
	owner := findDOMElement(doc.Root, byTag("iframe"))
	if owner == nil || owner.NestedDocument == nil {
		t.Fatal("no content document")
	}
	return owner.NestedDocument, boxes, requested
}

// takeImgSrc removes and returns the src of the <img> under root, which is
// checked as the URL it completes to and not as written.
func takeImgSrc(t *testing.T, root *html.Node) string {
	t.Helper()
	img := findDOMElement(root, byTag("img"))
	if img == nil {
		t.Fatalf("no img in %s", root.SerializeOuter())
	}
	src, _ := img.GetAttribute("src")
	delete(img.Attributes, "src")
	return src
}

func imageDocumentMarkup(title string) string {
	if title != "" {
		title = "<title>" + title + "</title>"
	}
	return `<html style="height: 100%;">` +
		`<head><meta content="width=device-width, minimum-scale=0.1" name="viewport">` + title + `</head>` +
		`<body style="margin: 0px; height: 100%;">` +
		`<img style="display: block;-webkit-user-select: none;">` +
		`</body></html>`
}

func documentElementOf(doc *html.Document) *html.Node {
	for _, c := range doc.Root.Children {
		if c.Type == html.ElementNode {
			return c
		}
	}
	return nil
}

func checkBox(t *testing.T, boxes []*Box, tag string, width, height float64) {
	t.Helper()
	for _, b := range boxes {
		if found := findBox(b, byTag(tag)); found != nil {
			if found.Width != width || found.Height != height {
				t.Errorf("%s box is %vx%v, want %vx%v", tag, found.Width, found.Height, width, height)
			}
			return
		}
	}
	t.Errorf("no %s box", tag)
}

// runNonce keeps the URLs of one run apart: the image cache is process-global.
func runNonce() string { return strconv.FormatInt(time.Now().UnixNano(), 36) }

func TestImageDocument_Structure(t *testing.T) {
	picture := image.NewPaletted(image.Rect(0, 0, 30, 20), color.Palette{color.White, color.Black})
	var jpegData, gifData bytes.Buffer
	if err := jpeg.Encode(&jpegData, picture, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&gifData, picture, nil); err != nil {
		t.Fatal(err)
	}
	// A 1x1 lossless WebP.
	webpData, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	nonce := runNonce()

	tests := []struct {
		name          string
		file          string
		mimeType      string
		data          []byte
		width, height float64
		title         string
	}{
		{"png", "p.png", "image/png", fakeImagePNG(30, 20), 30, 20, "p.png (30×20)"},
		{"jpeg", "j.jpg", "image/jpeg", jpegData.Bytes(), 30, 20, "j.jpg (30×20)"},
		{"gif", "g.gif", "image/gif", gifData.Bytes(), 30, 20, "g.gif (30×20)"},
		// louis14 has no WebP decoder, so the document's image is broken
		// and gives no title and no size to check. Chrome 159 sizes it 1x1
		// and titles the document "w.webp (1×1)".
		{"webp", "w.webp", "image/webp", webpData, 0, 0, ""},
		{"typeCaseAndParameters", "c.png", "IMAGE/PNG; q=1", fakeImagePNG(30, 20), 30, 20, "c.png (30×20)"},
		{"queryAndFragment", "q.png?v=1#f", "image/png", fakeImagePNG(30, 20), 30, 20, "q.png (30×20)"},
		// The title decodes the last path component once.
		{"escapedName", "My%2520Pic%20(1).png", "image/png", fakeImagePNG(30, 20), 30, 20, "My%20Pic (1).png (30×20)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := tc.name + "-" + nonce
			uri := dir + "/" + tc.file
			doc, boxes, _ := frameWith(t, uri, tc.mimeType, tc.data)
			root := documentElementOf(doc)
			if root == nil {
				t.Fatal("no document element")
			}
			src := takeImgSrc(t, root)
			if got := urlpkg.CompleteURL(src, doc.BaseDir); got != uri {
				t.Errorf("img src %q completes to %q, want %q", src, got, uri)
			}
			if got, want := root.SerializeOuter(), imageDocumentMarkup(tc.title); got != want {
				t.Errorf("document is\n%s\nwant\n%s", got, want)
			}
			if !doc.InNoQuirksMode() {
				t.Error("not in no-quirks mode")
			}
			if want := strings.ToLower(strings.Split(tc.mimeType, ";")[0]); doc.MIMEType != want {
				t.Errorf("MIMEType = %q, want %q", doc.MIMEType, want)
			}
			if tc.width != 0 {
				checkBox(t, boxes, "img", tc.width, tc.height)
			}
		})
	}
}

// The size in the title and the img's box are the image as its EXIF
// orientation presents it: the file is stored 100x50.
func TestImageDocument_Orientation(t *testing.T) {
	data, err := os.ReadFile("../visualtest/testdata/wpt-css3/css-images/image-orientation/support/exif-orientation-6-ru.jpg")
	if err != nil {
		t.Fatal(err)
	}
	doc, boxes, _ := frameWith(t, "exif-"+runNonce()+"/o.jpg", "image/jpeg", data)
	title := findDOMElement(doc.Root, byTag("title"))
	if title == nil {
		t.Fatal("no title")
	}
	if got, want := title.SerializeOuter(), "<title>o.jpg (50×100)</title>"; got != want {
		t.Errorf("title is %s, want %s", got, want)
	}
	checkBox(t, boxes, "img", 50, 100)
}

// Bytes no decoder reads make the same document without a title; no bytes at
// all make a document with no element (ImageDocumentParser::AppendBytes and
// ::Finish, image_document.cc:140-205 @ feb46ee8).
func TestImageDocument_NoImage(t *testing.T) {
	t.Run("undecodable", func(t *testing.T) {
		doc, _, _ := frameWith(t, "bad-"+runNonce()+"/b.jpg", "image/jpeg", []byte("not an image"))
		root := documentElementOf(doc)
		if root == nil {
			t.Fatal("no document element")
		}
		takeImgSrc(t, root)
		if got, want := root.SerializeOuter(), imageDocumentMarkup(""); got != want {
			t.Errorf("document is\n%s\nwant\n%s", got, want)
		}
	})
	t.Run("empty", func(t *testing.T) {
		doc, _, _ := frameWith(t, "empty-"+runNonce()+"/e.jpg", "image/jpeg", nil)
		if root := documentElementOf(doc); root != nil {
			t.Errorf("document element is %s, want none", root.SerializeOuter())
		}
	})
}

// The image of an ImageDocument is the response its frame received
// (HTMLImageElement::StartLoadingImageDocument, core/html/
// html_image_element.cc:1189-1198 @ feb46ee8): it is not requested again.
func TestImageDocument_NotFetchedAgain(t *testing.T) {
	uri := "http://images.test/" + runNonce() + "/p.png"
	_, _, requested := frameWith(t, uri, "image/png", fakeImagePNG(30, 20))
	if len(requested) != 0 {
		t.Errorf("image requests = %q, want none", requested)
	}
}

// Only a response of a supported image type makes an ImageDocument: the type
// decides, not the URL (DocumentInit::ComputeDocumentType,
// core/dom/document_init.cc @ feb46ee8).
func TestImageDocument_OtherTypes(t *testing.T) {
	for _, tc := range []struct {
		name, file, mimeType, content, documentElement string
	}{
		{"svg", "s.svg", "image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`, "svg"},
		{"html", "h.png", "text/html", `<p>page`, "html"},
		{"text", "t.png", "text/plain", `plain`, "html"},
		{"unknown", "u.png", "", `<p>page`, "html"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, _, _ := frameWith(t, tc.file, tc.mimeType, []byte(tc.content))
			root := documentElementOf(doc)
			if root == nil || root.TagName != tc.documentElement {
				t.Fatalf("document element = %v, want %s", root, tc.documentElement)
			}
			if findDOMElement(root, byTag("meta")) != nil || findDOMElement(root, byTag("img")) != nil {
				t.Errorf("built an image document: %s", root.SerializeOuter())
			}
		})
	}
}

// A response that fails makes no document, and an <object> of an image is a
// replaced box, not a frame (HTMLPlugInElement::GetObjectContentType,
// core/html/html_plugin_element.cc @ feb46ee8).
func TestImageDocument_NoFrame(t *testing.T) {
	engine := NewLayoutEngine(400, 400)
	var documents []string
	engine.SetDocumentFetcher(func(uri string) (string, string, error) {
		documents = append(documents, uri)
		return "", "", fmt.Errorf("404 %q", uri)
	})
	nonce := runNonce()
	objectURI := "object-" + nonce + "/o.png"
	engine.SetImageFetcher(images.BytesFetcher(func(uri string) ([]byte, error) {
		return fakeImagePNG(30, 20), nil
	}))
	doc, err := html.Parse(`<!doctype html><body><iframe src="missing.png"></iframe><object data="` + objectURI + `"></object></body>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	boxes := engine.Layout(doc)
	checkBox(t, boxes, "object", 30, 20)
	if owner := findDOMElement(doc.Root, byTag("iframe")); owner.NestedDocument != nil {
		t.Error("iframe: a failed response made a document")
	}
	if owner := findDOMElement(doc.Root, byTag("object")); owner.NestedDocument != nil {
		t.Error("object: an image made a document")
	}
	if slices.Contains(documents, objectURI) {
		t.Errorf("object: the image was fetched as a document: %q", documents)
	}
}

package html

import (
	"strings"
	"testing"
)

// elementShape renders n's subtree as tag[children…], leaving out
// whitespace-only text: where the tree builder puts inter-element
// whitespace is not what these tests are about.
func elementShape(n *Node) string {
	var b strings.Builder
	switch n.Type {
	case TextNode:
		return `"` + strings.TrimSpace(n.Text) + `"`
	default:
		b.WriteString(n.TagName)
	}
	var kids []string
	for _, c := range n.Children {
		if c.Type == TextNode && strings.TrimSpace(c.Text) == "" {
			continue
		}
		kids = append(kids, elementShape(c))
	}
	if len(kids) > 0 {
		b.WriteString("[" + strings.Join(kids, " ") + "]")
	}
	return b.String()
}

// Every HTML document is html > head, body: the tree builder implies
// whichever of the three the markup leaves out, at the latest at end of
// file. The expected trees are Chrome 157's (--dump-dom).
//
// Not here: non-whitespace text in a head opened by a <head> tag, which
// Chrome moves to an implied body in an HTML document
// (<head><title>x</title>Hello) and leaves in the head of an XML one. The
// parser cannot tell the two apart yet, and keeps that text in the head
// (LOU-1088). Text in an implied head does close it.
func TestHTMLTreeBuilder_ImpliedHtmlHeadBody(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		// End of file in each of the early insertion modes.
		{"empty string", ``, `document[html[head body]]`},
		{"only a comment", `<!-- c -->`, `document[html[head body]]`},
		{"only a doctype", `<!doctype html>`, `document[html[head body]]`},
		{"html, then EOF", `<html></html>`, `document[html[head body]]`},
		{"head, then EOF", `<head></head>`, `document[html[head body]]`},
		{"title, then EOF", `<title>x</title>`, `document[html[head[title["x"]] body]]`},
		{"explicit html and head content only",
			"<!doctype html>\n<html class=a>\n<title>x</title>\n<link rel=help href=x>\n<style>body{}</style>\n<script>var a</script>\n",
			`document[html[head[title["x"] link style["body{}"]] body]]`},
		{"head content only, no html tag", "<!doctype html>\n<style>body{}</style>\n", `document[html[head[style["body{}"]] body]]`},
		{"explicit head, then EOF", `<!doctype html><html><head><title>x</title></head></html>`, `document[html[head[title["x"]] body]]`},

		// A token that is not head content implies what is missing before it.
		{"body content first", `<!doctype html><p>x`, `document[html[head body[p["x"]]]]`},
		{"body content after html", `<!doctype html><html><p>x`, `document[html[head body[p["x"]]]]`},
		{"body tag after html", `<!doctype html><html><body><p>x`, `document[html[head body[p["x"]]]]`},
		{"head content, then body content", `<!doctype html><meta charset=utf-8><div>x</div>`, `document[html[head[meta] body[div["x"]]]]`},
		{"text after head content, no head tag", "<!doctype html>\n<title>x</title>\n<link rel=help href=x>\nHello <b>b</b>", `document[html[head[title["x"] link] body["Hello" b["b"]]]]`},
		{"text after a style, no head tag", `<!doctype html><style>a{}</style>Hello`, `document[html[head[style["a{}"]] body["Hello"]]]`},
		{"body tag in head", `<!doctype html><head><title>x</title><body class=b>y`, `document[html[head[title["x"]] body["y"]]]`},
		{"body content in head", `<!doctype html><html><head><title>x</title><div>d</div><style>a{}</style>`,
			`document[html[head[title["x"]] body[div["d"] style["a{}"]]]]`},

		// Head content after the head goes back into it.
		{"head content after head", `<!doctype html><html><head></head><style>a{}</style><p>x`, `document[html[head[style["a{}"]] body[p["x"]]]]`},
		{"several after head", `<!doctype html><html><head><title>x</title></head><link rel=help href=x><meta name=a><body>y`,
			`document[html[head[title["x"] link meta] body["y"]]]`},
		{"data script before head", `<!doctype html><html><script type="text/plain">d</script>`, `document[html[head[script["d"]] body]]`},

		// A second html, head or body start tag makes no element.
		{"html tag after head content", `<!doctype html><title>x</title><html lang=en><head><meta charset=utf-8></head><body>y`,
			`document[html[head[title["x"] meta] body["y"]]]`},
		{"second head", `<!doctype html><html><head></head><head><title>t</title></head><body>`, `document[html[head[title["t"]] body]]`},
		{"html, head and body tags in body", `<!doctype html><body><p>x</p><html lang=fr><head><body id=i>z`, `document[html[head body[p["x"] "z"]]]`},
		{"head content after body", `<!doctype html><body>a</body><style>b{}</style>c`, `document[html[head body["a" style["b{}"] "c"]]]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			if got := elementShape(doc.Root); got != tt.want {
				t.Errorf("tree\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

// A repeated html or body start tag adds the attributes the element does
// not have yet. Chrome 157: <html lang="fr">, <body id="i">.
func TestHTMLTreeBuilder_RepeatedHtmlAndBodyTagsMergeAttributes(t *testing.T) {
	doc, err := Parse(`<!doctype html><html lang=en><body class=a><p>x</p><html lang=fr dir=rtl><body class=b id=i>z`)
	if err != nil {
		t.Fatal(err)
	}
	html := doc.Root.Children[len(doc.Root.Children)-1]
	if html.Attributes["lang"] != "en" || html.Attributes["dir"] != "rtl" {
		t.Errorf("html attributes %v, want lang=en dir=rtl", html.Attributes)
	}
	body := html.Children[len(html.Children)-1]
	if body.TagName != "body" || body.Attributes["class"] != "a" || body.Attributes["id"] != "i" {
		t.Errorf("%s attributes %v, want body class=a id=i", body.TagName, body.Attributes)
	}
}

// An SVG document is XML: nothing is implied.
func TestHTMLTreeBuilder_XMLDocumentImpliesNothing(t *testing.T) {
	doc, err := ParseSVGDocument(`<svg xmlns="http://www.w3.org/2000/svg"><title>t</title></svg>`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := elementShape(doc.Root), `document[svg[title["t"]]]`; got != want {
		t.Errorf("tree %s, want %s", got, want)
	}
}

// A fragment has no html, head or body of its own.
func TestHTMLTreeBuilder_FragmentImpliesNothing(t *testing.T) {
	for _, src := range []string{``, `<title>x</title>`, `<p>x</p>`} {
		nodes, err := ParseFragment(src)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range nodes {
			if n.Type == ElementNode && (n.TagName == "html" || n.TagName == "head" || n.TagName == "body") {
				t.Errorf("fragment %q has a <%s>", src, n.TagName)
			}
		}
	}
}

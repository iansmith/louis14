package js

import (
	"strings"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// Traversal property methods on elementAccessor

// firstChild returns node's first child, nil when it has none.
func firstChild(node *html.Node) *html.Node {
	if len(node.Children) == 0 {
		return nil
	}
	return node.Children[0]
}

func (e *elementAccessor) firstChild() goja.Value {
	if first := firstChild(e.node); first != nil {
		return e.ctx.elementProxy(first)
	}
	return goja.Null()
}

func (e *elementAccessor) lastChild() goja.Value {
	if len(e.node.Children) == 0 {
		return goja.Null()
	}
	return e.ctx.elementProxy(e.node.Children[len(e.node.Children)-1])
}

func (e *elementAccessor) firstElementChild() goja.Value {
	for _, child := range e.node.Children {
		if child.Type == html.ElementNode {
			return e.ctx.elementProxy(child)
		}
	}
	return goja.Null()
}

func (e *elementAccessor) lastElementChild() goja.Value {
	for i := len(e.node.Children) - 1; i >= 0; i-- {
		if e.node.Children[i].Type == html.ElementNode {
			return e.ctx.elementProxy(e.node.Children[i])
		}
	}
	return goja.Null()
}

// nextSibling returns node's next sibling, nil for a last child or a node
// without a parent.
func nextSibling(node *html.Node) *html.Node {
	// IndexInParent is -1 without a parent.
	if i := node.IndexInParent() + 1; i > 0 && i < len(node.Parent.Children) {
		return node.Parent.Children[i]
	}
	return nil
}

func (e *elementAccessor) nextSibling() goja.Value {
	if next := nextSibling(e.node); next != nil {
		return e.ctx.elementProxy(next)
	}
	return goja.Null()
}

func (e *elementAccessor) previousSibling() goja.Value {
	if e.node.Parent == nil {
		return goja.Null()
	}
	idx := e.node.IndexInParent()
	if idx <= 0 {
		return goja.Null()
	}
	return e.ctx.elementProxy(e.node.Parent.Children[idx-1])
}

func (e *elementAccessor) nextElementSibling() goja.Value {
	if e.node.Parent == nil {
		return goja.Null()
	}
	idx := e.node.IndexInParent()
	if idx < 0 {
		return goja.Null()
	}
	for i := idx + 1; i < len(e.node.Parent.Children); i++ {
		if e.node.Parent.Children[i].Type == html.ElementNode {
			return e.ctx.elementProxy(e.node.Parent.Children[i])
		}
	}
	return goja.Null()
}

func (e *elementAccessor) previousElementSibling() goja.Value {
	if e.node.Parent == nil {
		return goja.Null()
	}
	idx := e.node.IndexInParent()
	if idx < 0 {
		return goja.Null()
	}
	for i := idx - 1; i >= 0; i-- {
		if e.node.Parent.Children[i].Type == html.ElementNode {
			return e.ctx.elementProxy(e.node.Parent.Children[i])
		}
	}
	return goja.Null()
}

// documentElement returns the element child of document, a Document node,
// or nil: an <html>, or whatever element an XML document has
// (Document::documentElement).
func documentElement(document *html.Node) *html.Node {
	for _, child := range document.Children {
		if child.Type == html.ElementNode {
			return child
		}
	}
	return nil
}

// registerDocumentProperties adds document.body, document.head,
// document.documentElement, document.scrollingElement, document.dir and
// document.compatMode.
func registerDocumentProperties(ctx *domContext, docObj *goja.Object, doc *html.Document) {
	// Define getter-like properties by setting them as values that are
	// looked up dynamically. Since goja doesn't support defineProperty on
	// plain objects easily, we use functions that the docObj.Set will call.
	// However, document.body etc. are properties, not functions.
	// We use the Go-side to set them when accessed.

	// Find <head> or <body> among the root's children, then the document
	// element's.
	findElement := func(tag string) *html.Node {
		for _, child := range doc.Root.Children {
			if child.Type == html.ElementNode && child.TagName == tag {
				return child
			}
		}
		if htmlNode := documentElement(doc.Root); htmlNode != nil {
			for _, child := range htmlNode.Children {
				if child.Type == html.ElementNode && child.TagName == tag {
					return child
				}
			}
		}
		return nil
	}

	// We need to use defineProperty for getter behavior.
	// For simplicity, we'll set them as functions that return values,
	// but since spec says they're properties, let's use goja's
	// Object.DefineAccessorProperty if available.
	// Actually, for a plain Object we can just use a proxy approach.
	// Let's use a simpler approach: set the values lazily.

	// Use goja's defineProperty via JS
	ctx.vm.RunString(`
		Object.defineProperty = Object.defineProperty || function(obj, prop, desc) {
			if (desc.get) obj[prop] = desc.get();
		};
	`)

	// Set document.documentElement, and document.scrollingElement — the
	// document element (Document::ScrollingElementNoLayout,
	// dom/document.cc:2051-2066 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
	// not ported: quirks mode's, the body.
	htmlNode := documentElement(doc.Root)
	if htmlNode != nil {
		docObj.Set("documentElement", ctx.elementProxy(htmlNode))
		docObj.Set("scrollingElement", ctx.elementProxy(htmlNode))
	} else {
		docObj.Set("documentElement", goja.Null())
		docObj.Set("scrollingElement", goja.Null())
	}

	// Set document.head
	headNode := findElement("head")
	if headNode != nil {
		docObj.Set("head", ctx.elementProxy(headNode))
	} else {
		docObj.Set("head", goja.Null())
	}

	// document.compatMode is read-only: Document::compatMode (core/dom/
	// document.cc:1231-1233 @ feb46ee808abee961e9321277b70b55697d3f8ad,
	// :1218-1220 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	compatMode := ctx.vm.ToValue(func(goja.FunctionCall) goja.Value {
		if doc.InQuirksMode() {
			return ctx.vm.ToValue("BackCompat")
		}
		return ctx.vm.ToValue("CSS1Compat")
	})
	_ = docObj.DefineAccessorProperty("compatMode", compatMode, nil, goja.FLAG_TRUE, goja.FLAG_TRUE)

	// Set document.dir accessor: reflects to the documentElement's
	// `dir` attribute. Per HTML §3.2.6 "Document.dir IDL attribute", the
	// getter returns the documentElement's dir if {ltr,rtl,auto},
	// otherwise the empty string; the setter writes the value verbatim
	// onto documentElement's dir attribute. Mirrors Blink's
	// Document::dir() / Document::setDir() (core/dom/document.cc @
	// 4883d11fef4a).
	if htmlNode != nil {
		getter := ctx.vm.ToValue(func(call goja.FunctionCall) goja.Value {
			dirAttr, _ := htmlNode.GetAttribute("dir")
			switch strings.ToLower(strings.TrimSpace(dirAttr)) {
			case "ltr", "rtl", "auto":
				return ctx.vm.ToValue(strings.ToLower(strings.TrimSpace(dirAttr)))
			default:
				return ctx.vm.ToValue("")
			}
		})
		setter := ctx.vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return goja.Undefined()
			}
			if htmlNode.Attributes == nil {
				htmlNode.Attributes = make(map[string]string)
			}
			htmlNode.Attributes["dir"] = call.Arguments[0].String()
			return goja.Undefined()
		})
		_ = docObj.DefineAccessorProperty("dir", getter, setter, goja.FLAG_TRUE, goja.FLAG_TRUE)
	}

	// Set document.body
	bodyNode := findElement("body")
	if bodyNode != nil {
		docObj.Set("body", ctx.elementProxy(bodyNode))
	} else {
		// No <body> element: an XML document without one (the HTML tree
		// builder always implies a body). Use a stub object so scripts
		// that access document.body.offsetTop (a common layout-flush
		// idiom) don't throw a TypeError.
		stub := ctx.vm.NewObject()
		for _, prop := range []string{"offsetTop", "offsetLeft", "offsetWidth", "offsetHeight"} {
			_ = stub.Set(prop, 0)
		}
		docObj.Set("body", stub)
	}
}

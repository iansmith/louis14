package html

import (
	"strings"
	"testing"
)

// treeText writes the tree under n: elements as tag#id(children), "s:" before
// an SVG element's tag, a shadow root as [children] and a template's contents
// as {children} before the children, text trimmed.
func treeText(n *Node) string {
	var parts []string
	if root := n.GetShadowRoot(); root != nil {
		parts = append(parts, "["+childrenText(root.RootNode())+"]")
	}
	if content := n.TemplateContent(); content != nil && len(content.Children) > 0 {
		parts = append(parts, "{"+childrenText(content)+"}")
	}
	if s := childrenText(n); s != "" {
		parts = append(parts, s)
	}
	name := n.TagName
	if n.IsSVGElement() {
		name = "s:" + name
	}
	if id := n.Attributes["id"]; id != "" {
		name += "#" + id
	}
	if len(parts) == 0 {
		return name
	}
	return name + "(" + strings.Join(parts, " ") + ")"
}

func childrenText(n *Node) string {
	var parts []string
	for _, c := range n.Children {
		if c.Type == ElementNode {
			parts = append(parts, treeText(c))
		} else if text := strings.TrimSpace(c.Text); text != "" {
			parts = append(parts, "'"+text+"'")
		}
	}
	return strings.Join(parts, " ")
}

// A <template shadowrootmode> attaches a shadow root to its parent and is in
// no tree itself (HTMLConstructionSite::InsertHTMLTemplateElement,
// core/html/parser/html_construction_site.cc:987-1064 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDeclarativeShadowRoot(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"open", `<div><template shadowrootmode=open><p>a</p>b<slot></slot></template><i>c</i>d</div>`,
			`div([p('a') 'b' slot] i('c') 'd')`},
		{"closed", `<div><template shadowrootmode=closed>a</template></div>`, `div(['a'])`},
		{"any case", `<div><template shadowrootmode=OPEN>a</template></div>`, `div(['a'])`},
		{"after light children", `<div><i></i><template shadowrootmode=open>a</template></div>`, `div(['a'] i)`},
		{"invalid mode", `<div><template shadowrootmode=x>a</template></div>`, `div(template({'a'}))`},
		{"no mode", `<div><template>a</template></div>`, `div(template({'a'}))`},
		{"no host", `<ul><template shadowrootmode=open>a</template></ul>`, `ul(template({'a'}))`},
		{"a second one", `<div><template shadowrootmode=open>a</template><template shadowrootmode=open>b</template></div>`,
			`div(['a'] template({'b'}))`},
		{"nested", `<div><template shadowrootmode=open><div><template shadowrootmode=open>a</template>b</div>c</template>d</div>`,
			`div([div(['a'] 'b') 'c'] 'd')`},
		{"the root is no host", `<div><template shadowrootmode=open><template shadowrootmode=open>a</template></template></div>`,
			`div([template({'a'})])`},
		{"style and script", `<div><template shadowrootmode=open><style>p{}</style><script type=x>y</script></template></div>`,
			`div([style('p{}') script('y')])`},
		{"end tags stop at it", `<div><template shadowrootmode=open><b>a</div></b>c</template>d</div>`,
			`div([b('a') 'c'] 'd')`},
		{"implied end tags stop at it", `<p><template shadowrootmode=open><p>a<p>b<ul><li>c</ul></template>d</p>`,
			`p([p('a') p('b') ul(li('c'))] 'd')`},
		{"its end tag closes what is open", `<div><template shadowrootmode=open><b><table><tr><td>a</template>b</div>`,
			`div([b(table(tbody(tr(td('a')))))] 'b')`},
		{"tables", `<div><template shadowrootmode=open><table><tr><td>a</table></template></div>`,
			`div([table(tbody(tr(td('a'))))])`},
	} {
		doc, err := Parse(`<!DOCTYPE html><body id=body>` + tc.body)
		if err != nil {
			t.Fatal(err)
		}
		body := doc.Root.ElementByID("body")
		if got := childrenText(body); got != tc.want {
			t.Errorf("%s: %s\n got %s\nwant %s", tc.name, tc.body, got, tc.want)
		}
	}
	// A template before the body is head content: the head is no shadow host,
	// and the body is not implied yet.
	for _, tc := range []struct{ page, want string }{
		{`<title>t</title><template shadowrootmode=open>a</template><div>b</div>`,
			`html(head(title('t') template({'a'})) body(div('b')))`},
		{`<head><template><p>a</p></template><title>t</title></head><body>b`,
			`html(head(template({p('a')}) title('t')) body('b'))`},
		{`<head></head><template>a</template><p>b</p>`, `html(head(template({'a'})) body(p('b')))`},
		{`<body><div><template shadowrootmode=open><body id=x>a</template></div>`, `html(head body(div(['a'])))`},
		{`<head><template><html id=x><body id=x>a</template></head>`, `html(head(template({'a'})) body)`},
	} {
		doc, err := Parse(`<!DOCTYPE html>` + tc.page)
		if err != nil {
			t.Fatal(err)
		}
		if got := childrenText(doc.Root); got != tc.want {
			t.Errorf("%s\n got %s\nwant %s", tc.page, got, tc.want)
		}
	}
	t.Run("flags", func(t *testing.T) {
		doc, err := Parse(`<body><div id=h><template shadowrootmode=closed shadowrootdelegatesfocus shadowrootserializable shadowrootclonable></template></div>`)
		if err != nil {
			t.Fatal(err)
		}
		root := doc.Root.ElementByID("h").GetShadowRoot()
		if root == nil || root.mode != ShadowRootModeClosed || !root.delegatesFocus || !root.serializable || !root.clonable || !root.isDeclarativeShadowRoot {
			t.Errorf("root = %+v", root)
		}
	})
	t.Run("a fragment attaches none", func(t *testing.T) {
		nodes, err := ParseFragment(`<div><template shadowrootmode=open>a</template></div>`)
		if err != nil {
			t.Fatal(err)
		}
		if got := treeText(nodes[0]); got != `div(template({'a'}))` {
			t.Error(got)
		}
	})
}

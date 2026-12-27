package html

import (
	"strings"
	"testing"
)

// parsedTree is one row of the tests below: the markup and its tree, written
// as treeText writes it. Every tree is Chrome 159's.
type parsedTree struct{ src, want string }

// chromeTreeText is childrenText as Chrome's tree would give it, past a gap of
// louis14's that these tests are not about: it starts a Text node for each text
// token, where Blink extends the one before.
func chromeTreeText(n *Node) string {
	return strings.ReplaceAll(childrenText(n), "' '", "")
}

// checkBodies parses each row as the content of a <body>.
func checkBodies(t *testing.T, rows []parsedTree) {
	t.Helper()
	for i := range rows {
		rows[i].src = `<body>` + rows[i].src
		rows[i].want = `html(head body(` + rows[i].want + `))`
	}
	checkDocuments(t, rows)
}

// checkDocuments parses each row as a whole document.
func checkDocuments(t *testing.T, rows []parsedTree) {
	t.Helper()
	for _, row := range rows {
		doc, err := Parse(`<!DOCTYPE html>` + row.src)
		if err != nil {
			t.Fatal(err)
		}
		if got := chromeTreeText(doc.Root); got != row.want {
			t.Errorf("%s\n got %s\nwant %s", row.src, got, row.want)
		}
	}
}

// checkFragments parses each row as innerHTML of an HTML element named
// context, or, when context starts with "s:" or "m:", of an SVG or MathML one.
// A context is named as the parser names elements, in lower case; "" is none.
func checkFragments(t *testing.T, context string, rows []parsedTree) {
	t.Helper()
	element := &Node{Type: ElementNode, TagName: context}
	if context == "" {
		element = nil
	}
	if prefix, name, ok := strings.Cut(context, ":"); ok {
		element.TagName = name
		element.SetNamespaceURI(map[string]string{"s": SVGNamespaceURI, "m": MathMLNamespaceURI}[prefix])
	}
	for _, row := range rows {
		nodes, err := ParseFragmentInContext(row.src, element, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := chromeTreeText(&Node{Children: nodes}); got != row.want {
			t.Errorf("%s in %s\n got %s\nwant %s", row.src, context, got, row.want)
		}
	}
}

// "In body", the start tags of a table's parts make no element, and what
// follows them goes on in the current node
// (HTMLTreeBuilder::ProcessStartTagForInBody, core/html/parser/
// html_tree_builder.cc:1199-1213 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHTMLTreeBuilder_StrayTableTags(t *testing.T) {
	for _, tag := range []string{"caption", "col", "colgroup", "tbody", "td", "tfoot", "th", "thead", "tr"} {
		checkBodies(t, []parsedTree{
			{`a<` + tag + `>b`, `'ab'`},
			{`a<` + tag + ` id=x>b</` + tag + `><i>c</i>`, `'ab' i('c')`},
			{`<div><` + tag + `/><i>c</i></div>`, `div(i('c'))`},
		})
	}
	checkBodies(t, []parsedTree{
		{`<p>a<tr>b<div>c</div>d`, `p('ab') div('c') 'd'`},
		{`<div>a<td>b</div>c`, `div('ab') 'c'`},
		{`<ul><li>a<tr>b<li>c</ul>`, `ul(li('ab') li('c'))`},
		{`<select><tr>a<option>b<td>c</select>d`, `select('a' option('bc')) 'd'`},
		{`<button><tr>a<td>b</button>c`, `button('ab') 'c'`},
		// <image> is an <img> (:1060-1064), which takes no children.
		{`<image>a</image><svg><image/></svg>`, `img 'a' s:svg(s:image)`},
		// In a table's cell or caption they still close it.
		{`<table><tr><td>a<div><tr><td>c</table>d`, `table(tbody(tr(td('a' div)) tr(td('c')))) 'd'`},
		{`<table><caption>a<table><tr><td>b</table>c<tr><td>e</table>`,
			`table(caption('a' table(tbody(tr(td('b')))) 'c') tbody(tr(td('e'))))`},
		// Foreign content keeps them, its integration points do not.
		{`<svg><tr>a</svg>b`, `s:svg(s:tr('a')) 'b'`},
		{`<svg><foreignobject><p><td>a</p></svg>b`, `s:svg(s:foreignobject(p('a'))) 'b'`},
		{`<math><mi><td>a</math>b`, `math(mi('a')) 'b'`},
	})
	checkDocuments(t, []parsedTree{
		{`<tr>a`, `html(head body('a'))`},
		{`<title>t</title><td>a`, `html(head(title('t')) body('a'))`},
	})
}

// A <template>'s contents start in the insertion mode of their first start
// tag that is not head content, and stay in it (the kTemplateContentsMode case
// of HTMLTreeBuilder::ProcessStartTag, html_tree_builder.cc:1699-1739 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHTMLTreeBuilder_TableTagsInTemplate(t *testing.T) {
	checkBodies(t, []parsedTree{
		{`<template><td>a</td><tr>b</tr><div>c`, `template({td('a') 'b' div('c')})`},
		{`<template><tr><td>a</td></tr></tr><td>b</template>`, `template({tr(td('a')) tr(td('b'))})`},
		{`<template><tr></tr><table>y`, `template({tr 'y'})`},
		{`<template><caption>a<tr><td>b</template>`, `template({caption('a') tbody(tr(td('b')))})`},
		{`<template><colgroup><col></colgroup><tr><td>a</template>`, `template({colgroup(col) tbody(tr(td('a')))})`},
		{`<template><col><div>x</div><col>y`, `template({col col})`},
		{`<template><col> <div>x y</div><template><td>a</template><tr></template>b`, `template({col template({td('a')})}) 'b'`},
		// Text and head content leave the choice open, anything else makes it.
		{`<template>x<tr><td>a`, `template({'x' tr(td('a'))})`},
		{`<template><style>a</style><tr><td>b</template>`, `template({style('a') tr(td('b'))})`},
		{`<template><template></template><td>a</td></template>`, `template({template td('a')})`},
		{`<template><div></div><tr><td>a`, `template({div 'a'})`},
	})
}

// A fragment starts in the insertion mode of its context element
// (HTMLTreeBuilder::ResetInsertionModeAppropriately, html_tree_builder.cc:
// 2043-2101 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHTMLTreeBuilder_TableTagsInFragment(t *testing.T) {
	for context, rows := range map[string][]parsedTree{
		"": {{`a<tr>b<table><td>c`, `'ab' table(tbody(tr(td('c'))))`}},
		"div": {
			{`<tr><td>a</td></tr>`, `'a'`},
			{`a<tr>b</tr>c`, `'abc'`},
			{`<table><tr><td>a<td>b</table><td>c`, `table(tbody(tr(td('a') td('b')))) 'c'`},
		},
		"body": {{`<tr>a`, `'a'`}},
		"table": {
			{`<tr><td>a`, `tbody(tr(td('a')))`},
			{`<caption>a<col><td>b`, `caption('a') colgroup(col) tbody(tr(td('b')))`},
			// Anything but a <col> or <template> ends the column group (:1527-1546).
			{`<colgroup><style>a</style><col>`, `colgroup style('a') colgroup(col)`},
			{`<table>x`, `'x'`},
			{`<div>a</div>`, `div('a')`},
		},
		"tbody": {
			{`<td>a<tr><td>b`, `tr(td('a')) tr(td('b'))`},
			{`<tr><td>a<tr><td>b<tbody><td>c`, `tr(td('a')) tr(td('b')) tr(td('c'))`},
		},
		"thead":    {{`<caption>a<col>b`, `'ab'`}},
		"tr":       {{`<td>a<tr><td>b`, `td('a') td('b')`}, {`<th>a</th><tbody>b`, `th('a') 'b'`}},
		"td":       {{`<td>a<tr>b`, `'ab'`}, {`<table><td>a</table><tr>b`, `table(tbody(tr(td('a')))) 'b'`}},
		"th":       {{`<caption>a`, `'a'`}},
		"caption":  {{`<tr>x<div>y`, `'x' div('y')`}},
		"colgroup": {{`<col><div>x</div>y<col><tr>`, `col col`}, {` <col> x <template>a</template><col>`, `col template({'a'}) col`}},
		"select":   {{`<tr><option>a`, `option('a')`}, {`<option>a<td>b`, `option('ab')`}},
		"template": {
			{`<tr><td>a`, `tr(td('a'))`},
			{`<div></div><tr><td>a`, `div 'a'`},
			{`<col><td>a`, `col`},
			{`<option>a<tr>b`, `option('ab')`},
		},
		// A foreign element's own children are foreign, up to an integration point.
		"s:svg":           {{`<tr></tr><g><td></td></g>`, `s:tr s:g(s:td)`}, {`<div><tr>a`, `div('a')`}},
		"m:math":          {{`<mi><td>a`, `mi('a')`}},
		"m:mi":            {{`<td>a`, `'a'`}},
		"s:foreignobject": {{`<tr>a`, `'a'`}, {`<table><td>a</table><td>b`, `table(tbody(tr(td('a')))) 'b'`}},
	} {
		checkFragments(t, context, rows)
	}
}

// Only an HTML element is in scope (HTMLElementStack's InScopeCommon,
// html_element_stack.cc:420-431 @ feb46ee808abee961e9321277b70b55697d3f8ad): a
// foreign one of the same name neither lets a table tag close anything nor
// matches an end tag that arrives in the HTML content of an integration point.
func TestHTMLTreeBuilder_ForeignElementsAreNotInScope(t *testing.T) {
	for _, foreign := range []*strings.Replacer{
		strings.NewReplacer("ROOT", "svg", "POINT", "foreignobject", "F:", "s:"),
		strings.NewReplacer("ROOT", "math", "POINT", "mi", "F:", ""),
	} {
		named := func(rows []parsedTree) []parsedTree {
			for i, row := range rows {
				rows[i] = parsedTree{foreign.Replace(row.src), foreign.Replace(row.want)}
			}
			return rows
		}
		for context, rows := range map[string][]parsedTree{
			"tr": {{`<ROOT><tr><POINT><tr></POINT></tr></ROOT><td>a`, `F:ROOT(F:tr(F:POINT)) td('a')`}},
			"tbody": {
				{`<ROOT><tbody><POINT><tbody></POINT></tbody></ROOT><tr><td>a`, `F:ROOT(F:tbody(F:POINT)) tr(td('a'))`},
				{`<ROOT><tbody><POINT><tbody><ROOT><POINT><th>`, `F:ROOT(F:tbody(F:POINT(F:ROOT(F:POINT)))) tr(th)`},
			},
			"td":       {{`<ROOT><td><POINT><tr>x</POINT></td></ROOT>y`, `F:ROOT(F:td(F:POINT('x'))) 'y'`}},
			"caption":  {{`<ROOT><caption><POINT><td>x</POINT></caption></ROOT>y`, `F:ROOT(F:caption(F:POINT('x'))) 'y'`}},
			"colgroup": {{`<ROOT><colgroup>a</colgroup></ROOT><col>b`, `col`}},
		} {
			checkFragments(t, context, named(rows))
		}
		checkBodies(t, named([]parsedTree{
			{`<template><td></td><ROOT><tr><POINT><tr>x</template>y`, `template({td F:ROOT(F:tr(F:POINT('x')))}) 'y'`},
			{`<template><tr></tr><ROOT><tbody><POINT><tbody>x</template>y`, `template({tr F:ROOT(F:tbody(F:POINT('x')))}) 'y'`},
			{`<template><col><ROOT><colgroup>x</colgroup></ROOT><col></template>y`, `template({col col}) 'y'`},
			{`<table><tr><td><ROOT><tr><POINT><tr><td>x`, `table(tbody(tr(td(F:ROOT(F:tr(F:POINT)))) tr(td('x'))))`},
			{`<table><tr><td><ROOT><td><POINT><td>x`, `table(tbody(tr(td(F:ROOT(F:td(F:POINT))) td('x'))))`},
			{`<table><tr><td><ROOT><tbody><POINT><tbody><tr><td>x`, `table(tbody(tr(td(F:ROOT(F:tbody(F:POINT))))) tbody(tr(td('x'))))`},
			{`<table><caption><ROOT><caption><POINT><caption>x`, `table(caption(F:ROOT(F:caption(F:POINT))) caption('x'))`},
			{`<table><tr><td><ROOT><tr><POINT></table>x`, `table(tbody(tr(td(F:ROOT(F:tr(F:POINT)))))) 'x'`},
			// Any other end tag closes the foreign element past open HTML ones.
			{`<ROOT><POINT><h1>a</h2></POINT><g/></ROOT>b`, `F:ROOT(F:POINT(h1('a')) F:g) 'b'`},
		}))
	}
}

// The tree builder's rules are not those of an XML document or a fragment of
// one, where every element stays where it is written.
func TestHTMLTreeBuilder_TableTagsInXML(t *testing.T) {
	const markup = `<div xmlns="http://www.w3.org/1999/xhtml">a<tr>b</tr><table><tr><td>c</td></tr></table></div>`
	const want = `div('a' tr('b') table(tr(td('c'))))`
	doc, err := Parse(`<?xml version="1.0"?>` + markup)
	if err != nil {
		t.Fatal(err)
	}
	if got := childrenText(doc.Root); got != want {
		t.Errorf("document: got %s, want %s", got, want)
	}
	nodes, err := ParseFragmentInContext(markup, &Node{Type: ElementNode, TagName: "tbody"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := childrenText(&Node{Children: nodes}); got != want {
		t.Errorf("fragment: got %s, want %s", got, want)
	}
}

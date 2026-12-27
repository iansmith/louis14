package html

import (
	"strings"
	"testing"
)

// parsedTree is one row of the tests below: the markup and its tree, written
// as treeText writes it. Every tree is Chrome 159's.
type parsedTree struct{ src, want string }

// chromeTreeText is childrenText as Chrome's tree would give it, past two gaps
// of louis14's that these tests are not about: it starts a Text node for each
// text token, where Blink extends the one before, and it keeps the body, empty,
// around a frameset that takes the body's place in Blink.
func chromeTreeText(n *Node) string {
	text := strings.ReplaceAll(childrenText(n), "' '", "")
	if before, frameset, ok := strings.Cut(text, "body(frameset"); ok {
		text = before + "frameset" + strings.TrimSuffix(frameset, "))") + ")"
	}
	return text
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

// lateFrameset is the frameset the rows of checkFramesetDropped end with.
const lateFrameset = `<frameset><frame></frameset>`

// checkFramesetDropped parses each row, the start of a document, with a frameset
// after it, which makes no element: the body stays as the row has it.
func checkFramesetDropped(t *testing.T, rows []parsedTree) {
	t.Helper()
	for i := range rows {
		rows[i].src += lateFrameset
		rows[i].want = `html(head body(` + rows[i].want + `))`
	}
	checkDocuments(t, rows)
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

// "In body", the start tags of a table's parts and of a frame make no
// element, and what follows them goes on in the current node
// (HTMLTreeBuilder::ProcessStartTagForInBody, core/html/parser/
// html_tree_builder.cc:1199-1213 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHTMLTreeBuilder_StrayTableTags(t *testing.T) {
	for _, tag := range []string{"caption", "col", "colgroup", "frame", "tbody", "td", "tfoot", "th", "thead", "tr"} {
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
		// In a table's cell or caption they still close it.
		{`<table><tr><td>a<div><tr><td>c</table>d`, `table(tbody(tr(td('a' div)) tr(td('c')))) 'd'`},
		{`<table><tr><td>a<frame>b<frameset>c</table>`, `table(tbody(tr(td('abc'))))`},
		{`<table><caption>a<table><tr><td>b</table>c<tr><td>e</table>`,
			`table(caption('a' table(tbody(tr(td('b')))) 'c') tbody(tr(td('e'))))`},
		// Foreign content keeps them, its integration points do not.
		{`<svg><tr>a</svg>b`, `s:svg(s:tr('a')) 'b'`},
		{`<svg><frame>a</svg>b`, `s:svg(s:frame('a')) 'b'`},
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
		{`<template><frameset>a<frame>b</template>`, `template({'ab'})`},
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
			{`<frameset>x<frame>y`, `'xy'`},
		},
		"body": {{`<tr>a`, `'a'`}},
		"table": {
			{`<tr><td>a`, `tbody(tr(td('a')))`},
			{`<caption>a<col><td>b`, `caption('a') colgroup(col) tbody(tr(td('b')))`},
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
		"frameset": {{`<tr><div>a<frame>b`, `frame`}},
		// A foreign element's own children are foreign, up to an integration point.
		"s:svg":           {{`<tr></tr><g><td></td></g>`, `s:tr s:g(s:td)`}, {`<div><tr>a`, `div('a')`}},
		"s:g":             {{`<frameset>a`, `s:frameset('a')`}},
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
			{`<ROOT><POINT><keygen></POINT><g/></ROOT>a`, `F:ROOT(F:POINT(keygen) F:g) 'a'`},
			{`<ROOT><POINT><basefont></POINT><g/></ROOT>a`, `F:ROOT(F:POINT(basefont) F:g) 'a'`},
			{`<ROOT><POINT><bgsound></POINT><g/></ROOT>a`, `F:ROOT(F:POINT(bgsound) F:g) 'a'`},
		}))
	}
}

// </br> is a <br> without attributes, except where the insertion mode ignores
// it, and it leaves foreign content (HTMLTreeBuilder::ProcessEndTagForInBody
// and ProcessTokenInForeignContent, html_tree_builder.cc:2374-2377, :3202 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHTMLTreeBuilder_BrEndTag(t *testing.T) {
	checkBodies(t, []parsedTree{
		{`a</br>b`, `'a' br 'b'`},
		{`a<br/>b</br >c</BR>d</br id=x>e`, `'a' br 'b' br 'c' br 'd' br 'e'`},
		{`<p>a</br>b`, `p('a' br 'b')`},
		{`<pre>a</br>b</pre>`, `pre('a' br 'b')`},
		{`<table><tr><td></br>x</table>`, `table(tbody(tr(td(br 'x'))))`},
		{`<svg></br>a`, `s:svg br 'a'`},
		{`<svg><g></br>a</svg>b`, `s:svg(s:g) br 'ab'`},
		{`<svg><foreignobject></br><tr>a</svg>b`, `s:svg(s:foreignobject(br 'a')) 'b'`},
		{`<svg><title></br>a</svg>b`, `s:svg(s:title(br 'a')) 'b'`},
		{`<math><mi>a</br>b</math>c`, `math(mi('a' br 'b')) 'c'`},
		{`<template></br><tr></tr></br></template>`, `template({tr br})`},
		{`<template><td></td></br><tr>a</template>`, `template({td br 'a'})`},
	})
	checkDocuments(t, []parsedTree{
		{`</br>`, `html(head body(br))`},
		{`</br>a`, `html(head body(br 'a'))`},
		{`<title>t</title></br>a`, `html(head(title('t')) body(br 'a'))`},
		{`<head></br></head>a`, `html(head body(br 'a'))`},
	})
	for context, rows := range map[string][]parsedTree{
		"div":             {{`a</br>b`, `'a' br 'b'`}},
		"tr":              {{`</br>x`, `br 'x'`}},
		"table":           {{`</br><tr><td>a`, `br tbody(tr(td('a')))`}},
		"colgroup":        {{`</br>x`, ``}},
		"template":        {{`</br>x`, `'x'`}},
		"s:svg":           {{`<tr></tr></br><td>a`, `s:tr br s:td('a')`}},
		"s:foreignobject": {{`</br>a`, `br 'a'`}},
	} {
		checkFragments(t, context, rows)
	}
}

// A whole document keeps an HTML element in the foreign content it should leave
// (LOU-437 decision L7). A void element there still takes no children, and one
// that shows still keeps a later frameset out. Nor does a frameset replace the
// body once louis14 may be in foreign content that Blink has left, or the other
// way round: that could remove what Blink keeps. The trees are louis14's: in
// Chrome's these elements follow the svg or math.
func TestHTMLTreeBuilder_UnmodelledBreakout(t *testing.T) {
	checkBodies(t, []parsedTree{
		{`<svg><div>a<input>b<span><wbr>c</span></div></svg>d`,
			`s:svg(s:div('a' s:input 'b' s:span(s:wbr 'c'))) 'd'`},
		{`<svg><p>a</p><input><b>b</b></svg>c`, `s:svg(s:p('a') s:input s:b('b')) 'c'`},
		{`<svg><circle/><br><link><path/></svg>`, `s:svg(s:circle s:br s:link s:path)`},
		{`<math><mi>x</mi><span>a</span><input><mo>b</mo></math>`, `math(mi('x') span('a') input mo('b'))`},
	})
	checkFramesetDropped(t, []parsedTree{
		{`<svg><img></svg>`, `s:svg(s:img)`},
		{`<svg><g/><br></svg><p></p>`, `s:svg(s:g s:br) p`},
		{`<svg><table></table></svg>`, `s:svg(s:table)`},
		{`<svg><p></p><input></svg>`, `s:svg(s:p s:input)`},
		{`<math><hr></math>`, `math(hr)`},
		{`<svg></p><input></svg>`, `s:svg(s:input)`},
		{`<svg><foreignobject><div></foreignobject><input></svg>`, `s:svg(s:foreignobject(div) s:input)`},
		{`<svg><g/><![CDATA[a]]></svg>`, `s:svg(s:g)`},
		{`<svg><!a><![CDATA[a]]></svg>`, `s:svg`},
		{`<h2><math><mi></h2></mi><mo/></math>`, `h2(math(mi)) mo`},
		{`<p><svg><foreignobject><div></div></foreignobject>`, `p(s:svg(s:foreignobject)) div`},
		{`<math><mi><b/></mi><input></math>`, `math(mi(b) input)`},
		// Chrome has left the svg: the title takes its content as text.
		{`<svg><p></p><title><frameset></title></svg>`, `s:svg(s:p s:title)`},
	})
}

// After a <plaintext>, in a <noembed>, and after a <title/> or <noframes/>, whose
// flag means nothing in HTML, a tag is text. louis14 does not model that, and
// drops the frameset: it must not replace the body.
func TestHTMLTreeBuilder_FramesetInUnmodelledText(t *testing.T) {
	checkFramesetDropped(t, []parsedTree{
		{`<plaintext>`, `plaintext`},
		{`<p></p><title/>`, `p title`},
		{`<p></p><noframes/>`, `p noframes`},
	})
	checkDocuments(t, []parsedTree{
		{`<p></p><noembed><frameset></noembed>`, `html(head body(p noembed))`},
	})
}

// A frameset start tag makes no element once the body holds anything that
// shows (HTMLTreeBuilder::frameset_ok_ and the kFrameset case of
// ProcessStartTagForInBody, html_tree_builder.cc:832-854 @
// feb46ee808abee961e9321277b70b55697d3f8ad); before that it replaces the
// body. In it only frames, framesets and noframes make elements (the
// kInFramesetMode case of ProcessStartTag, :1662-1680).
func TestHTMLTreeBuilder_LateFrameset(t *testing.T) {
	checkFramesetDropped(t, []parsedTree{
		{`a`, `'a'`},
		{`<br>`, `br`},
		{`<hr>`, `hr`},
		{`<img>`, `img`},
		{`<image>`, `img`},
		{`<li></li>`, `li`},
		{`<pre></pre>`, `pre`},
		{`<table></table>`, `table`},
		{`<button></button>`, `button`},
		{`<textarea></textarea>`, `textarea`},
		{`<select></select>`, `select`},
		{`<iframe></iframe>`, `iframe`},
		{`<object></object>`, `object`},
		{`<div><input></div>`, `div(input)`},
		{`<div></div><template></template>`, `div template`},
		{`<svg>a</svg>`, `s:svg('a')`},
		{`<svg><style>a</style></svg>`, `s:svg(s:style('a'))`},
		{`<math><script type=a>a</script></math>`, `math(script('a'))`},
	})

	const framesetDocument = `html(head frameset(frame))`
	checkDocuments(t, []parsedTree{
		{`<body>` + lateFrameset, `html(head body)`},
		{lateFrameset, framesetDocument},
		{`<head></head>` + lateFrameset, framesetDocument},
		{`<p></p>` + lateFrameset, framesetDocument},
		{`<div><b> </b>` + lateFrameset, framesetDocument},
		{`<div><input type=HIDDEN></div>` + lateFrameset, framesetDocument},
		{`<svg></svg>` + lateFrameset, framesetDocument},
		{`<svg><rect/><image/></svg>` + lateFrameset, framesetDocument},
		{`<svg><style> </style></svg>` + lateFrameset, framesetDocument},
		{`<template></template>` + lateFrameset, `html(head(template) frameset(frame))`},
		// The body a tag implies starts over; what is in the head does not count.
		{`<template>a<br></template><p></p>` + lateFrameset, `html(head(template({'a' br})) frameset(frame))`},
		{`<template></template><td>` + lateFrameset, `html(head(template) frameset(frame))`},
		{`<template></template><br>` + lateFrameset, `html(head(template) body(br))`},
		{`<template></template>a` + lateFrameset, `html(head(template) body('a'))`},
		{`<template></template><body>` + lateFrameset, `html(head(template) body)`},
		// A frameset stays open whatever its start tag ends with.
		{`<frameset/><frameset/><frame></frameset><frame></frameset>`, `html(head frameset(frameset(frame) frame))`},
		{`<frameset><frame><frame></frameset>`, `html(head frameset(frame frame))`},
		{`<frameset><tr><div>a<frameset><frame></frameset><frame></frameset>`, `html(head frameset(frameset(frame) frame))`},
		{`<frameset></br><frame></frameset>`, framesetDocument},
		{`<frameset><noframes><p>a</p></noframes><frame></frameset>`, `html(head frameset(noframes('<p>a</p>') frame))`},
		// Before the body a noframes is head content.
		{`<noframes>a<p></noframes><title>t</title>`, `html(head(noframes('a<p>') title('t')) body)`},
		{`<head></head><noframes>a</noframes><frameset><frame></frameset>`, `html(head(noframes('a')) frameset(frame))`},
	})
}

// The tree builder's rules are not those of an XML document or a fragment of
// one, where every element stays where it is written.
func TestHTMLTreeBuilder_TableTagsInXML(t *testing.T) {
	const markup = `<div xmlns="http://www.w3.org/1999/xhtml">a<tr>b</tr><table><tr><td>c</td></tr></table>` +
		`<frame/><frame>d</frame><noframes><p>e</p></noframes></div>`
	const want = `div('a' tr('b') table(tr(td('c'))) frame frame('d') noframes(p('e')))`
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

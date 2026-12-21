package html

import (
	"maps"
	"testing"
)

func TestTokenizer_SimpleStartTag(t *testing.T) {
	tokenizer := NewTokenizer("<div>")
	token, err := tokenizer.NextToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token.Type != TokenStartTag {
		t.Errorf("expected TokenStartTag, got %v", token.Type)
	}
	if token.TagName != "div" {
		t.Errorf("expected tag name 'div', got '%s'", token.TagName)
	}
}

func TestTokenizer_TagWithAttributes(t *testing.T) {
	tokenizer := NewTokenizer(`<div style="color: red" id="main">`)
	token, err := tokenizer.NextToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token.Attributes["style"] != "color: red" {
		t.Errorf("expected style='color: red', got '%s'", token.Attributes["style"])
	}
	if token.Attributes["id"] != "main" {
		t.Errorf("expected id='main', got '%s'", token.Attributes["id"])
	}
}

func TestTokenizer_AttributeValueDecodesCharacterReferences(t *testing.T) {
	// HTML5 §13.2.5.38/.39 requires character references inside attribute
	// values to be consumed and replaced with their character. Without
	// this, an inline-style data URL written with `&quot;` in the source
	// survives into the CSS parser and breaks the URL.
	cases := []struct {
		name string
		in   string
		attr string
		want string
	}{
		{
			"named entity in double-quoted value",
			`<span style="filter: url(&quot;data:image/svg+xml;utf8,X&quot;);">`,
			"style",
			`filter: url("data:image/svg+xml;utf8,X");`,
		},
		{
			"amp + lt + gt",
			`<a title="a &amp; b &lt;c&gt;">`,
			"title",
			`a & b <c>`,
		},
		{
			"numeric entity (decimal + hex)",
			`<a title="&#34;&#x22;">`,
			"title",
			`""`,
		},
		{
			"single-quoted value with &apos;",
			`<a title='it&apos;s'>`,
			"title",
			`it's`,
		},
		{
			"unquoted value with &amp;",
			`<a href=foo&amp;bar>`,
			"href",
			`foo&bar`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token, err := NewTokenizer(tc.in).NextToken()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := token.Attributes[tc.attr]; got != tc.want {
				t.Errorf("%s attr:\n  got  = %q\n  want = %q", tc.attr, got, tc.want)
			}
		})
	}
}

func TestTokenizer_CompleteSequence(t *testing.T) {
	tokenizer := NewTokenizer("<div>Hello</div>")
	token1, _ := tokenizer.NextToken()
	if token1.Type != TokenStartTag || token1.TagName != "div" {
		t.Error("expected start tag 'div'")
	}
	token2, _ := tokenizer.NextToken()
	if token2.Type != TokenText || token2.Text != "Hello" {
		t.Error("expected text 'Hello'")
	}
	token3, _ := tokenizer.NextToken()
	if token3.Type != TokenEndTag {
		t.Error("expected end tag")
	}
	token4, _ := tokenizer.NextToken()
	if token4.Type != TokenEOF {
		t.Error("expected EOF")
	}
}

// In the attribute name state a `"` is a parse error and joins the
// attribute name; tokenizing continues (HTML §13.2.5.33 attribute name
// state; HTMLTokenizer kAttributeNameState @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) (LOU-597).
func TestTokenizer_QuoteInAttributeNameRecovers(t *testing.T) {
	doc, err := Parse(`<link rel="assert" content"sibling-index() is 2 for body"><p id="after">hi</p>`)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	var found bool
	var walk func(n *Node)
	walk = func(n *Node) {
		if id, _ := n.GetAttribute("id"); id == "after" {
			found = true
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Root)
	if !found {
		t.Error("content after the malformed attribute was lost")
	}
	tok := NewTokenizer(`<link rel="assert" content"sibling-index() is 2 for body">`)
	got, err := tok.NextToken()
	if err != nil {
		t.Fatal(err)
	}
	if got.Attributes["rel"] != "assert" {
		t.Errorf("rel = %q, want assert", got.Attributes["rel"])
	}
	if _, ok := got.Attributes[`content"sibling-index()`]; !ok {
		t.Errorf("attributes = %v, want the recovered name content\"sibling-index()", got.Attributes)
	}
}

// In the before-attribute-name state a '/' goes to the self-closing start
// tag state; one not followed by '>' is a parse error and reconsumes in the
// before-attribute-name state, so it never starts an attribute
// (HTMLTokenizer kBeforeAttributeNameState / kSelfClosingStartTagState @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) (#362 review).
func TestTokenizer_SolidusInTagIsNotAnAttribute(t *testing.T) {
	for _, src := range []string{`<a / / >`, `<a //>`, `<a / x=1>`} {
		got, err := NewTokenizer(src).NextToken()
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if _, ok := got.Attributes["/"]; ok {
			t.Errorf("%s: attributes = %v, want no attribute named /", src, got.Attributes)
		}
	}
}

// A duplicate attribute is dropped: the first value wins (HTML §13.2.5.33,
// HTMLToken::AddNewAttribute duplicate handling) (#362 review).
func TestTokenizer_DuplicateAttributeKeepsFirst(t *testing.T) {
	got, err := NewTokenizer(`<div id=a id=b>`).NextToken()
	if err != nil {
		t.Fatal(err)
	}
	if got.Attributes["id"] != "a" {
		t.Errorf("id = %q, want a", got.Attributes["id"])
	}
}

// A text token keeps every character that is not HTML whitespace (space,
// tab, LF, FF, CR: IsHTMLSpace, core/html/parser/html_parser_idioms.h:91-107
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a no-break space, an
// ideographic space or a vertical tab stays as written, and a character
// whose last UTF-8 byte is 0x85 or 0xA0 (Å, à, 传) brings no space with it
// (LOU-1234).
//
// Folding runs of those five to one space is louis14's own token-level
// collapse, which Blink's tokenizer does not have: Blink collapses in
// layout, and there a form feed does not collapse
// (Character::IsCollapsibleSpace, platform/text/character.h:150-153 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The form feed rows record
// today's approximation, not Blink.
func TestTokenizer_TextCollapsesHTMLWhitespaceOnly(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"Xà<b>X</b>", "Xà"},
		{"Å<b>X</b>", "Å"},
		{"传<b>X</b>", "传"},
		{"a\u00A0b", "a\u00A0b"},
		{"\u00A0", "\u00A0"},
		{"\u00A0a\u00A0", "\u00A0a\u00A0"},
		{"X\u3000", "X\u3000"},
		{"\u3000", "\u3000"},
		{"a\u3000\u3000b", "a\u3000\u3000b"},
		{"a\u2003b\u2028c\u0085d", "a\u2003b\u2028c\u0085d"},
		// The narrow no-break space of Mongolian suffixes, as written in
		// css-text-decor/text-underline-position-auto-001.
		{"ᠠ\u202fᠶ ᠭ", "ᠠ\u202fᠶ ᠭ"},
		{"a\vb", "a\vb"},
		{"a \n b", "a b"},
		{"a\f\fb", "a b"},
		{" \t\r\n\fa\f", " a "},
		{" \n\t", " "},
		{" \u3000 ", " \u3000 "},
	} {
		got, err := NewTokenizer(tc.src).NextToken()
		if err != nil {
			t.Fatalf("%q: %v", tc.src, err)
		}
		if got.Type != TokenText || got.Text != tc.want {
			t.Errorf("%q: type %v text %q, want text %q", tc.src, got.Type, got.Text, tc.want)
		}
	}
}

// Between attributes and around '=' the tokenizer skips HTML whitespace
// only, and an unquoted attribute value runs to HTML whitespace or '>'
// (IsTokenizerWhitespace in kBeforeAttributeNameState,
// kBeforeAttributeValueState and kAttributeValueUnquotedState,
// core/html/parser/html_tokenizer.cc:831-833, 921-923, 1012-1028 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A byte of a multi-byte
// character is not whitespace, and neither is a vertical tab. A carriage
// return is: IsTokenizerWhitespace leaves it out only because Blink's input
// preprocessor has already made it a line feed, which louis14 does not do
// (LOU-1234).
func TestTokenizer_AttributeWhitespaceIsHTMLWhitespace(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want map[string]string
	}{
		{"<div title=Xà id=y>", map[string]string{"title": "Xà", "id": "y"}},
		{"<p lang=Å>", map[string]string{"lang": "Å"}},
		{"<div title=a\u00A0b>", map[string]string{"title": "a\u00A0b"}},
		{"<div title=a\vb>", map[string]string{"title": "a\vb"}},
		{"<div title=\va>", map[string]string{"title": "\va"}},
		{"<div \vid=x>", map[string]string{"\vid": "x"}},
		{"<div\fid\f=\fx\fclass=y>", map[string]string{"id": "x", "class": "y"}},
		{"<div\rid\r=\rx\rclass=y>", map[string]string{"id": "x", "class": "y"}},
	} {
		got, err := NewTokenizer(tc.src).NextToken()
		if err != nil {
			t.Fatalf("%q: %v", tc.src, err)
		}
		if !maps.Equal(got.Attributes, tc.want) {
			t.Errorf("%q: attributes = %q, want %q", tc.src, got.Attributes, tc.want)
		}
	}
}

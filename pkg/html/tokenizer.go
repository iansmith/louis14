package html

import (
	"fmt"
	"strings"
)

type TokenType int

const (
	TokenStartTag TokenType = iota
	TokenEndTag
	TokenText
	TokenComment
	TokenEOF
)

type Token struct {
	Type        TokenType
	TagName     string
	Attributes  map[string]string
	Text        string
	RawText     string // Original text with whitespace preserved (for <pre> contexts)
	SelfClosing bool   // True for tags ending with /> (XHTML self-closing syntax)
}

type Tokenizer struct {
	input string
	pos   int
	// xml: the input is XML, where a CDATA section is literal text.
	xml bool
	// entities are the general entities an XML document type declares, name
	// to replacement text, and expanded counts what they have expanded to.
	entities map[string]string
	expanded int
}

// The delimiters of XML comments and CDATA sections (XML 1.0 §2.5, §2.7).
const (
	xmlCommentStart, xmlCommentEnd = "<!--", "-->"
	xmlCDATAStart, xmlCDATAEnd     = "<![CDATA[", "]]>"
)

// skipXMLLiteral returns the position after the XML comment or CDATA
// section that starts at pos, or pos when neither does. One that is not
// closed takes the rest of the input.
func (t *Tokenizer) skipXMLLiteral(pos int) int {
	for _, d := range [][2]string{{xmlCommentStart, xmlCommentEnd}, {xmlCDATAStart, xmlCDATAEnd}} {
		if content, ok := strings.CutPrefix(t.input[pos:], d[0]); ok {
			if end := strings.Index(content, d[1]); end >= 0 {
				return pos + len(d[0]) + end + len(d[1])
			}
			return len(t.input)
		}
	}
	return pos
}

func NewTokenizer(html string) *Tokenizer {
	// Strip UTF-8 BOM (U+FEFF) if present at start of document (HTML5 §8.2.2.4)
	html = strings.TrimPrefix(html, "\xef\xbb\xbf")
	return &Tokenizer{input: html, pos: 0}
}

func (t *Tokenizer) NextToken() (Token, error) {
	if t.pos >= len(t.input) {
		return Token{Type: TokenEOF}, nil
	}
	// Only skip whitespace before tags, not before text content.
	// Whitespace before text is significant for inline flow
	// (e.g., the space in "</em> word" must be preserved).
	if t.input[t.pos] == '<' {
		if t.xml && strings.HasPrefix(t.input[t.pos:], xmlCDATAStart) {
			section := t.input[t.pos:t.skipXMLLiteral(t.pos)]
			t.pos += len(section)
			raw := strings.TrimSuffix(section[len(xmlCDATAStart):], xmlCDATAEnd)
			return Token{Type: TokenText, Text: normalizeWhitespace(raw), RawText: raw}, nil
		}
		return t.readTag()
	}
	return t.readText()
}

func (t *Tokenizer) readTag() (Token, error) {
	t.pos++

	// Handle <!-- comments -->
	if t.pos+2 < len(t.input) && t.input[t.pos] == '!' && t.input[t.pos+1] == '-' && t.input[t.pos+2] == '-' {
		t.pos += 3
		for t.pos+2 < len(t.input) {
			if t.input[t.pos] == '-' && t.input[t.pos+1] == '-' && t.input[t.pos+2] == '>' {
				t.pos += 3
				return Token{Type: TokenComment}, nil
			}
			t.pos++
		}
		t.pos = len(t.input)
		return Token{Type: TokenComment}, nil
	}

	// Handle <?xml ...?> and other processing instructions
	if t.pos < len(t.input) && t.input[t.pos] == '?' {
		// Skip to closing ?>
		for t.pos+1 < len(t.input) {
			if t.input[t.pos] == '?' && t.input[t.pos+1] == '>' {
				t.pos += 2
				return t.NextToken()
			}
			t.pos++
		}
		t.pos = len(t.input)
		return t.NextToken()
	}

	// An XML document type can declare entities.
	if t.xml && strings.HasPrefix(t.input[t.pos:], "!DOCTYPE") {
		t.readDoctype()
		return t.NextToken()
	}

	// Handle <!DOCTYPE ...> — DOCTYPE content is informational and dropped.
	// HTML5 §13.2.5.53 "DOCTYPE state" / §13.2.5.61 "After DOCTYPE name state":
	// EOF is a parse error but parsing continues. We don't surface DOCTYPE
	// content to the parser, so on EOF we just consume what we have and
	// emit no token; NextToken() will return TokenEOF on its next call.
	if t.pos < len(t.input) && t.input[t.pos] == '!' {
		if err := t.skipTo('>'); err != nil {
			return Token{Type: TokenEOF}, nil
		}
		t.pos++
		return t.NextToken()
	}

	isEndTag := false
	if t.pos < len(t.input) && t.input[t.pos] == '/' {
		isEndTag = true
		t.pos++
	}
	tagName := t.readTagName()
	if tagName == "" {
		return Token{}, fmt.Errorf("expected tag name at position %d", t.pos)
	}
	if isEndTag {
		// HTML5 §13.2.5.8 "Tag name state": EOF in tag is a parse error;
		// the spec emits an EOF token (dropping the partial end tag) and
		// the tree-builder closes any open elements at EOF anyway. We
		// emit the end tag with the name we have — equivalent visual
		// result and slightly more permissive against truncated input
		// like `</html` (no closing '>') that real browsers also accept.
		if err := t.skipTo('>'); err != nil {
			return Token{Type: TokenEndTag, TagName: tagName}, nil
		}
		t.pos++
		return Token{Type: TokenEndTag, TagName: tagName}, nil
	}
	attributes := make(map[string]string)
	for {
		t.skipWhitespace()
		if t.pos >= len(t.input) {
			// HTML5 §13.2.5.32 "Before attribute name state" / §13.2.5.34
			// "Attribute name state": EOF in tag is a parse error. Spec
			// drops the partial start tag; we emit it with attributes
			// parsed so far so subsequent content (if any) doesn't lose
			// structural context. Matches the tree-builder's EOF closure
			// behavior in effect.
			return Token{Type: TokenStartTag, TagName: tagName, Attributes: attributes}, nil
		}
		if t.input[t.pos] == '>' {
			t.pos++
			break
		}
		// louis14 divergence (not spec / Blink): a '<' where an attribute
		// name would start closes the tag, as if its '>' were omitted, and
		// the '<' starts the next token. Blink instead starts an attribute
		// named "<…" (a parse error in the before-attribute-name state).
		if t.input[t.pos] == '<' {
			break
		}
		// '/' goes to the self-closing start tag state: '>' ends a
		// self-closing tag; anything else is a parse error reconsumed in
		// the before-attribute-name state, so the '/' never starts an
		// attribute (HTMLTokenizer kBeforeAttributeNameState /
		// kSelfClosingStartTagState, core/html/parser/html_tokenizer.cc
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if t.input[t.pos] == '/' {
			t.pos++
			if t.pos < len(t.input) && t.input[t.pos] == '>' {
				t.pos++
				return Token{Type: TokenStartTag, TagName: tagName, Attributes: attributes, SelfClosing: true}, nil
			}
			continue
		}
		name, value, err := t.readAttribute()
		if err != nil {
			return Token{}, err
		}
		// A duplicate attribute is a parse error and is dropped: the first
		// value wins (HTML §13.2.5.33).
		if _, dup := attributes[name]; !dup {
			attributes[name] = value
		}
	}
	return Token{Type: TokenStartTag, TagName: tagName, Attributes: attributes}, nil
}

func (t *Tokenizer) readTagName() string {
	start := t.pos
	// An XML name may be prefixed; louis14's HTML tokenizer ends a tag name
	// at a colon (a divergence: Blink's keeps it in the name,
	// html_tokenizer.cc:403 @ a9f50e52, :399 @ feb46ee8).
	for t.pos < len(t.input) && (isTagNameChar(t.input[t.pos]) || t.xml && t.input[t.pos] == ':') {
		t.pos++
	}
	return strings.ToLower(t.input[start:t.pos])
}

// readAttribute reads one attribute. Its name starts with whatever
// character the before-attribute-name state sees (a `"`, `'` or `=` there
// is a parse error but still starts the name; readTag handles '/' as the
// spec does, and '<' by a louis14 divergence, before calling this) and runs
// to whitespace, `/`, `=`, `>` or EOF; any other character, quotes
// included, is appended
// (HTMLTokenizer kBeforeAttributeNameState / kAttributeNameState,
// core/html/parser/html_tokenizer.cc:831-880 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; HTML §13.2.5.32-33).
func (t *Tokenizer) readAttribute() (string, string, error) {
	start := t.pos
	if t.pos < len(t.input) {
		t.pos++
	}
	for t.pos < len(t.input) && !isAttributeNameEnd(t.input[t.pos]) {
		t.pos++
	}
	name := strings.ToLower(t.input[start:t.pos])
	t.skipWhitespace()
	if t.pos >= len(t.input) || t.input[t.pos] != '=' {
		return name, "", nil
	}
	t.pos++
	t.skipWhitespace()
	value, err := t.readAttributeValue()
	if err != nil {
		return "", "", err
	}
	return name, value, nil
}

func (t *Tokenizer) readAttributeValue() (string, error) {
	if t.pos >= len(t.input) {
		return "", fmt.Errorf("expected attribute value at position %d", t.pos)
	}
	if quote := t.input[t.pos]; quote == '"' || quote == '\'' {
		// HTML5 §13.2.5.38/.39 "Attribute value (double-/single-quoted)
		// state": character references are consumed and replaced with their
		// character. Without this, &quot; inside
		// style="filter: url(&quot;data:...&quot;);" would survive into the
		// CSS parser, breaking data-URL filter references on inline elements
		// (blur-text reftest). EOF in the value is a parse error: the value
		// built so far is emitted, and the enclosing readTag loop then emits
		// the partial start tag from its own EOF branch.
		return t.decodeReferences(t.readLiteral()), nil
	}
	// An unquoted value runs to HTML whitespace or '>'
	// (kAttributeValueUnquotedState,
	// core/html/parser/html_tokenizer.cc:1012-1028 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	start := t.pos
	for t.pos < len(t.input) && !isHTMLSpace(t.input[t.pos]) && t.input[t.pos] != '>' {
		t.pos++
	}
	return t.decodeReferences(t.input[start:t.pos]), nil
}

func (t *Tokenizer) readText() (Token, error) {
	start := t.pos
	for t.pos < len(t.input) && t.input[t.pos] != '<' {
		t.pos++
	}
	// raw is never empty: NextToken calls readText only at a character
	// that is not '<'.
	raw := t.input[start:t.pos]
	// Return both normalized and raw text. The parser decides which to use
	// based on context (e.g., <pre> elements need raw whitespace preserved).
	return Token{
		Type:    TokenText,
		Text:    t.decodeReferences(normalizeWhitespace(raw)),
		RawText: t.decodeReferences(raw),
	}, nil
}

// normalizeWhitespace collapses each run of HTML whitespace to a single
// space, runs at the ends included. This is important for inline flow:
// "text <em>word</em> more" must keep the spaces between the text nodes and
// the inline element.
//
// Only isHTMLSpace bytes collapse. Every byte of a character above ASCII
// passes through (exact for UTF-8, where such bytes are all 0x80 or more),
// so a no-break space and an ideographic space stay as written.
//
// louis14 divergence: Blink's tokenizer collapses nothing; its layout
// collapses space, tab, LF and CR (Character::IsCollapsibleSpace,
// platform/text/character.h:150-153 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func normalizeWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := false
	for i := 0; i < len(s); i++ {
		space := isHTMLSpace(s[i])
		if !space {
			b.WriteByte(s[i])
		} else if !inSpace {
			b.WriteByte(' ')
		}
		inSpace = space
	}
	return b.String()
}

// skipWhitespace skips HTML whitespace (Blink's SkipWhitespaces over
// IsTokenizerWhitespace, core/html/parser/markup_tokenizer_inlines.h:38-40
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, plus CR: Blink's input
// preprocessor has already made each CR an LF, louis14 has no such step).
func (t *Tokenizer) skipWhitespace() {
	for t.pos < len(t.input) && isHTMLSpace(t.input[t.pos]) {
		t.pos++
	}
}

func (t *Tokenizer) skipTo(target byte) error {
	for t.pos < len(t.input) && t.input[t.pos] != target {
		t.pos++
	}
	if t.pos >= len(t.input) {
		return fmt.Errorf("expected '%c' but reached EOF", target)
	}
	return nil
}

// ReadRawUntil reads the content of a raw text or RCDATA element (<script>,
// <style>, <title>, <noscript>), where '<' starts no tag, up to its end tag,
// and consumes the end tag: `</endTag` in any case, followed by white
// space, `/` or `>`, through the next `>`. That is the tokenizer's
// "appropriate end tag" (HTML §13.2.5.11-13.2.5.17; HTMLTokenizer's RCDATA
// / RAWTEXT / script-data end tag name states, core/html/parser/
// html_tokenizer.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b — the file
// is not in louis14's Blink cache): `</titlex>` is content, `</title >`
// and `</title foo>` end the element. Without an end tag the content runs
// to the end of the input. In XML an end tag inside a comment or a CDATA
// section is content.
func (t *Tokenizer) ReadRawUntil(endTag string) string {
	needle := "</" + endTag
	start := t.pos
	for ; t.pos+len(needle) < len(t.input); t.pos++ {
		if t.xml {
			if next := t.skipXMLLiteral(t.pos); next > t.pos {
				t.pos = next - 1 // the loop's increment
				continue
			}
		}
		after := t.pos + len(needle)
		if c := t.input[after]; !strings.EqualFold(t.input[t.pos:after], needle) || !isHTMLSpace(c) && c != '/' && c != '>' {
			continue
		}
		content := t.input[start:t.pos]
		if end := strings.IndexByte(t.input[after:], '>'); end >= 0 {
			t.pos = after + end + 1
		} else {
			t.pos = len(t.input)
		}
		return content
	}
	content := t.input[start:]
	t.pos = len(t.input)
	return content
}

func isTagNameChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
}

// isAttributeNameEnd reports whether c ends an attribute name: HTML
// whitespace, `/`, `=` or `>`, the characters kAttributeNameState leaves the
// name on (core/html/parser/html_tokenizer.cc:858-881 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The quotes and `<` that
// ScanFlags::kAttributeNameSpecial (:80-81) also stops on are parse errors
// that stay in the name (:889-894).
func isAttributeNameEnd(c byte) bool {
	return isHTMLSpace(c) || c == '/' || c == '=' || c == '>'
}

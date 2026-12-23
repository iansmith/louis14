package html

import (
	gohtml "html"
	"regexp"
	"strings"
)

// The entities an XML document type's internal subset declares. Blink has
// libxml2 read the declarations (sax.entityDecl = xmlSAX2EntityDecl,
// XMLDocumentParser::InitializeParserContext,
// core/xml/parser/xml_document_parser.cc:1744 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1858 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and substitute the references
// (XML_PARSE_NOENT, XMLParserContext::CreateMemoryParser, :835 @ a9f50e52,
// :856 @ feb46ee8). louis14 has no libxml2, so this follows XML 1.0 itself.
// Neither external nor parameter entities are read, and markup in an entity's
// text stays text.

// maxEntityExpansion bounds the references and bytes that one document's
// entities may expand to, against entities defined in terms of one another
// (louis14's own limit).
const maxEntityExpansion = 10 << 20

var characterReference = regexp.MustCompile(`&#(?:[0-9]+|x[0-9a-fA-F]+);`)

// readDoctype consumes an XML document type declaration, from its "!", and
// declares the entities of its internal subset (XML 1.0 §2.8, §4.2).
func (t *Tokenizer) readDoctype() {
	inSubset := false
	for t.pos < len(t.input) {
		if inSubset {
			if end := t.skipXMLLiteral(t.pos); end != t.pos {
				t.pos = end
				continue
			}
			if instruction, ok := strings.CutPrefix(t.input[t.pos:], "<?"); ok {
				_, rest, _ := strings.Cut(instruction, "?>")
				t.pos = len(t.input) - len(rest)
				continue
			}
			if strings.HasPrefix(t.input[t.pos:], "<!ENTITY") {
				t.pos += len("<!ENTITY")
				t.declareEntity()
				continue
			}
		}
		switch t.input[t.pos] {
		case '"', '\'':
			t.readLiteral()
			continue
		case '[':
			inSubset = true
		case ']':
			inSubset = false
		case '>':
			if !inSubset {
				t.pos++
				return
			}
		}
		t.pos++
	}
}

// readLiteral consumes the quoted literal at pos and returns what is between
// its quotes; one that is not closed takes the rest of the input.
func (t *Tokenizer) readLiteral() string {
	literal, rest, _ := strings.Cut(t.input[t.pos+1:], t.input[t.pos:t.pos+1])
	t.pos = len(t.input) - len(rest)
	return literal
}

// declareEntity reads on from an "<!ENTITY", declaring a general entity whose
// text is given there. The first declaration of a name binds (XML 1.0 §4.2).
func (t *Tokenizer) declareEntity() {
	t.skipWhitespace()
	start := t.pos
	for t.pos < len(t.input) && !isHTMLSpace(t.input[t.pos]) && !strings.ContainsRune(`"'>`, rune(t.input[t.pos])) {
		t.pos++
	}
	name := t.input[start:t.pos]
	t.skipWhitespace()
	if name == "%" || t.pos >= len(t.input) || t.input[t.pos] != '"' && t.input[t.pos] != '\'' {
		return // a parameter entity, or an external one
	}
	// The replacement text has the literal's character references decoded;
	// its entity references wait until it is used (XML 1.0 §4.5).
	text := characterReference.ReplaceAllStringFunc(t.readLiteral(), gohtml.UnescapeString)
	if _, declared := t.entities[name]; declared {
		return
	}
	if t.entities == nil {
		t.entities = make(map[string]string)
	}
	t.entities[name] = text
}

// decodeReferences replaces the references in s, character data or an
// attribute value: character references, HTML's named ones, and those to the
// document's declared entities.
func (t *Tokenizer) decodeReferences(s string) string {
	if len(t.entities) == 0 || strings.IndexByte(s, '&') < 0 {
		return gohtml.UnescapeString(s)
	}
	var b strings.Builder
	t.expandEntities(&b, s, make(map[string]bool))
	return b.String()
}

// expandEntities writes s to b with its references decoded. A reference to an
// entity that is already being expanded is left as written, as is every one
// once the document has reached maxEntityExpansion.
func (t *Tokenizer) expandEntities(b *strings.Builder, s string, open map[string]bool) {
	written := 0
	for pos := 0; ; {
		amp := strings.IndexByte(s[pos:], '&')
		if amp < 0 {
			break
		}
		amp += pos
		pos = amp + 1
		end := strings.IndexAny(s[pos:], ";&")
		if end < 0 || s[pos+end] != ';' {
			continue
		}
		name := s[pos : pos+end]
		text, declared := t.entities[name]
		if !declared || open[name] || t.expanded >= maxEntityExpansion {
			continue
		}
		b.WriteString(gohtml.UnescapeString(s[written:amp]))
		t.expanded += 1 + len(text)
		open[name] = true
		t.expandEntities(b, text, open)
		delete(open, name)
		pos += len(name) + 1
		written = pos
	}
	b.WriteString(gohtml.UnescapeString(s[written:]))
}

package html

import "strings"

// NamesMap is a parsed exportparts attribute: for each part name of a shadow
// tree, the names it has in the host's tree scope. Mirrors NamesMap
// (core/dom/names_map.h, names_map.cc:23-250 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type NamesMap struct {
	data map[string][]string
}

// NewNamesMap parses a comma-separated list of part mappings, each a name or
// two names with a colon between them. An invalid mapping is left out.
func NewNamesMap(source string) *NamesMap {
	m := &NamesMap{data: map[string][]string{}}
	for mapping := range strings.SplitSeq(source, ",") {
		key, value, mapped := strings.Cut(mapping, ":")
		keys, values := SpaceSplitString(key), SpaceSplitString(value)
		if !mapped {
			values = keys
		}
		if len(keys) == 1 && len(values) == 1 && !strings.Contains(values[0], ":") {
			m.data[keys[0]] = append(m.data[keys[0]], values[0])
		}
	}
	return m
}

// Get returns the names key is exported under.
func (m *NamesMap) Get(key string) []string {
	return m.data[key]
}

// ClassNames returns the names in n's class attribute, repeated ones too
// (Element::ClassNames has them once, core/dom/element.h:2852 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) ClassNames() []string {
	return SpaceSplitString(n.Attributes["class"])
}

// PartNames returns the names in n's part attribute (Element::GetPart).
func (n *Node) PartNames() []string {
	return SpaceSplitString(n.Attributes["part"])
}

// PartNamesMap returns the part names that n, a shadow host, exports from its
// shadow tree, nil when it exports none (Element::HasPartNamesMap,
// core/dom/element.cc:12721-12731 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) PartNamesMap() *NamesMap {
	if m := NewNamesMap(n.Attributes["exportparts"]); len(m.data) > 0 {
		return m
	}
	return nil
}

// SpaceSplitString returns the names in s, which HTML whitespace separates,
// repeated ones too (blink::SpaceSplitString has them once).
func SpaceSplitString(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r < 0x80 && isHTMLSpace(byte(r)) })
}

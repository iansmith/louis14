package css

import "strings"

// MediaQuerySet is blink::MediaQuerySet
// (third_party/blink/renderer/core/css/media_list.h, media_list.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a parsed media query list,
// the prelude of an @media rule or the media queries of an @import. A set
// with no queries is what an empty list parses to, and matches.
//
// Not ported: MediaQuerySet::Create (callers parse with
// ParseMediaQuerySet, which gives the same empty set for an empty string),
// CopyAndAdd / CopyAndRemove and the MediaList CSSOM wrapper, which
// louis14's CSSOM does not expose.
type MediaQuerySet struct {
	queries []*MediaQuery
}

// QueryVector mirrors MediaQuerySet::QueryVector.
func (s *MediaQuerySet) QueryVector() []*MediaQuery { return s.queries }

// MediaText mirrors MediaQuerySet::MediaText (media_list.cc:148-161),
// https://drafts.csswg.org/cssom/#serialize-a-list-of-media-queries.
func (s *MediaQuerySet) MediaText() string {
	texts := make([]string, len(s.queries))
	for i, query := range s.queries {
		texts[i] = query.CssText()
	}
	return strings.Join(texts, ", ")
}

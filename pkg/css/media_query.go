package css

import "strings"

// MediaQueryRestrictorType is blink::MediaQuery::RestrictorType
// (third_party/blink/renderer/core/css/media_query.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type MediaQueryRestrictorType uint8

const (
	RestrictorOnly MediaQueryRestrictorType = iota
	RestrictorNot
	RestrictorNone
)

// mediaTypeAll is blink::media_type_names::kAll.
const mediaTypeAll = "all"

// MediaQuery is blink::MediaQuery
// (third_party/blink/renderer/core/css/media_query.h, media_query.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): one query of a media query
// list — a restrictor, a media type and an optional condition.
type MediaQuery struct {
	mediaType  string
	expNode    ConditionalExpNode
	restrictor MediaQueryRestrictorType
}

// NewMediaQuery mirrors MediaQuery::MediaQuery(RestrictorType, String,
// const ConditionalExpNode*) (media_query.cc). The media type is
// stored ASCII-lower-cased. expNode is nil for a query with no condition.
func NewMediaQuery(restrictor MediaQueryRestrictorType, mediaType string, expNode ConditionalExpNode) *MediaQuery {
	return &MediaQuery{mediaType: asciiToLower(mediaType), expNode: expNode, restrictor: restrictor}
}

// mediaQueryCreateNotAll mirrors MediaQuery::CreateNotAll
// (media_query.cc:76-79): the query an invalid query is replaced with.
func mediaQueryCreateNotAll() *MediaQuery {
	return NewMediaQuery(RestrictorNot, mediaTypeAll, nil)
}

// Restrictor mirrors MediaQuery::Restrictor.
func (q *MediaQuery) Restrictor() MediaQueryRestrictorType { return q.restrictor }

// ExpNode mirrors MediaQuery::ExpNode.
func (q *MediaQuery) ExpNode() ConditionalExpNode { return q.expNode }

// MediaType mirrors MediaQuery::MediaType.
func (q *MediaQuery) MediaType() string { return q.mediaType }

// CssText mirrors MediaQuery::CssText / MediaQuery::Serialize
// (media_query.cc:43-74), https://drafts.csswg.org/cssom/#serialize-a-media-query.
// The media type is written as it is, without SerializeIdentifier's
// escaping; Blink also caches the text.
func (q *MediaQuery) CssText() string {
	var result strings.Builder
	switch q.restrictor {
	case RestrictorOnly:
		result.WriteString("only ")
	case RestrictorNot:
		result.WriteString("not ")
	}
	if q.expNode == nil {
		result.WriteString(q.mediaType)
		return result.String()
	}
	if q.mediaType != mediaTypeAll || q.restrictor != RestrictorNone {
		result.WriteString(q.mediaType)
		result.WriteString(" and ")
	}
	result.WriteString(serializeConditionalExpNode(q.expNode))
	return result.String()
}

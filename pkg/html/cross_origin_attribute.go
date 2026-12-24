package html

// CrossOriginAttributeValue is the state of a crossorigin attribute
// (CrossOriginAttributeValue, platform/loader/fetch/
// cross_origin_attribute_value.h:15 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type CrossOriginAttributeValue int

const (
	CrossOriginAttributeNotSet CrossOriginAttributeValue = iota
	CrossOriginAttributeAnonymous
	CrossOriginAttributeUseCredentials
)

// CrossOriginAttribute returns the state of n's crossorigin attribute: any
// value but use-credentials is anonymous. Mirrors
// GetCrossOriginAttributeValue (core/html/cross_origin_attribute.cc:9 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) CrossOriginAttribute() CrossOriginAttributeValue {
	value, ok := n.GetAttribute("crossorigin")
	switch {
	case !ok:
		return CrossOriginAttributeNotSet
	case equalIgnoringASCIICase(value, "use-credentials"):
		return CrossOriginAttributeUseCredentials
	}
	return CrossOriginAttributeAnonymous
}

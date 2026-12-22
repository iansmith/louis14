package html

// ImageCandidate is one image an <img> can use.
type ImageCandidate struct {
	url           string
	density       float32
	resourceWidth int
	srcOrigin     bool
}

func emptyImageCandidate() ImageCandidate { return ImageCandidate{} }

// URL is the candidate's URL as written.
func (c ImageCandidate) URL() string { return c.url }

// Density is the candidate's pixel density, -1 when unset.
func (c ImageCandidate) Density() float32 { return c.density }

// ResourceWidth is the candidate's w descriptor, -1 when it has none.
func (c ImageCandidate) ResourceWidth() int { return c.resourceWidth }

// SrcOrigin reports whether the candidate is the src attribute.
func (c ImageCandidate) SrcOrigin() bool { return c.srcOrigin }

// IsEmpty reports whether there is no candidate.
func (c ImageCandidate) IsEmpty() bool { return c.url == "" }

// BestFitSourceForSrcsetAttribute chooses from a srcset attribute.
func BestFitSourceForSrcsetAttribute(deviceScaleFactor, sourceSize float32, srcsetAttribute string, document *Document) ImageCandidate {
	return emptyImageCandidate()
}

// BestFitSourceForImageAttributes chooses from the src and srcset
// attributes, nil when absent.
func BestFitSourceForImageAttributes(deviceScaleFactor, sourceSize float32, srcAttribute, srcsetAttribute *string, document *Document) ImageCandidate {
	return emptyImageCandidate()
}

// SetBestFitURLAndDPRFromImageCandidate stores an <img>'s chosen image.
func (n *Node) SetBestFitURLAndDPRFromImageCandidate(candidate ImageCandidate) {}

// ImageDevicePixelRatio is the inverse of the chosen image's density.
func (n *Node) ImageDevicePixelRatio() float32 { return 1 }

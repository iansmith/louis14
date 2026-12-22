package html

// The srcset attribute's parser and the choice among its candidates. Mirrors
// core/html/parser/html_srcset_parser.{h,cc} as of Chrome 159
// (feb46ee808abee961e9321277b70b55697d3f8ad). Its two-dimensional source
// sizes (SrcsetTwoDimensionalSizes, experimental there) are not ported, so the
// source size is one width, as at a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
// Blink's console warnings for dropped candidates are not ported.

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// uninitializedDescriptor is Blink's kUninitializedDescriptor.
const uninitializedDescriptor = -1

// ImageCandidate is one image an <img> can use (Blink ImageCandidate).
type ImageCandidate struct {
	url           string
	density       float32
	resourceWidth int
	srcOrigin     bool
}

// emptyImageCandidate is Blink's default ImageCandidate, "no image".
func emptyImageCandidate() ImageCandidate {
	return ImageCandidate{density: 1, resourceWidth: uninitializedDescriptor}
}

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

// srcImageCandidate is the candidate the src attribute stands for.
func srcImageCandidate(src string) ImageCandidate {
	return ImageCandidate{url: src, density: uninitializedDescriptor, resourceWidth: uninitializedDescriptor, srcOrigin: true}
}

// tokenizeDescriptors splits the descriptors of the candidate starting at
// position, and returns them with the position after the candidate (Blink
// TokenizeDescriptors). Spaces inside parentheses do not split.
func tokenizeDescriptors(attribute string, position int) (descriptors []string, end int) {
	const (
		tokenStart = iota
		inParenthesis
		afterToken
	)
	state := tokenStart
	start := position // of the current descriptor; -1 when there is none
	appendDescriptor := func(to int) {
		if start >= 0 && to > start {
			descriptors = append(descriptors, attribute[start:to])
		}
		start = -1
	}
	appendCharacter := func(at int) {
		if start < 0 {
			start = at
		}
	}
	for ; ; position++ {
		eof := position >= len(attribute)
		switch state {
		case tokenStart:
			switch {
			case eof:
				appendDescriptor(len(attribute))
				return descriptors, position
			case attribute[position] == ',':
				appendDescriptor(position)
				return descriptors, position + 1
			case isHTMLSpace(attribute[position]):
				appendDescriptor(position)
				start = position + 1
				state = afterToken
			case attribute[position] == '(':
				appendCharacter(position)
				state = inParenthesis
			default:
				appendCharacter(position)
			}
		case inParenthesis:
			if eof {
				appendDescriptor(len(attribute))
				return descriptors, position
			}
			if attribute[position] == ')' {
				appendCharacter(position + 1)
				state = tokenStart
			} else {
				appendCharacter(position)
			}
		case afterToken:
			if eof {
				return descriptors, position
			}
			if !isHTMLSpace(attribute[position]) {
				state = tokenStart
				start = position
				position--
			}
		}
	}
}

// validFloatingPointNumber is HTML's "valid floating-point number"
// (ParseToDecimalForNumberType, html_parser_idioms.cc:73 @ a9f50e52): no
// leading "+", and digits after any ".".
var validFloatingPointNumber = regexp.MustCompile(`^-?([0-9]+(\.[0-9]+)?|\.[0-9]+)([eE][-+]?[0-9]+)?$`)

// parsePositiveDescriptorInt is the value of a w or h descriptor, which must
// be a valid non-negative integer above zero (DescriptorToken::ToInt).
func parsePositiveDescriptorInt(s string) (int, bool) {
	v, err := strconv.ParseUint(s, 10, 31)
	return int(v), err == nil && v > 0
}

// parseDensityDescriptor is the value of an x descriptor, a non-negative
// valid floating-point number (DescriptorToken::ToFloat).
func parseDensityDescriptor(s string) (float32, bool) {
	if !validFloatingPointNumber.MatchString(s) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return float32(v) + 0, true // -0 becomes +0
}

// parseDescriptors fills candidate from its descriptors, and reports whether
// they are valid (Blink ParseDescriptors). The h descriptor is only checked.
func parseDescriptors(descriptors []string, candidate *ImageCandidate) bool {
	hasDensity, hasWidth, hasHeight := false, false, false
	for _, descriptor := range descriptors {
		value := descriptor[:len(descriptor)-1]
		switch descriptor[len(descriptor)-1] {
		case 'w':
			width, ok := parsePositiveDescriptorInt(value)
			if hasDensity || hasWidth || !ok {
				return false
			}
			candidate.resourceWidth, hasWidth = width, true
		case 'h':
			_, ok := parsePositiveDescriptorInt(value)
			if hasDensity || hasHeight || !ok {
				return false
			}
			hasHeight = true
		case 'x':
			density, ok := parseDensityDescriptor(value)
			if hasDensity || hasHeight || hasWidth || !ok {
				return false
			}
			candidate.density, hasDensity = density, true
		default:
			return false
		}
	}
	return !hasHeight || hasWidth
}

// parseImageCandidatesFromSrcsetAttribute is Blink
// ParseImageCandidatesFromSrcsetAttribute
// (http://picture.responsiveimages.org/#parse-srcset-attr).
func parseImageCandidatesFromSrcsetAttribute(attribute string) []ImageCandidate {
	var candidates []ImageCandidate
	for position := 0; ; {
		// Splitting loop: skip spaces and commas.
		for position < len(attribute) && (isHTMLSpace(attribute[position]) || attribute[position] == ',') {
			position++
		}
		if position == len(attribute) {
			return candidates
		}
		start := position
		for position < len(attribute) && !isHTMLSpace(attribute[position]) {
			position++
		}
		candidate := ImageCandidate{url: attribute[start:position], density: uninitializedDescriptor, resourceWidth: uninitializedDescriptor}
		if strings.HasSuffix(candidate.url, ",") {
			// A URL ending in commas has no descriptors.
			candidate.url = strings.TrimRight(candidate.url, ",")
		} else {
			for position < len(attribute) && isHTMLSpace(attribute[position]) {
				position++
			}
			var descriptors []string
			descriptors, position = tokenizeDescriptors(attribute, position)
			if !parseDescriptors(descriptors, &candidate) {
				continue
			}
		}
		candidates = append(candidates, candidate)
	}
}

// selectionLogic is Blink SelectionLogic with SrcsetSelectionMatchesImageSet
// (stable at 159): the first candidate at least as dense as the device, else
// the densest. candidates is sorted by density and not empty.
func selectionLogic(candidates []ImageCandidate, deviceScaleFactor float32) int {
	i := 0
	for ; i < len(candidates)-1; i++ {
		if candidates[i].density >= deviceScaleFactor {
			return i
		}
	}
	return i
}

// avoidDownloadIfHigherDensityResourceIsInCache is Blink
// AvoidDownloadIfHigherDensityResourceIsInCache: a denser candidate that costs
// no download replaces the winner. louis14 has no MemoryCache to ask, so only
// data: URLs count.
func avoidDownloadIfHigherDensityResourceIsInCache(candidates []ImageCandidate, winner int, document *Document) int {
	if document == nil {
		return winner
	}
	for i := len(candidates) - 1; i > winner; i-- {
		url := stripLeadingAndTrailingHTMLSpaces(candidates[i].url)
		if len(url) >= len("data:") && strings.EqualFold(url[:len("data:")], "data:") {
			return i
		}
	}
	return winner
}

// pickBestImageCandidate is Blink PickBestImageCandidate. It sets the
// densities of candidates and reorders them.
func pickBestImageCandidate(deviceScaleFactor, sourceSize float32, candidates []ImageCandidate, document *Document) ImageCandidate {
	const defaultDensityValue = 1
	if len(candidates) == 0 {
		return emptyImageCandidate()
	}
	// http://picture.responsiveimages.org/#normalize-source-densities
	ignoreSrc := false
	for i := range candidates {
		if c := &candidates[i]; c.resourceWidth > 0 {
			c.density = float32(c.resourceWidth) / sourceSize
			ignoreSrc = true
		} else if c.density < 0 {
			c.density = defaultDensityValue
		}
	}
	slices.SortStableFunc(candidates, func(a, b ImageCandidate) int { return cmp.Compare(a.density, b.density) })

	deduped := make([]ImageCandidate, 0, len(candidates))
	prevDensity := float32(uninitializedDescriptor)
	for _, c := range candidates {
		if c.density != prevDensity && (!ignoreSrc || !c.srcOrigin) {
			deduped = append(deduped, c)
		}
		prevDensity = c.density
	}

	winner := selectionLogic(deduped, deviceScaleFactor)
	winner = avoidDownloadIfHigherDensityResourceIsInCache(deduped, winner, document)
	// Of equally dense candidates, the earliest (step 16). Blink keeps this
	// although its dedup above already leaves one of each density.
	for winner > 0 && deduped[winner-1].density == deduped[winner].density {
		winner--
	}
	return deduped[winner]
}

// BestFitSourceForSrcsetAttribute chooses from a srcset attribute, for a
// <source>. document is nil when there is none.
func BestFitSourceForSrcsetAttribute(deviceScaleFactor, sourceSize float32, srcsetAttribute string, document *Document) ImageCandidate {
	return pickBestImageCandidate(deviceScaleFactor, sourceSize, parseImageCandidatesFromSrcsetAttribute(srcsetAttribute), document)
}

// BestFitSourceForImageAttributes chooses from an <img>'s src and srcset
// attributes, nil when absent.
func BestFitSourceForImageAttributes(deviceScaleFactor, sourceSize float32, srcAttribute, srcsetAttribute *string, document *Document) ImageCandidate {
	if srcsetAttribute == nil {
		if srcAttribute == nil {
			return emptyImageCandidate()
		}
		return srcImageCandidate(*srcAttribute)
	}
	candidates := parseImageCandidatesFromSrcsetAttribute(*srcsetAttribute)
	if srcAttribute != nil && *srcAttribute != "" {
		candidates = append(candidates, srcImageCandidate(*srcAttribute))
	}
	return pickBestImageCandidate(deviceScaleFactor, sourceSize, candidates, document)
}

// bestFitImage is an <img>'s selected image: HTMLImageElement's
// best_fit_image_url_ and image_device_pixel_ratio_.
type bestFitImage struct {
	url              string
	devicePixelRatio float32
}

// SetBestFitURLAndDPRFromImageCandidate stores an <img>'s chosen image
// (HTMLImageElement::SetBestFitURLAndDPRFromImageCandidate,
// html_image_element.cc:288 @ feb46ee8). A candidate without a density keeps
// the old ratio.
func (n *Node) SetBestFitURLAndDPRFromImageCandidate(candidate ImageCandidate) {
	ratio := n.ImageDevicePixelRatio()
	if candidate.density >= 0 {
		ratio = 1 / candidate.density
	}
	selected := bestFitImage{url: candidate.url, devicePixelRatio: ratio}
	if n.bestFit == nil || *n.bestFit != selected {
		n.bestFit = &selected // selection repeats on every style pass
	}
}

// ImageDevicePixelRatio is what an <img>'s natural size is multiplied by: the
// inverse of the chosen image's density.
func (n *Node) ImageDevicePixelRatio() float32 {
	if n.bestFit == nil {
		return 1
	}
	return n.bestFit.devicePixelRatio
}

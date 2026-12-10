package fontselection

// FontSelectionAlgorithm is Blink's FontSelectionAlgorithm
// (font_selection_algorithm.h:34-58): the CSS Fonts font-style-matching
// distances of a face from a request, given the bounds of all the family's
// faces.
type FontSelectionAlgorithm struct {
	request            FontSelectionRequest
	capabilitiesBounds FontSelectionCapabilities
}

// NewFontSelectionAlgorithm is FontSelectionAlgorithm's constructor
// (font_selection_algorithm.h:38-40). capabilitiesBounds is the expansion of
// every candidate's capabilities.
func NewFontSelectionAlgorithm(request FontSelectionRequest, capabilitiesBounds FontSelectionCapabilities) FontSelectionAlgorithm {
	return FontSelectionAlgorithm{request: request, capabilitiesBounds: capabilitiesBounds}
}

// DistanceResult is FontSelectionAlgorithm::DistanceResult
// (font_selection_algorithm.h:46-49): how far a face is from the request on
// one axis, and the value of the axis the face would be used at.
type DistanceResult struct {
	Distance, Value FontSelectionValue
}

// StretchDistance is FontSelectionAlgorithm::StretchDistance
// (font_selection_algorithm.cc:30-51).
func (a FontSelectionAlgorithm) StretchDistance(capabilities FontSelectionCapabilities) DistanceResult {
	width := capabilities.Width
	if width.Includes(a.request.Width) {
		return DistanceResult{0, a.request.Width}
	}

	if a.request.Width > NormalWidthValue {
		if width.Minimum > a.request.Width {
			return DistanceResult{width.Minimum - a.request.Width, width.Minimum}
		}
		threshold := max(a.request.Width, a.capabilitiesBounds.Width.Maximum)
		return DistanceResult{threshold - width.Maximum, width.Maximum}
	}

	if width.Maximum < a.request.Width {
		return DistanceResult{a.request.Width - width.Maximum, width.Maximum}
	}
	threshold := min(a.request.Width, a.capabilitiesBounds.Width.Minimum)
	return DistanceResult{width.Minimum - threshold, width.Minimum}
}

// StyleDistance is FontSelectionAlgorithm::StyleDistance
// (font_selection_algorithm.cc:53-96).
func (a FontSelectionAlgorithm) StyleDistance(capabilities FontSelectionCapabilities) DistanceResult {
	slope := capabilities.Slope
	if slope.Includes(a.request.Slope) {
		return DistanceResult{0, a.request.Slope}
	}

	if a.request.Slope >= ItalicThreshold {
		if slope.Minimum > a.request.Slope {
			return DistanceResult{slope.Minimum - a.request.Slope, slope.Minimum}
		}
		threshold := max(a.request.Slope, a.capabilitiesBounds.Slope.Maximum)
		return DistanceResult{threshold - slope.Maximum, slope.Maximum}
	}

	if a.request.Slope >= 0 {
		if slope.Maximum >= 0 && slope.Maximum < a.request.Slope {
			return DistanceResult{a.request.Slope - slope.Maximum, slope.Maximum}
		}
		if slope.Minimum > a.request.Slope {
			return DistanceResult{slope.Minimum, slope.Minimum}
		}
		threshold := max(a.request.Slope, a.capabilitiesBounds.Slope.Maximum)
		return DistanceResult{threshold - slope.Maximum, slope.Maximum}
	}

	if a.request.Slope > -ItalicThreshold {
		if slope.Minimum > a.request.Slope && slope.Minimum <= 0 {
			return DistanceResult{slope.Minimum - a.request.Slope, slope.Minimum}
		}
		if slope.Maximum < a.request.Slope {
			return DistanceResult{-slope.Maximum, slope.Maximum}
		}
		threshold := min(a.request.Slope, a.capabilitiesBounds.Slope.Minimum)
		return DistanceResult{slope.Minimum - threshold, slope.Minimum}
	}

	if slope.Maximum < a.request.Slope {
		return DistanceResult{a.request.Slope - slope.Maximum, slope.Maximum}
	}
	threshold := min(a.request.Slope, a.capabilitiesBounds.Slope.Minimum)
	return DistanceResult{slope.Minimum - threshold, slope.Minimum}
}

// WeightDistance is FontSelectionAlgorithm::WeightDistance
// (font_selection_algorithm.cc:98-135).
func (a FontSelectionAlgorithm) WeightDistance(capabilities FontSelectionCapabilities) DistanceResult {
	weight := capabilities.Weight
	if weight.Includes(a.request.Weight) {
		return DistanceResult{0, a.request.Weight}
	}

	if a.request.Weight >= LowerWeightSearchThreshold && a.request.Weight <= UpperWeightSearchThreshold {
		if weight.Minimum > a.request.Weight && weight.Minimum <= UpperWeightSearchThreshold {
			return DistanceResult{weight.Minimum - a.request.Weight, weight.Minimum}
		}
		if weight.Maximum < a.request.Weight {
			return DistanceResult{UpperWeightSearchThreshold - weight.Maximum, weight.Maximum}
		}
		threshold := min(a.request.Weight, a.capabilitiesBounds.Weight.Minimum)
		return DistanceResult{weight.Minimum - threshold, weight.Minimum}
	}

	if a.request.Weight < LowerWeightSearchThreshold {
		if weight.Maximum < a.request.Weight {
			return DistanceResult{a.request.Weight - weight.Maximum, weight.Maximum}
		}
		threshold := min(a.request.Weight, a.capabilitiesBounds.Weight.Minimum)
		return DistanceResult{weight.Minimum - threshold, weight.Minimum}
	}

	if weight.Minimum > a.request.Weight {
		return DistanceResult{weight.Minimum - a.request.Weight, weight.Minimum}
	}
	threshold := max(a.request.Weight, a.capabilitiesBounds.Weight.Maximum)
	return DistanceResult{threshold - weight.Maximum, weight.Maximum}
}

// IsBetterMatchForRequest is
// FontSelectionAlgorithm::IsBetterMatchForRequest
// (font_selection_algorithm.cc:137-159): width decides first, then slope,
// then weight.
func (a FontSelectionAlgorithm) IsBetterMatchForRequest(firstCapabilities, secondCapabilities FontSelectionCapabilities) bool {
	stretchDistanceFirst := a.StretchDistance(firstCapabilities).Distance
	stretchDistanceSecond := a.StretchDistance(secondCapabilities).Distance
	if stretchDistanceFirst < stretchDistanceSecond {
		return true
	}
	if stretchDistanceFirst > stretchDistanceSecond {
		return false
	}

	styleDistanceFirst := a.StyleDistance(firstCapabilities).Distance
	styleDistanceSecond := a.StyleDistance(secondCapabilities).Distance
	if styleDistanceFirst < styleDistanceSecond {
		return true
	}
	if styleDistanceFirst > styleDistanceSecond {
		return false
	}

	weightDistanceFirst := a.WeightDistance(firstCapabilities).Distance
	weightDistanceSecond := a.WeightDistance(secondCapabilities).Distance
	return weightDistanceFirst < weightDistanceSecond
}

// BestMatch returns the index of the capabilities that best serve request,
// -1 for none. It is the selection loop of
// FontFaceCache::FontSelectionQueryResult::GetOrCreate
// (third_party/blink/renderer/core/css/font_face_cache.cc:227-260 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the bounds are the expansion
// of every candidate, starting from a default-constructed
// FontSelectionCapabilities (:242-245), and a candidate replaces the
// current choice only when it IsBetterMatchForRequest (:249-258).
//
// Blink walks a hash map there, so which of several equally good
// candidates it keeps depends on their hashes; here it is the first in
// candidates' order.
func BestMatch(request FontSelectionRequest, candidates []FontSelectionCapabilities) int {
	var allFacesBoundaries FontSelectionCapabilities
	for _, c := range candidates {
		allFacesBoundaries.Expand(c)
	}
	algorithm := NewFontSelectionAlgorithm(request, allFacesBoundaries)
	best := -1
	for i, c := range candidates {
		if best < 0 || algorithm.IsBetterMatchForRequest(c, candidates[best]) {
			best = i
		}
	}
	return best
}

package layout

import "testing"

// The min-content, max-content and fit-content min and max widths of an
// aspect-ratio box resolve, in layout as in its contribution, against the
// sizes its ratio transfers: both ask min_max_sizes_func(kContent)
// (ResolveInlineLengthInternal, length_utils.cc:112-114 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
// feb46ee808abee961e9321277b70b55697d3f8ad), which
// BlockNode::ComputeMinMaxSizes answers from the ratio (block_node.cc:1030-1041
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :1027-1038 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Rects from Chrome 158 headless.
func TestLayoutKeywordLimitsOfRatioBox(t *testing.T) {
	// The container is the block around the ratio box, not a flex container.
	const block = "display:block;"
	const minMaxContent = "width:10px;min-width:max-content;height:20px"
	wrapped := func(name, style, text string, w, h float64) flexFollowerCase {
		return shrinkWrappedCase(name, block, followedRatioItem(style, text), w, h)
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		wrapped("min-width max-content", minMaxContent, "XXXXXXXX", 40, 20),
		wrapped("min-width min-content", "width:10px;min-width:min-content;height:20px", "XXXXXXXX", 40, 20),
		wrapped("min-width fit-content", "width:10px;min-width:fit-content;height:20px", "XXXXXXXX", 40, 20),
		wrapped("max-width max-content", "width:100px;max-width:max-content;height:20px", "XX", 40, 20),
		wrapped("max-width min-content", "width:100px;max-width:min-content;height:20px", "XX XXXXXXXX", 40, 20),
		wrapped("max-width fit-content", "width:100px;max-width:fit-content;height:20px", "XX", 40, 20),
		wrapped("min-height transferred", "width:10px;min-height:30px;min-width:max-content", "XX", 60, 30),
		wrapped("max-height transferred", "width:100px;max-height:15px;max-width:max-content", "XXXXXXXX", 30, 15),
		{"block wider than the box", block + "width:200px", followedRatioItem(minMaxContent, "XXXXXXXX"),
			fragRect{0, 0, 200, 20}, fragRect{0, 0, 40, 20}, fragRect{200, 0, 10, 10}},
	})
}

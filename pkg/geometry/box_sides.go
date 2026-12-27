package geometry

// LogicalBoxSides tells, for each logical side of a box, whether something
// pertains to it. The zero value is no side at all, where Blink's default is
// every side. Mirrors Blink's LogicalBoxSides
// (core/layout/geometry/box_sides.h:20-49 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type LogicalBoxSides struct {
	InlineStart, InlineEnd, BlockStart, BlockEnd bool
}

// ToPhysical returns the sides, logical in wdm, as physical ones
// (LogicalBoxSides::ToPhysical, box_sides.h:158-164 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s LogicalBoxSides) ToPhysical(wdm WritingDirectionMode) PhysicalBoxSides {
	start, end := s.InlineStart, s.InlineEnd
	if wdm.IsRTL() {
		start, end = end, start
	}
	switch wdm.WM {
	case WritingModeVerticalRL, WritingModeSidewaysRL:
		return PhysicalBoxSides{Top: start, Right: s.BlockStart, Bottom: end, Left: s.BlockEnd}
	case WritingModeVerticalLR:
		return PhysicalBoxSides{Top: start, Right: s.BlockEnd, Bottom: end, Left: s.BlockStart}
	case WritingModeSidewaysLR:
		return PhysicalBoxSides{Top: end, Right: s.BlockEnd, Bottom: start, Left: s.BlockStart}
	}
	return PhysicalBoxSides{Top: s.BlockStart, Right: end, Bottom: s.BlockEnd, Left: start}
}

// PhysicalBoxSides is LogicalBoxSides for the physical sides. Mirrors
// Blink's PhysicalBoxSides (core/layout/geometry/box_sides.h:97-156 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type PhysicalBoxSides struct {
	Top, Right, Bottom, Left bool
}

// ToLogical returns the sides as logical ones in wdm
// (PhysicalBoxSides::ToLogical, box_sides.h:142-146 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s PhysicalBoxSides) ToLogical(wdm WritingDirectionMode) LogicalBoxSides {
	var l LogicalBoxSides
	switch wdm.WM {
	case WritingModeVerticalRL, WritingModeSidewaysRL:
		l = LogicalBoxSides{InlineStart: s.Top, InlineEnd: s.Bottom, BlockStart: s.Right, BlockEnd: s.Left}
	case WritingModeVerticalLR:
		l = LogicalBoxSides{InlineStart: s.Top, InlineEnd: s.Bottom, BlockStart: s.Left, BlockEnd: s.Right}
	case WritingModeSidewaysLR:
		l = LogicalBoxSides{InlineStart: s.Bottom, InlineEnd: s.Top, BlockStart: s.Left, BlockEnd: s.Right}
	default:
		l = LogicalBoxSides{InlineStart: s.Left, InlineEnd: s.Right, BlockStart: s.Top, BlockEnd: s.Bottom}
	}
	if wdm.IsRTL() {
		l.InlineStart, l.InlineEnd = l.InlineEnd, l.InlineStart
	}
	return l
}

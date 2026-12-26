package html

import "slices"

// PopoverValueType is a state of the popover attribute, spelled as the
// popover IDL attribute returns it (PopoverValueType,
// core/html/html_element.h:72-77 @ feb46ee808abee961e9321277b70b55697d3f8ad).
type PopoverValueType string

const (
	PopoverNone   PopoverValueType = ""
	PopoverAuto   PopoverValueType = "auto"
	PopoverHint   PopoverValueType = "hint"
	PopoverManual PopoverValueType = "manual"
)

// PopoverData is the state of an element that has a popover attribute, less
// whether it is open, which is Node.IsPopoverOpen. Mirrors PopoverData
// (core/dom/popover_data.h:36-147 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The Popover API
// (pkg/js/html_element_popover.go) keeps it.
type PopoverData struct {
	Type PopoverValueType
	// HidingThisPopover is whether the popover is being hidden.
	HidingThisPopover bool
	// CancelPendingToggleEvent cancels the task that fires the popover's
	// toggle event; nil when there is none. PendingToggleEventStartedClosed
	// is whether the popover was closed before the first of the changes the
	// event stands for.
	CancelPendingToggleEvent        func()
	PendingToggleEventStartedClosed bool
}

// PopoverStack lists open popovers, each but the first opened after, and
// closed before, the one it follows (Document::PopoverStack,
// core/dom/document.h:1767 @ feb46ee808abee961e9321277b70b55697d3f8ad).
type PopoverStack []*Node

// Contains reports whether popover is in the stack.
func (s PopoverStack) Contains(popover *Node) bool {
	return slices.Contains(s, popover)
}

// Top returns the popover opened last, nil when the stack is empty.
func (s PopoverStack) Top() *Node {
	if len(s) == 0 {
		return nil
	}
	return s[len(s)-1]
}

// Erase takes popover out of the stack.
func (s *PopoverStack) Erase(popover *Node) {
	*s = slices.DeleteFunc(*s, func(p *Node) bool { return p == popover })
}

// DocumentPopovers is what a document keeps for its popovers (Document,
// core/dom/document.h:3080-3104 @ feb46ee808abee961e9321277b70b55697d3f8ad).
type DocumentPopovers struct {
	AutoStack, HintStack PopoverStack
	// HintStackParent is the auto popover the hint stack is nested in.
	HintStackParent *Node
	// AllOpen has the manual popovers as well.
	AllOpen PopoverStack
	// Showing is whether a popover is being shown, and HidingNestingCount
	// how many are being hidden.
	Showing            bool
	HidingNestingCount int
}

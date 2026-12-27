package geometry

import "testing"

func TestBoxSidesConversion(t *testing.T) {
	cases := []struct {
		name                    string
		wm                      WritingMode
		dir                     Direction
		inlineStart, blockStart PhysicalBoxSides
	}{
		{"htb-ltr", WritingModeHorizontalTB, DirectionLTR, PhysicalBoxSides{Left: true}, PhysicalBoxSides{Top: true}},
		{"htb-rtl", WritingModeHorizontalTB, DirectionRTL, PhysicalBoxSides{Right: true}, PhysicalBoxSides{Top: true}},
		{"vrl-ltr", WritingModeVerticalRL, DirectionLTR, PhysicalBoxSides{Top: true}, PhysicalBoxSides{Right: true}},
		{"vrl-rtl", WritingModeVerticalRL, DirectionRTL, PhysicalBoxSides{Bottom: true}, PhysicalBoxSides{Right: true}},
		{"vlr-ltr", WritingModeVerticalLR, DirectionLTR, PhysicalBoxSides{Top: true}, PhysicalBoxSides{Left: true}},
		{"vlr-rtl", WritingModeVerticalLR, DirectionRTL, PhysicalBoxSides{Bottom: true}, PhysicalBoxSides{Left: true}},
		{"srl-ltr", WritingModeSidewaysRL, DirectionLTR, PhysicalBoxSides{Top: true}, PhysicalBoxSides{Right: true}},
		{"slr-ltr", WritingModeSidewaysLR, DirectionLTR, PhysicalBoxSides{Bottom: true}, PhysicalBoxSides{Left: true}},
		{"slr-rtl", WritingModeSidewaysLR, DirectionRTL, PhysicalBoxSides{Top: true}, PhysicalBoxSides{Left: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wdm := WritingDirectionMode{WM: c.wm, Dir: c.dir}
			if got := (LogicalBoxSides{InlineStart: true}).ToPhysical(wdm); got != c.inlineStart {
				t.Errorf("inline-start side = %+v, want %+v", got, c.inlineStart)
			}
			if got := (LogicalBoxSides{BlockStart: true}).ToPhysical(wdm); got != c.blockStart {
				t.Errorf("block-start side = %+v, want %+v", got, c.blockStart)
			}
			for _, sides := range []LogicalBoxSides{
				{InlineStart: true}, {InlineEnd: true}, {BlockStart: true}, {BlockEnd: true},
			} {
				if got := sides.ToPhysical(wdm).ToLogical(wdm); got != sides {
					t.Errorf("%+v became %+v on the way to physical sides and back", sides, got)
				}
			}
		})
	}
}

package css

import "testing"

// A track list is a subgrid's when it starts with the subgrid keyword, with or
// without a <line-name-list> after it
// (StyleBuilderConverter::ConvertGridTrackList, core/css/resolver/
// style_builder_converter.cc:1693-1833 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGridTemplateIsSubgrid(t *testing.T) {
	for val, want := range map[string]bool{
		"subgrid":                          true,
		"SubGrid":                          true,
		"subgrid [a] [b c]":                true,
		"subgrid [a] repeat(auto-fill,[])": true,
		"none":                             false,
		"[subgrid] 10px":                   false,
		"10px 20px":                        false,
	} {
		for prop, isSubgrid := range map[string]func(*Style) bool{
			"grid-template-columns": (*Style).GetGridTemplateColumnsIsSubgrid,
			"grid-template-rows":    (*Style).GetGridTemplateRowsIsSubgrid,
		} {
			s := NewStyle()
			s.Set(prop, val)
			if got := isSubgrid(s); got != want {
				t.Errorf("%s: %s is a subgrid = %v, want %v", prop, val, got, want)
			}
		}
	}
}

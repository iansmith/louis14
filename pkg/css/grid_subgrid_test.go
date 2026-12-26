package css

import (
	"fmt"
	"testing"
)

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

// Every line of a name is kept, an auto repeat takes one line and has its own
// names, and in a <line-name-list> each block is a line, an empty one too
// (StyleBuilderConverter::ConvertGridTrackList, core/css/resolver/
// style_builder_converter.cc:1693-1833 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGetGridTemplateLineNames(t *testing.T) {
	type names = NamedGridLinesMap
	for val, want := range map[string]ComputedGridTrackList{
		"none": {},
		"[a] 10px [b a] 1fr [c]": {
			NamedGridLines: names{"a": {0, 1}, "b": {1}, "c": {2}},
		},
		"[a] repeat(2, [b] 10px [c] 20px) [d]": {
			NamedGridLines: names{"a": {0}, "b": {0, 2}, "c": {1, 3}, "d": {4}},
		},
		"[a] 10px repeat(auto-fill, [b] 10px 20px [c]) [d] 5px": {
			NamedGridLines:           names{"a": {0}, "d": {2}},
			AutoRepeatNamedGridLines: names{"b": {0}, "c": {2}},
			AutoRepeatInsertionPoint: 1, AutoRepeatTrackCount: 2,
		},
		"subgrid": {IsSubgriddedAxis: true},
		"subgrid [a] [] [b a]": {
			NamedGridLines:         names{"a": {0, 2}, "b": {2}},
			NonAutoRepeatLineCount: 3, IsSubgriddedAxis: true,
		},
		"subgrid [a] repeat(2, [b] [c]) repeat(auto-fill, [d] []) [e]": {
			NamedGridLines:           names{"a": {0}, "b": {1, 3}, "c": {2, 4}, "e": {6}},
			AutoRepeatNamedGridLines: names{"d": {0}},
			AutoRepeatInsertionPoint: 5, AutoRepeatTrackCount: 2,
			NonAutoRepeatLineCount: 6, IsSubgriddedAxis: true,
		},
		// A calculated number of repetitions is at least 1 and rounds to the
		// nearest integer (ConsumeInteger).
		"subgrid repeat(calc(1 + 1), [a]) [b]": {
			NamedGridLines:         names{"a": {0, 1}, "b": {2}},
			NonAutoRepeatLineCount: 3, IsSubgriddedAxis: true,
		},
		"subgrid repeat(calc(0), [a]) [b]": {
			NamedGridLines:         names{"a": {0}, "b": {1}},
			NonAutoRepeatLineCount: 2, IsSubgriddedAxis: true,
		},
		"subgrid repeat(calc(1.5), [a]) [b]": {
			NamedGridLines:         names{"a": {0, 1}, "b": {2}},
			NonAutoRepeatLineCount: 3, IsSubgriddedAxis: true,
		},
		// The repetitions are clamped to GridMaxTracks.
		"subgrid repeat(9000000, [] []) [a]": {
			NamedGridLines:         names{"a": {GridMaxTracks}},
			NonAutoRepeatLineCount: GridMaxTracks + 1, IsSubgriddedAxis: true,
		},
	} {
		for prop, columns := range map[string]bool{"grid-template-columns": true, "grid-template-rows": false} {
			s := NewStyle()
			s.Set(prop, val)
			// Nil and empty maps print the same.
			if got := *s.GetGridTemplateLineNames(columns); fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("%s: %s\n got %+v\nwant %+v", prop, val, got, want)
			}
		}
	}
}

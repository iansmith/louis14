package css

import (
	"strconv"
	"strings"
)

// NamedGridLinesMap maps a line name to the 0-based indices of its lines, in
// ascending order. Mirrors Blink's NamedGridLinesMap (core/style/
// named_grid_lines_map.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type NamedGridLinesMap map[string][]int

// add names the line at index with the names of a <line-names> block
// (StyleBuilderConverter::ConvertGridLineNamesList, core/css/resolver/
// style_builder_converter.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (m NamedGridLinesMap) add(block string, index int) {
	for _, name := range strings.Fields(block[1 : len(block)-1]) {
		m[name] = append(m[name], index)
	}
}

// ComputedGridTrackList is the line names of a grid-template-columns or
// grid-template-rows value with every line of a name kept, and the names of
// its repeat(auto-fill / auto-fit) apart, as only layout knows its number of
// repetitions. Mirrors the parts of Blink's ComputedGridTrackList that name
// lines (core/style/computed_grid_track_list.h:25-109 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the track sizes are
// GetGridTemplateColumns' and GetGridTemplateRows'.
type ComputedGridTrackList struct {
	// NamedGridLines counts an auto repeat as one line. The lines of an
	// auto repeat in AutoRepeatNamedGridLines count from its start.
	NamedGridLines           NamedGridLinesMap
	AutoRepeatNamedGridLines NamedGridLinesMap
	// AutoRepeatInsertionPoint is the line the auto repeat starts at, and
	// AutoRepeatTrackCount the tracks of one repetition (for a subgrid, its
	// lines); 0 without an auto repeat.
	AutoRepeatInsertionPoint int
	AutoRepeatTrackCount     int
	// NonAutoRepeatLineCount is the number of <line-names> blocks of a
	// subgrid's <line-name-list> outside its auto repeat.
	NonAutoRepeatLineCount int
	// IsSubgriddedAxis is true for a value that starts with `subgrid`.
	IsSubgriddedAxis bool
}

// GetGridTemplateLineNames returns the line names of grid-template-columns
// (columns) or grid-template-rows. Mirrors
// StyleBuilderConverter::ConvertGridTrackList (core/css/resolver/
// style_builder_converter.cc:1693-1833 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): in a <line-name-list> every
// block names the line after the one before it, in a track list every track
// size is followed by a new line.
func (s *Style) GetGridTemplateLineNames(columns bool) *ComputedGridTrackList {
	list := &ComputedGridTrackList{NamedGridLines: NamedGridLinesMap{}, AutoRepeatNamedGridLines: NamedGridLinesMap{}}
	prop := "grid-template-rows"
	if columns {
		prop = "grid-template-columns"
	}
	value, _ := s.Get(prop)
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "none") {
		return list
	}
	tokens := splitComponentValues(value)
	if isIdentPrefix(value, "subgrid") {
		list.IsSubgriddedAxis = true
		tokens = tokens[1:]
	}

	line := 0
	convert := func(token string) {
		if !isGridLineNames(token) {
			line++
			return
		}
		list.NamedGridLines.add(token, line)
		if list.IsSubgriddedAxis {
			line++
			list.NonAutoRepeatLineCount++
		}
	}
	for _, token := range tokens {
		count, repeated, isRepeat := splitGridRepeat(token)
		if !isRepeat {
			convert(token)
			continue
		}
		if strings.EqualFold(count, "auto-fill") || strings.EqualFold(count, "auto-fit") {
			index := 0
			for _, token := range repeated {
				isNames := isGridLineNames(token)
				if isNames {
					list.AutoRepeatNamedGridLines.add(token, index)
				}
				if isNames == list.IsSubgriddedAxis {
					index++
				}
			}
			list.AutoRepeatTrackCount = index
			list.AutoRepeatInsertionPoint = line
			line++
			continue
		}
		repetitions, _ := strconv.Atoi(count)
		for range repetitions {
			for _, token := range repeated {
				convert(token)
			}
		}
	}
	return list
}

// splitGridRepeat splits a repeat() of a track list or <line-name-list> into
// its repetition count and the component values it repeats.
func splitGridRepeat(token string) (count string, repeated []string, ok bool) {
	if !isFunction(token, "repeat") || !strings.HasSuffix(token, ")") {
		return "", nil, false
	}
	inner := token[len("repeat(") : len(token)-1]
	comma := indexTopLevel(inner, ',')
	if comma < 0 {
		return "", nil, false
	}
	return strings.TrimSpace(inner[:comma]), splitComponentValues(inner[comma+1:]), true
}

// isSubgridValue reports whether a grid-template-columns or -rows value is
// `subgrid` with an optional <line-name-list>.
func isSubgridValue(value string) bool {
	return isIdentPrefix(strings.TrimSpace(value), "subgrid")
}

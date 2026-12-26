package css

import "strings"

// NamedGridLinesMap maps a line name to the 0-based indices of its lines, in
// ascending order. Mirrors Blink's NamedGridLinesMap (core/style/
// named_grid_lines_map.h:14 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type NamedGridLinesMap map[string][]int

// add names the line at index (StyleBuilderConverter::ConvertGridLineNamesList,
// core/css/resolver/style_builder_converter.cc:1648-1669 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (m NamedGridLinesMap) add(names []string, index int) {
	for _, name := range names {
		m[name] = append(m[name], index)
	}
}

// gridLineNames is the names of token when it is a <line-names> block, and
// not a track size.
func gridLineNames(token string) (names []string, isNames bool) {
	if !isGridLineNames(token) {
		return nil, false
	}
	return strings.Fields(token[1 : len(token)-1]), true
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
	convert := func(names []string, isNames bool) {
		if !isNames {
			line++
			return
		}
		list.NamedGridLines.add(names, line)
		if list.IsSubgriddedAxis {
			line++
			list.NonAutoRepeatLineCount++
		}
	}
	for _, token := range tokens {
		count, repeated, isRepeat := splitGridRepeat(token)
		if !isRepeat {
			convert(gridLineNames(token))
			continue
		}
		// The names of one repetition, split once for all of them, and the
		// lines it adds.
		type component struct {
			names   []string
			isNames bool
		}
		components := make([]component, len(repeated))
		isAutoRepeat := strings.EqualFold(count, "auto-fill") || strings.EqualFold(count, "auto-fit")
		lines := 0
		for i, token := range repeated {
			names, isNames := gridLineNames(token)
			components[i] = component{names, isNames}
			if isAutoRepeat {
				list.AutoRepeatNamedGridLines.add(names, lines)
			}
			if isNames == list.IsSubgriddedAxis {
				lines++
			}
		}
		if isAutoRepeat {
			list.AutoRepeatTrackCount = lines
			list.AutoRepeatInsertionPoint = line
			line++
			continue
		}
		if lines == 0 {
			continue
		}
		// The repetitions stay below the largest grid
		// (ConsumeGridTrackRepeatFunction's extra_clamp, core/css/properties/
		// css_parsing_utils.cc:7181-7183, and ClampRepetitions,
		// core/css/css_grid_integer_repeat_value.cc:43-50 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		repetitions, _ := consumeInteger(count, 1)
		for range min(repetitions, GridMaxTracks/lines) {
			for _, c := range components {
				convert(c.names, c.isNames)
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

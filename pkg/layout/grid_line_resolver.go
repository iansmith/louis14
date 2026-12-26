package layout

import (
	"math"
	"slices"

	"louis14/pkg/css"
)

// gridLineResolver resolves grid items' lines from their four placement
// longhands against the explicit grid: its track counts, its named lines,
// and the implicit <area>-start / <area>-end lines its named areas create.
// Mirrors Blink's GridLineResolver (core/layout/grid/grid_line_resolver.cc
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Lines are 0-based. Not
// ported for a standalone axis: a name with more than one line (louis14
// keeps the first; an nth line past it counts on into the implicit grid),
// named spans (as an unnamed span of the same count), and implicit tracks
// before the explicit grid (resolve clamps an in-flow span to start at line
// 0). A subgridded axis has the first two, and no implicit tracks.
type gridLineResolver struct {
	style                      *css.Style
	explicitCols, explicitRows int
	colLineNames, rowLineNames map[string]int // 1-based lines
	namedAreas                 map[string]css.GridAreaInfo
	// colAutoRepeatTracks and rowAutoRepeatTracks are the tracks that the auto
	// repeat of a standalone axis, if its template has one, expanded to.
	colAutoRepeatTracks, rowAutoRepeatTracks int
	// subCols and subRows are the lines of a subgridded axis, nil for a
	// standalone one (HasStandaloneAxis, :588-593 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :583-588 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	subCols, subRows *subgridLines
	// mergedAreas are a subgrid's named areas and its parent's, nil when
	// neither has any (subgrid_merged_named_areas_, grid_line_resolver.h:158 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	mergedAreas map[string]css.GridAreaInfo
}

// subgridLines is a subgridded axis of a gridLineResolver: the lines within
// the subgrid's span of its parent, named by both. explicit and implicit are
// the merged line names (subgridded_columns_merged_explicit_grid_line_names_
// and subgridded_columns_merged_implicit_grid_line_names_, with the rows',
// grid_line_resolver.h:148-156 @
// feb46ee808abee961e9321277b70b55697d3f8ad), tracks the subgrid's own
// <line-name-list>, and autoRepeatTracks the lines its repeat(auto-fill)
// expands to.
type subgridLines struct {
	explicit, implicit css.NamedGridLinesMap
	tracks             *css.ComputedGridTrackList
	autoRepeatTracks   int
}

// isSubgridded reports whether the axis takes its tracks from the parent
// grid.
func (r gridLineResolver) isSubgridded(columns bool) bool { return r.subgridLines(columns) != nil }

func (r gridLineResolver) subgridLines(columns bool) *subgridLines {
	if columns {
		return r.subCols
	}
	return r.subRows
}

// inheritLinesFromParent makes the axes in which area is definite subgridded
// ones. area is what the subgrid spans of its parent's tracks, in its own
// columns and rows, and isParallel whether its columns are the parent's.
// Mirrors the subgrid constructor of GridLineResolver (:41-404 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :41-399 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *gridLineResolver) inheritLinesFromParent(parent *gridLineResolver, area subgridArea, isParallel bool) {
	// Blink reverses the names of both axes when the directions differ, and
	// the areas of neither.
	isOppositeDirection := r.style.GetDirection() != parent.style.GetDirection()

	r.mergeNamedAreas(parent, area, isParallel)
	for _, columns := range []bool{true, false} {
		span := area.span(columns)
		if !span.definite {
			continue
		}
		size := span.end - span.start
		tracks := r.style.GetGridTemplateLineNames(columns)
		lines := &subgridLines{
			explicit: tracks.NamedGridLines, implicit: css.NamedGridLinesMap{}, tracks: tracks,
			autoRepeatTracks: subgridAutoRepeatTracks(tracks, size),
		}
		columnsInParent := columns == isParallel
		mergeNamedGridLines(lines.explicit, parent.explicitNamedLines(columnsInParent), span, isOppositeDirection)
		parent.expandAutoRepeatLines(lines.explicit, columnsInParent, span, isOppositeDirection)
		// The implicit lines of the merged areas
		// (CreateImplicitNamedGridLinesFromGridArea,
		// core/style/computed_grid_template_areas.cc:10-34 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		for name, a := range r.mergedAreas {
			start, end := gridAreaLines(&a, columns)
			lines.implicit[name+"-start"] = append(lines.implicit[name+"-start"], *start-1)
			lines.implicit[name+"-end"] = append(lines.implicit[name+"-end"], *end-1)
		}
		if columns {
			r.subCols, r.explicitCols = lines, size
		} else {
			r.subRows, r.explicitRows = lines, size
		}
	}
}

// subgridArea is what a subgrid spans of its parent's tracks: an axis that is
// not subgridded has no definite span.
type subgridArea struct{ columns, rows gridSpan }

func (a subgridArea) span(columns bool) gridSpan {
	if columns {
		return a.columns
	}
	return a.rows
}

// subgridAutoRepeatTracks is the lines the repeat(auto-fill) of a
// <line-name-list> expands to: as many repetitions as match the subgrid's
// span, none when the other names already do. Mirrors
// ComputeAutomaticRepetitionsForSubgrid (grid_layout_algorithm.cc:922-956 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :915-949 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and AutoRepeatTrackCount
// (grid_line_resolver.cc:574 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func subgridAutoRepeatTracks(tracks *css.ComputedGridTrackList, spanSize int) int {
	perRepeat := tracks.AutoRepeatTrackCount
	if perRepeat == 0 || tracks.NonAutoRepeatLineCount > spanSize || perRepeat > spanSize {
		return 0
	}
	repetitions := (spanSize - tracks.NonAutoRepeatLineCount + 1) / perRepeat
	return repetitions * perRepeat
}

// explicitNamedLines is the explicit named lines of an axis with all the
// lines of a name, a subgrid's merged with its parent's
// (ExplicitNamedLinesMap, :662 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *gridLineResolver) explicitNamedLines(columns bool) css.NamedGridLinesMap {
	if lines := r.subgridLines(columns); lines != nil {
		return lines.explicit
	}
	return r.style.GetGridTemplateLineNames(columns).NamedGridLines
}

// mergeNamedGridLines adds the lines of parent within span to names, counted
// from the span's start, or from its end in the opposite direction
// (MergeNamedGridLinesWithParent, :77-132 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func mergeNamedGridLines(names, parent css.NamedGridLinesMap, span gridSpan, isOppositeDirection bool) {
	for name, positions := range parent {
		var merged []int
		for _, position := range positions {
			if span.contains(position) {
				merged = append(merged, span.lineWithin(position, isOppositeDirection))
			}
		}
		if own, ok := names[name]; ok {
			merged = append(merged, own...)
			slices.Sort(merged)
			merged = slices.Compact(merged)
		}
		if len(merged) > 0 {
			names[name] = merged
		}
	}
}

// expandAutoRepeatLines adds the lines of r's auto repeat within span to the
// names of a subgrid of r, which mergeNamedGridLines filled counting the auto
// repeat as one line. Mirrors ExpandAutoRepeatTracksFromParent (:133-224 @
// feb46ee808abee961e9321277b70b55697d3f8ad, which keeps the names before the
// insertion point; :133-219 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), its
// position arithmetic included: a line of the k-th of n names is repeated at
// every offset i + j, and names after the auto repeat move by all its tracks.
func (r *gridLineResolver) expandAutoRepeatLines(names css.NamedGridLinesMap, columns bool, span gridSpan, isOppositeDirection bool) {
	total := r.autoRepeatTracks(columns)
	if total == 0 {
		return
	}
	tracks := r.style.GetGridTemplateLineNames(columns)
	if tracks.AutoRepeatTrackCount == 0 {
		return
	}
	insertion := tracks.AutoRepeatInsertionPoint
	if !r.isSubgridded(columns) {
		for name, positions := range names {
			var shifted []int
			for _, position := range positions {
				if position < insertion {
					shifted = append(shifted, position)
				} else if span.contains(position + total) {
					shifted = append(shifted, position+total)
				}
			}
			names[name] = shifted
		}
	}
	for name, positions := range tracks.AutoRepeatNamedGridLines {
		var merged []int
		for _, position := range positions {
			for i := range total / tracks.AutoRepeatTrackCount {
				for j := range tracks.AutoRepeatTrackCount {
					if line := insertion + position + i + j; span.contains(line) {
						merged = append(merged, span.lineWithin(line, isOppositeDirection))
					}
				}
			}
		}
		if len(merged) > 0 {
			merged = append(merged, names[name]...)
			slices.Sort(merged)
			names[name] = merged
		}
	}
}

// autoRepeatTracks is the number of tracks (lines, in a subgridded axis) that
// the auto repeat of an axis, if it has one, expanded to
// (AutoRepeatTrackCount, :574 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r gridLineResolver) autoRepeatTracks(columns bool) int {
	switch lines := r.subgridLines(columns); {
	case lines != nil:
		return lines.autoRepeatTracks
	case columns:
		return r.colAutoRepeatTracks
	}
	return r.rowAutoRepeatTracks
}

// gridAreaLines is the 1-based lines of a named area in an axis.
func gridAreaLines(area *css.GridAreaInfo, columns bool) (start, end *int) {
	if columns {
		return &area.ColStart, &area.ColEnd
	}
	return &area.RowStart, &area.RowEnd
}

// mergeNamedAreas fills mergedAreas: the subgrid's own areas clamped to its
// span, and the parent's areas that intersect it, clamped and moved to its
// lines; of an area both name, the lesser lines (ClampSubgridAreas and
// MergeAndClampGridAreasWithParent, :226-326 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :221-321 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *gridLineResolver) mergeNamedAreas(parent *gridLineResolver, area subgridArea, isParallel bool) {
	parentAreas := parent.mergedAreas
	if parentAreas == nil {
		parentAreas = parent.namedAreas
	}
	if r.namedAreas == nil && parentAreas == nil {
		return
	}
	// intersect keeps at least one track (GridSpan's constructor,
	// core/style/grid_area.h:184-196 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	intersect := func(start, end, first, last int) (int, int) {
		start = max(start, first)
		return start, max(min(end, last), start+1)
	}
	r.mergedAreas = make(map[string]css.GridAreaInfo, len(r.namedAreas)+len(parentAreas))
	for name, own := range r.namedAreas {
		for _, columns := range []bool{true, false} {
			if span := area.span(columns); span.definite {
				start, end := gridAreaLines(&own, columns)
				*start, *end = intersect(*start, *end, 1, span.end-span.start+1)
			}
		}
		r.mergedAreas[name] = own
	}
	for name, a := range parentAreas {
		if !isParallel {
			a = css.GridAreaInfo{RowStart: a.ColStart, RowEnd: a.ColEnd, ColStart: a.RowStart, ColEnd: a.RowEnd}
		}
		intersects := func(columns bool) bool {
			span := area.span(columns)
			start, end := gridAreaLines(&a, columns)
			return span.definite && span.start < *end-1 && span.end >= *start-1
		}
		if !intersects(true) && !intersects(false) {
			continue
		}
		own, isOwn := r.mergedAreas[name]
		for _, columns := range []bool{true, false} {
			span := area.span(columns)
			if !span.definite {
				continue
			}
			start, end := gridAreaLines(&a, columns)
			*start, *end = intersect(*start, *end, span.start+1, span.end+1)
			*start, *end = *start-span.start, *end-span.start
			if isOwn {
				ownStart, ownEnd := gridAreaLines(&own, columns)
				*start, *end = min(*start, *ownStart), min(*end, *ownEnd)
			}
		}
		r.mergedAreas[name] = a
	}
}

// gridSpan is one axis of a resolved placement: 0-based lines [start, end)
// when definite, else only the span size auto-placement fills.
type gridSpan struct {
	start, end int
	definite   bool
	size       int
}

// contains reports whether line lies within the span, its end line included
// (GridSpan::Contains, core/style/grid_area.h:90-96 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s gridSpan) contains(line int) bool { return line >= s.start && line <= s.end }

// lineWithin counts a line of the grid from the span's start, or back from
// its end.
func (s gridSpan) lineWithin(line int, fromEnd bool) int {
	if fromEnd {
		return s.end - line
	}
	return line - s.start
}

// gridNamedLineCollection is the lines a name has in a subgridded axis.
// Mirrors Blink's GridNamedLineCollection (grid_named_line_collection.cc:
// 14-206 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without its standalone
// axis.
type gridNamedLineCollection struct {
	explicit, autoRepeat, implicit []int
	insertionPoint, repeatLength   int
	repeatTracks, lastLine         int
}

func (l *subgridLines) named(name string, lastLine int) gridNamedLineCollection {
	c := gridNamedLineCollection{
		explicit: l.explicit[name], autoRepeat: l.tracks.AutoRepeatNamedGridLines[name], implicit: l.implicit[name],
		insertionPoint: l.tracks.AutoRepeatInsertionPoint, repeatLength: l.tracks.AutoRepeatTrackCount,
		repeatTracks: l.autoRepeatTracks, lastLine: lastLine,
	}
	if c.hasCollapsedAutoRepeat() {
		c.lastLine++
	}
	return c
}

// hasCollapsedAutoRepeat reports an auto repeat with no repetition; it still
// took one line of the names after it.
func (c gridNamedLineCollection) hasCollapsedAutoRepeat() bool {
	return c.repeatLength > 0 && c.repeatTracks == 0
}

func (c gridNamedLineCollection) hasNamedLines() bool {
	return len(c.explicit) > 0 || len(c.autoRepeat) > 0 || len(c.implicit) > 0
}

func (c gridNamedLineCollection) contains(line int) bool {
	if line > c.lastLine {
		return false
	}
	if c.hasCollapsedAutoRepeat() && line >= c.insertionPoint {
		line++
	}
	afterRepeat := c.insertionPoint + c.repeatTracks
	switch {
	case slices.Contains(c.implicit, line):
		return true
	case c.repeatTracks == 0 || line < c.insertionPoint:
		return slices.Contains(c.explicit, line)
	case line > afterRepeat:
		return slices.Contains(c.explicit, line-(c.repeatTracks-1))
	case line == c.insertionPoint:
		return slices.Contains(c.explicit, line) || slices.Contains(c.autoRepeat, 0)
	case line == afterRepeat:
		return slices.Contains(c.autoRepeat, c.repeatLength) || slices.Contains(c.explicit, c.insertionPoint+1)
	}
	index := (line - c.insertionPoint) % c.repeatLength
	return index == 0 && slices.Contains(c.autoRepeat, c.repeatLength) || slices.Contains(c.autoRepeat, index)
}

// firstPosition is the first line of a name that has one.
func (c gridNamedLineCollection) firstPosition() int {
	first := -1
	switch {
	case len(c.explicit) > 0 && (c.explicit[0] <= c.insertionPoint || len(c.autoRepeat) == 0):
		first = c.explicit[0]
		if first > c.insertionPoint {
			first += max(c.repeatTracks-1, 0)
		}
	case len(c.autoRepeat) > 0:
		first = c.autoRepeat[0] + c.insertionPoint
	}
	if len(c.implicit) > 0 && (first < 0 || c.implicit[0] < first) {
		first = c.implicit[0]
	}
	return first
}

// lookAhead is the count-th line with the name from start on, every line
// past the explicit grid having it (LookAheadForNamedGridLine, :442-467 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :437-462 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c gridNamedLineCollection) lookAhead(start, count, gridLastLine int) int {
	end := max(start, 0)
	if !c.hasNamedLines() {
		return max(end, gridLastLine+1) + count - 1
	}
	for ; count > 0; end++ {
		if end > gridLastLine || c.contains(end) {
			count--
		}
	}
	return end - 1
}

// lookBack is lookAhead towards the start (LookBackForNamedGridLine,
// :469-493 @ feb46ee808abee961e9321277b70b55697d3f8ad; :464-488 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c gridNamedLineCollection) lookBack(end, count, gridLastLine int) int {
	start := min(end, gridLastLine)
	if !c.hasNamedLines() {
		return min(start, -1) - count + 1
	}
	for ; count > 0; start-- {
		if start < 0 || c.contains(start) {
			count--
		}
	}
	return start + 1
}

func (r gridLineResolver) explicitCount(columns bool) int {
	if columns {
		return r.explicitCols
	}
	return r.explicitRows
}

// maxTracks is the most tracks the axis may have: a subgridded one has no
// implicit tracks.
func (r gridLineResolver) maxTracks(columns bool) int {
	if r.isSubgridded(columns) {
		return r.explicitCount(columns)
	}
	return math.MaxInt
}

// namedLine is the first line named name in the axis, from the explicit
// named lines or an area's implicit -start / -end line.
func (r gridLineResolver) namedLine(name string, columns bool) (int, bool) {
	if lines := r.subgridLines(columns); lines != nil {
		if named := lines.named(name, r.explicitCount(columns)); named.hasNamedLines() {
			return named.firstPosition(), true
		}
		return 0, false
	}
	names := r.rowLineNames
	if columns {
		names = r.colLineNames
	}
	if l, ok := names[name]; ok {
		return l - 1, true
	}
	for area, info := range r.namedAreas {
		start, end := gridAreaLines(&info, columns)
		switch name {
		case area + "-start":
			return *start - 1, true
		case area + "-end":
			return *end - 1, true
		}
	}
	return 0, false
}

// resolvePosition is a definite line's position (ResolveGridPosition,
// :760-825).
func (r gridLineResolver) resolvePosition(p css.GridLine, columns, startSide bool) int {
	last := r.explicitCount(columns)
	switch {
	case p.IsCustomIdent():
		// <ident>-start / <ident>-end first, then the line named ident;
		// failing both, every implicit line has the name (:780-818).
		suffix := "-end"
		if startSide {
			suffix = "-start"
		}
		if l, ok := r.namedLine(p.Name+suffix, columns); ok {
			return l
		}
		if l, ok := r.namedLine(p.Name, columns); ok {
			return l
		}
		return last + 1
	case p.Name != "":
		// The nth line named Name (ResolveNamedGridLinePosition, :734-758).
		if lines := r.subgridLines(columns); lines != nil {
			if p.Integer > 0 {
				return lines.named(p.Name, last).lookAhead(0, p.Integer, last)
			}
			return lines.named(p.Name, last).lookBack(last, -p.Integer, last)
		}
		l, found := r.namedLine(p.Name, columns)
		switch {
		case p.Integer > 0 && found:
			if p.Integer == 1 {
				return l
			}
			return last + p.Integer - 1
		case p.Integer > 0:
			return last + p.Integer
		case found && p.Integer == -1:
			return l
		}
		return 0
	case p.Integer > 0:
		return p.Integer - 1
	}
	// A negative integer counts back from the explicit grid's end (:776-779).
	return last - (-p.Integer - 1)
}

// resolveAgainstOpposite resolves an auto or span position against the
// definite line on the other side (ResolveGridPositionAgainstOppositePosition,
// :691-715).
func (r gridLineResolver) resolveAgainstOpposite(opposite int, p css.GridLine, columns, startSide bool) gridSpan {
	if lines := r.subgridLines(columns); lines != nil && p.Span && p.Name != "" {
		// DefiniteGridSpanWithNamedSpanAgainstOpposite (:495-516 @
		// feb46ee808abee961e9321277b70b55697d3f8ad; :490-511 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		last := r.explicitCount(columns)
		named := lines.named(p.Name, last)
		if startSide {
			return gridSpan{start: named.lookBack(opposite-1, p.Integer, last), end: opposite, definite: true}
		}
		return gridSpan{start: opposite, end: named.lookAhead(opposite+1, p.Integer, last), definite: true}
	}
	n := 1
	if p.Span {
		n = p.Integer
	}
	if startSide {
		return gridSpan{start: opposite - n, end: opposite, definite: true}
	}
	return gridSpan{start: opposite, end: opposite + n, definite: true}
}

// placementLonghands is an item's start and end lines in one axis.
func placementLonghands(style *css.Style, columns bool) (start, end css.GridLine) {
	if columns {
		return style.GetGridLine("grid-column-start"), style.GetGridLine("grid-column-end")
	}
	return style.GetGridLine("grid-row-start"), style.GetGridLine("grid-row-end")
}

// resolveLines is a placement in one axis, its lines untranslated: one
// before the explicit grid is negative (ResolveGridPositionsFromStyle,
// :827-877, with InitialAndFinalPositionsFromStyle's error handling,
// :417-440).
func (r gridLineResolver) resolveLines(initial, final css.GridLine, columns bool) gridSpan {
	if initial.Span && final.Span {
		final = css.GridLine{Auto: true}
	}
	if initial.Auto && final.Span && final.Name != "" {
		final = css.GridLine{Span: true, Integer: 1}
	}
	if final.Auto && initial.Span && initial.Name != "" {
		initial = css.GridLine{Span: true, Integer: 1}
	}
	initialOpposite := initial.Auto || initial.Span
	finalOpposite := final.Auto || final.Span

	var span gridSpan
	switch {
	case initialOpposite && finalOpposite:
		size := 1
		if initial.Span {
			size = initial.Integer
		} else if final.Span {
			size = final.Integer
		}
		return gridSpan{size: size}
	case initialOpposite:
		span = r.resolveAgainstOpposite(r.resolvePosition(final, columns, false), initial, columns, true)
	case finalOpposite:
		span = r.resolveAgainstOpposite(r.resolvePosition(initial, columns, true), final, columns, false)
	default:
		start, end := r.resolvePosition(initial, columns, true), r.resolvePosition(final, columns, false)
		if end < start {
			start, end = end, start
		} else if end == start {
			end = start + 1
		}
		span = gridSpan{start: start, end: end, definite: true}
	}
	span.size = span.end - span.start
	return span
}

// resolve is an in-flow item's placement in one axis. louis14 has no
// implicit tracks before the explicit grid, so a definite span is clamped
// to [0, end), and to one track when its end is before line 0. In a
// subgridded axis clampItemsToSubgrid clamps its end too.
func (r gridLineResolver) resolve(style *css.Style, columns bool) gridSpan {
	initial, final := placementLonghands(style, columns)
	span := r.resolveLines(initial, final, columns)
	if span.definite && span.start < 0 {
		span.start, span.end = 0, max(span.end, 1)
		span.size = span.end
	}
	return span
}

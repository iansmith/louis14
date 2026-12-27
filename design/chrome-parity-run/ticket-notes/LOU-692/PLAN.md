# LOU-692 (P11): subgrid

Branch `feat/LOU-692-subgrid`, cut from `origin/master` = `d34ec4bb`. No engine code is written yet.

## Blink vetting log

Vetted on 2026-12-24 against:
- **159** = `feb46ee808abee961e9321277b70b55697d3f8ad` (Chrome 159; the form to port), `/home/ubuntu/lane-scratch/plan-2026-12-22/b159-grid/`
- **pin** = `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`, `~/blink-a9f50e52/third_party/blink/renderer/core/`

Citations are `159 line [pin line]`, under `core/layout/grid/` unless a path is given. Definition lines were located by grep at both SHAs. The bodies were read at 159; the pin was read as a diff against 159 for grid_node, grid_line_resolver and grid_placement, and for the first part of the grid_item and grid_track_collection diffs. The other pin files were checked for definition lines only. Re-open a line before copying it into a code comment.

Where 159 differs from the pin in a way that matters here:
- `GridLayoutAlgorithm::ResolveBaselinesInStandaloneAxes` grid_layout_algorithm.cc:1345 exists only in 159, with the deferred-subgrid-baseline flag (grid_sizing_tree.h:203-206).
- A subgridded template on a standalone axis contributes no explicit tracks: grid_track_collection.cc:137-143, :365-371, 159 only.
- `ComputeSubgridIntrinsicBlockSize` takes the sizing constraint: 159 only.
- `ClampMinorMaxToSubgridArea` runs once after the items are collected (grid_placement.cc:212-215) instead of once per item (pin :192-196).
- Auto-repeat names before the insertion point are kept when a subgrid's names are expanded: grid_line_resolver.cc:157-168 [:157-163].

## Reproduction

`css-grid/subgrid/item-percentage-height-001.html` on `d34ec4bb`: FAIL, **10700/480000 pixels, 2.2%**, max diff 83. `scratch/baseline-d34ec4bb` has the same number; the brief says 4.3%. Chrome 159 passes. `css-contain/contain-subgrid-001.html` passes in the baseline and must stay so.

Cause: layout never reads `GridTrack.IsSubgrid`. `newGridTrackSize` turns the `subgrid` track into a fixed 0px track, so the subgrid sizes its own rows.

Expected geometry: 20px gap difference, so 10px goes to each inner track edge; the subgrid's padding goes to its outer edges.

## One PR or two: two

1. **PR 1, restructuring, no geometry change.** Items 1-3.
2. **PR 2, subgrids.** Items 4-12. Cut from master after PR 1 merges (no stacked branches).

Reason: PR 1 rewrites the sizing path of every grid. Alone, its gate must show zero flips, so any flip in PR 2 comes from subgrids. PR 1 needs a ticket of its own, or a decision that both go under LOU-692.

## PR 1: Blink's sizing tree, identical results

**1. `gridSizingTree` as a preorder vector of nodes.**
- Blink: `GridSizingTree` grid_sizing_tree.h:95 [:82], `AddToPreorderTraversal` / `SetSizingNodeData` grid_sizing_tree.cc:9, :19 [same], `BuildGridSizingTree` grid_layout_utils.cc:1037 [:814].
- louis14: the struct (grid_layout.go:1090) and `buildGridSizingTree` (:1103) move to new `grid_sizing_tree.go`. A node holds its algorithm, items, tracks, line resolver and layout data. One node per tree in this PR.
- Tests: refactor, no RED. A characterization test, green before and after, pins offsets and sizes for a grid with gaps, spans, fr tracks, baselines and an orthogonal item.

**2. One track collection per axis, and Blink's stages.**
- Blink: `GridLayoutTrackCollection` (`GetSetOffset` grid_track_collection.cc:559 [:535], `CalculateSetSpanSize` :597, :601 [:573, :577]); `InitializeTrackSizes` grid_layout_algorithm.cc:1054 [:1038], `ComputeUsedTrackSizes` :1180 [:1164], `CompleteTrackSizingAlgorithm` :1207 [:1191], `CompleteFinalBaselineAlignment` :1381 [:1334].
- louis14: `gridTrackGeometry` (grid_layout.go:1830) becomes two `gridLayoutTrackCollection`s; `computeGridGeometry` (:327) splits into the stages; `spannedSize` reads the collection.
- Difference kept: louis14 indexes tracks where Blink has sets.
- Tests: the characterization test and the existing grid tests.

**3. The grid's min/max sizes become a method.**
- Blink: `GridLayoutAlgorithm::ComputeMinMaxSizes` grid_layout_algorithm.cc:262 [:257].
- louis14: the body of `measureGridMinMax` moves to `(*GridLayoutAlgorithm).ComputeMinMaxSizes`, as tables already do. Needs min_max_sizing.go (see "Files outside my list").
- Tests: `min_max_sizing_grid_test.go`, unchanged.

## PR 2: subgrids

**4. Which items are subgrids, and their alignment.**
- Blink: `GridItemData::GridItemData` grid_item.cc:169 [:151] (no layout or paint containment :210-211 [:189-190]); `AxisEdgeFromItemPosition` :18 [same], whose subgridded branch gives start edge plus stretch.
- louis14: `gridItem` gains the subgridded-axis flags, in the parent's axes, and opposite-direction flags; `newGridItemAxisData` (grid_item.go:54), `axisEdgeFromItemPosition` (:80).
- Tests: `subgrid` under a non-grid parent, on an out-of-flow grid and on a layout- or paint-contained grid acts as `none`; `align-self: start` on a subgrid still stretches.

**5. Lines of a subgrid.**
- Blink: `GridLineResolver` subgrid constructor grid_line_resolver.cc:41 [same], `SubgridSpanSize` :582 [:577], `HasStandaloneAxis` :588 [:583], `ComputeAutomaticRepetitionsForSubgrid` grid_layout_algorithm.cc:922 [:915].
- louis14: `gridLineResolver` gains span sizes and merged names: the parent's lines and areas inside the span, shifted, reversed for the opposite direction, transposed when orthogonal, plus the subgrid's own names. The explicit count is the span. See "The style.go gap" for the source of the names.
- Tests: inherited line name; inherited area; own name; `repeat(auto-fill, [a])`; a parent name used on several lines where only a later one is in the span; contain-subgrid's names do not reach the parent.

**6. Placement stays inside the subgridded axis.**
- Blink: `RunAutoPlacementAlgorithm` grid_placement.cc:51 [:52], `ClampGridItemsToFitSubgridArea` :354 [:348], `ClampMinorMaxToSubgridArea` :399 [:393].
- louis14: `autoPlace` (grid_layout.go:1260), `placeItemRowFlow` (:1374), `placeItemColumnFlow` (:1420) and `extendTracks` (:1469) add no implicit tracks in that axis.
- Tests: auto placement in a row subgrid and a column subgrid; an item past the last line; a span larger than the subgrid.

**7. The tree gets subgrid nodes and subgridded items.**
- Blink: `BuildGridSizingSubtree` grid_layout_utils.cc:862 [:644], `SubgriddedAreaInParent` :838 [:620], `CalculateInitialFragmentGeometryForSubgrid` :1098 [:875], `ForEachSubgrid` grid_layout_utils.h:286 [:226], `AppendSubgriddedItems` :378 [:297], `AdjustSubgriddedItemSpan` grid_node.cc:139 [same], `SubgriddedItemData` grid_sizing_tree.h:22 [same], `LookupSubgriddedItemData` grid_sizing_tree.cc:129 [same].
- louis14: `grid_sizing_tree.go`. Each subgrid node has its own `GridLayoutAlgorithm`, as `ForEachSubgrid` makes one. A subgridded item is a copy in the ancestor's axes, with a lookup to its own parent's tracks.
- Tests: spans of appended items for a nested subgrid, an orthogonal one and an rtl one.

**8. Tracks inherited from the parent.**
- Blink: `CreateSubgridTrackCollection` grid_layout_utils.cc:1151 [:922] and grid_track_collection.cc:638 [:614], `StartExtraMargin` / `EndExtraMargin` :570, :576 [:546, :552], `InitializeTrackCollection` grid_layout_utils.cc:1214 [:987].
- louis14: a constructor on `gridLayoutTrackCollection`, with the subgrid's gap (`normal` = the parent's).
- Tests: rows only, columns only, both; row gap larger, smaller and equal; margin, border and padding on both edges; rtl; orthogonal; nested.

**9. Sizing across subgrids.**
- Blink: `AccommodateSubgridExtraMargins` grid_layout_utils.cc:1356 [:1126], `ContributionSizeForGridItem` grid_layout_algorithm.cc:582 [:577], `ComputeSubgridMinMaxSizes` :337 [:332], `ComputeSubgridIntrinsicBlockSize` :347 [:342], `ComputeSubgridIntrinsicSize` :1389 [:1342], the extra column pass :301, :496 [:296, :488], `SubgridMinMaxSizesCache` subgrid_min_max_sizes_cache.h:13 [same], `ValidateMinMaxSizesCache` grid_layout_utils.cc:1245 [:1018].
- louis14: `columnSizingItems` (grid_track_sizing_algorithm.go:797), `rowSizingItems` (:984), `layoutRowContribution` (:884), `measureBlockSizeDependentColumns` (:1133). A subgrid contributes nothing in a subgridded axis. In a standalone axis its content size goes through the existing `computeMinMaxSizesOfGeometry` (which takes the content sizes as a function) and `ComputeBlockSizeForFragment`, so neither file changes.
- Difference: the cache sits on the sizing node, not on the box; louis14 rebuilds the tree per layout.
- Tests: auto rows sized by a subgrid's items, single-span and spanning; an empty subgrid's padding growing an auto track; an auto-width parent sized by a column subgrid; rows subgridded with auto columns.

**10. Baselines across a subgrid.**
- Blink: `ComputeGridItemBaselines` grid_layout_algorithm.cc:958 [:951], `ComputeBaselineAlignment` :1293 [:1282], `ResolveBaselinesInStandaloneAxes` :1345 [159 only], `CreateSubgridBaselines` grid_layout_utils.cc:1182 [:954] and grid_track_collection.cc:881 [:851], `GetExtraMarginForBaseline` grid_layout_utils.cc:144 [grid_layout_algorithm.cc:540].
- louis14: `computeGridItemBaselines` (grid_layout_utils.go:237), `extraMarginForBaseline` (:183).
- Tests: an item in a subgrid aligned with a sibling of the subgrid; the same with subgrid padding.

**11. Layout of a subgrid.**
- Blink: `GridLayoutSubtree` grid_subtree.h:46 with grid_data.h; `GetGridLayoutSubtree` core/layout/constraint_space.h [pin :797], `SetGridLayoutSubtree` constraint_space_builder.h [pin :628] (159 copies of these two not on disk); reuse in `ComputeGridGeometry` grid_layout_algorithm.cc:401 [:393] and `ComputeMinMaxSizes` :278 [:273]; `CreateConstraintSpaceForLayout` :1457 [:1410]; `PlaceGridItems` :1549 [:1785]; `PlaceGridItemsForFragmentation` :1728 [:1967].
- louis14: a new field and setter in constraint_space.go; `computeGridGeometry` returns early with the inherited data; `itemSpaceBuilderForLayout` (grid_layout.go:2225) fixes the size in subgridded axes; `PlaceGridItems` (:511) and `PlaceGridItemsForFragmentation` (:667) pass the child subtree; `cloneForResume` (grid_break_token_data.go:95) stays correct for a root with a subtree.
- Tests: percentage heights (the WPT case reduced); a subgrid in a fragmented grid; a grid without subgrids has the same geometry (PR 1's test).

**12. "No subgrid" comments.** No Blink analog: comment cleanup. grid_layout.go:65, :507, :660, :888, :1829; grid_layout_utils.go:181; grid_item.go:53, :79; grid_break_token_data.go:44. Each is resolved or corrected with the item that changes it.

## The style.go gap

style.go:10019, :10027 and :10114 compare the whole value with `subgrid`. With `subgrid [a] [b]` the axis is not seen as a subgrid, and every name would land on one line.

Proposed:
1. **style.go, three conditions**: replace the comparison with the package's existing `isIdentPrefix(strings.TrimSpace(val), "subgrid")` (css_parsing_utils.go). The `{IsSubgrid: true}` return at :10115 stays.
2. **New file `pkg/css/computed_grid_track_list.go`**, not in style.go: the line names of `grid-template-columns` or `-rows` with *all* positions per name, the auto-repeat names, their insertion point, and the non-auto-repeat line count. Mirrors `ComputedGridTrackList` (core/style/computed_grid_track_list.h, pin :25-109), filled as `StyleBuilderConverter::ConvertGridTrackList` does (core/css/resolver/style_builder_converter.cc:1694 [:1693]).
3. The line resolver reads that list for a subgrid's names and for the parent names it merges. style.go's maps keep only a name's first line, which may lie outside the subgrid's span. Ordinary grids keep their present first-line lookup.

Without approval for 1 and 2: bare `subgrid` works, parent names merge by first line only, and `subgrid [a] [b]` stays wrong.

## Files outside my list

| File | Lines | Change | PR |
|---|---|---|---|
| `pkg/layout/min_max_sizing.go` | 1293-1314 (`measureGridMinMax` after its nil-style guard), and 8 | the body becomes `return NewGridLayoutAlgorithm(ctx, node, space).ComputeMinMaxSizes()`; line 8, the `slices` import, goes because nothing else in the file uses it | 1 |
| `pkg/css/style.go` | 10019, 10027, 10114 | the condition above | 2 |
| `pkg/css/computed_grid_track_list.go` (new) | - | line-name list | 2 |
| `pkg/layout/grid_track_collection.go` (new) | - | the collection of item 2, named after Blink's file; it can go in grid_layout_utils.go instead | 1 |

If min_max_sizing.go cannot change, the old body must keep compiling against the new tree, and item 3 waits.

## Left out, and why

- **An auto-placed subgrid's span taken from its line-name list.** The brief asks for a test of it. I found no such step in Blink's grid code at either SHA: `SpanSizeFromPositions` grid_line_resolver.cc:722 [:717] returns 1 for auto/auto, and `ResolveGridPositionsFromStyle` :832 [:827] is the only place an item's indefinite span is made. css-grid-2 does define it. "Mimic Chrome" means span 1, so the test would assert 1.
- Grid lanes and gap decorations: out of scope in the brief. One `not ported:` comment where it matters.
- `foo 2` picking the second line named `foo`, named spans, and implicit tracks before the explicit grid, for ordinary grids: existing gaps in grid_line_resolver.go, separate from this ticket. They also limit items inside a subgrid.
- Telling subgrids about track changes caused by fragmentation: Blink does not do it either (grid_layout_algorithm.cc:2074-2077, :2159-2161 @ 159).

## Risks

- The local corpus has two tests that use subgrid, so the unit tests carry the proof.
- Item 9 is the hardest: louis14 measures row contributions by laying items out, and a subgridded item must be measured against its own parent's columns, not the root's.
- `subgrid` on a standalone axis stops being a 0px track and becomes `none`. Matches 159, but changes geometry for such pages.

## Gate

Both PRs: css-grid, css-align, css-sizing, css-multicol, css-break, css-contain. PR 1 must show no flip at all.

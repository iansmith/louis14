Adds `subgrid` for columns, rows or both, ported from Chrome 159.

Until now layout ignored the keyword: the `subgrid` track became a fixed 0px track, and the grid sized its own tracks instead of taking its parent's.

Fixes `css-grid/subgrid/item-percentage-height-001.html`. `css-contain/contain-subgrid-001.html` still passes.

**Not ready to merge.** Ian has not yet decided on the first item under "Where this differs from Chrome". The bugs that review rounds 3 and 4 found in subgrids are fixed.

## How it works

It follows Blink's structure. Line numbers below are at `feb46ee808abee961e9321277b70b55697d3f8ad` (Chrome 159). The code comments cite each function, also at `a9f50e522efa9005e6ec765a9a785c74f5c2c86b` where that differs.

- **One sizing tree.** A grid's tree (`grid_sizing_tree.go`) now has a node for each subgrid below it. The parent's track sizing sees the items of its subgrids, with the subgrid's margin, border, padding and gap difference added at its edges.
- **Inherited tracks.** A subgrid's track collection is cut from its parent's (`CreateSubgridTrackCollection`, `grid_track_collection.cc:638`).
- **Line names.** A subgrid's own names, its parent's names and its parent's areas are merged in `grid_line_resolver.go`. The parsing of `<line-name-list>` into names is in `computed_grid_track_list.go`.
- **Layout.** A subgrid gets its node through its constraint space (`gridLayoutSubtree`, Blink's `GridLayoutSubtree`, `grid_subtree.h:46`).
- **`min_max_sizing.go`:** in `measureNodeContentMinMax`, the `contain-intrinsic-size` override is skipped while a subgrid's contribution is measured. Nothing else in that file changes.

No exported symbol is renamed or changes its signature. In `style.go` only the three `subgrid` conditions change.

### The caches on `LayoutContext`

A subgrid is measured for the baselines of every grid around it. Without a cache the layouts doubled at each level. The new unexported field `subgrids` holds two caches. Its `measures` stand in for Blink's measure cache on the box (`LayoutBox::measure_cache_`, `layout_box.h:1332`, `layout_box.cc:2595-2616 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b`).

- **Key:** the node and its whole constraint space, which includes the inherited tracks, the gaps, the baseline requests and the fragmentation state.
- **Lifetime:** one computation of sizing baselines. It is dropped around every layout that stores results. So nothing that such a layout settles, scrollbars for example, can make an entry stale.
- **Side effects:** only measure passes read or fill it.
- **`orthogonalContributions`**, an older cache on the same context, works differently. It holds one entry per node, keyed by four sizes, is never dropped, and has no guard against scrollbars that settle between two measures. This PR leaves it as it is.

The second cache, `minMaxSizes`, keeps the intrinsic sizes of a subgrid from the measure of the grid around it to its layout, as Blink does on the box (`SubgridMinMaxSizesCache`, `subgrid_min_max_sizes_cache.h:13-44`). An entry is not used again once the subgrid's scrollbars or inherited tracks have changed. This is what LOU-1462 asked for.

One test of `measures` lays out the same node in two different spaces and expects two results. It is a guard: it also passed on the older code.

| Levels | 16 | 28 | 32 | 40 |
|---|---|---|---|---|
| Subgrid in subgrid | 988 layouts, 14 ms | 4,526, 51 ms | 6,580, 72 ms | 12,384, 128 ms |
| Subgrid with fixed rows, in turn with an ordinary grid | 388, 19 ms | 1,726, 109 ms | 2,500, 172 ms | 4,684, 374 ms |
| The same with auto rows | 28, 4 ms | 46, 8 ms | 52, 10 ms | 64, 13 ms |

Before the cache, the second row took 114,686 layouts and 12.2 s at 28 levels. The third took 24 s at 40 levels, because the min/max sizes doubled.

One shape still doubles, at every other level: an ordinary grid in a subgrid that also takes its rows from its parent (20, 80, 320, 1,280 layouts at 4, 8, 12, 16 levels). On master, stretched ordinary grids already double at every level (50, 770, 12,290, 196,610). Both need a layout cache on the box, as in Blink.

## Where this follows Chrome and not the spec

- An auto-placed subgrid spans 1 track. css-grid-2 derives the span from its line names.
- `subgrid` on a grid that is not a subgrid acts as a fit-content limit of zero when its tracks are sized.
- A subgrid's block contribution has no baseline shim.
- Under `contain: size`, a subgrid's items still count in its block contribution.
- Items of an orthogonal subgrid use the axis flags untranslated (`hasUntranslatedAutoBehaviors`).
- **A gutter that depends on the measuring.** When Chrome measures a subgrid that has tracks of its own, it sets their gutter to the plain gap. If those tracks have fixed sizes, nothing recomputes the gutter afterwards, so a percentage gap or distributed space is lost (`BuildSets` and `CompleteTrackSizingAlgorithm`, `grid_layout_algorithm.cc:1180-1270`). Example: `row-gap:10%` in a subgrid with fixed rows gives an item 16px in Chrome where the spec gives 10. This head does the same, and like Chrome measures a subgrid only when its size is needed. Chrome's own result also depends on how often it lays the grid out. If the viewport width changes while the page loads, a `width:auto` grid is laid out twice and shows the recomputed gutter. The numbers here are those of a single layout.

## Fixed after review rounds 3 and 4

Each has tests with Chrome 159's numbers, committed before the fix.

- Percentage rows of a subgrid whose height comes from `aspect-ratio` were 0.
- A percentage height under `align-items: last baseline` was resolved too early, in a subgrid with rows of its own.
- The gutter described above.
- A subgrid with a scrollbar of its own got a column 15px too narrow.
- A subgrid was measured even when its minimum contribution comes from its style alone (`overflow: hidden`, a `min-width` in a `minmax(auto, 40px)` column). That reset its gutter. This was a regression of the round 3 fixes.
- Percentage padding of a subgrid's item counted while the item was measured before its columns were known.
- The kept size of a subgrid was used again after a scrollbar had appeared in it.

## Where this differs from Chrome

- **On purpose, for Ian to confirm:** take a subgrid's item that asks for baseline alignment but whose percentage size made it fall back, in a track with no shared baseline. Chrome places it from an unset baseline, 2^25 px off the page. Here it gets its fallback alignment, as Chrome does in an ordinary grid (`TestSubgridItemWithoutSharedBaseline`).
- **LOU-1480:** a right-to-left subgrid narrower than its own padding has its item at 8, Chrome at 2. The cause is a clamp in `fragment_builder.go` that other boxes hit too.
- **A subgrid with `aspect-ratio` whose inline size is its own:** Chrome sizes its tracks at its intrinsic inline size and applies the ratio only in the final layout. This needs changes in `fragment_geometry.go` and `length_utils.go`.
- **Percentage margins and padding of an item in a vertical subgrid** whose columns run along the parent's rows count as 0 in the measure, as they do on master for items across the grid's axis. In one page Chrome is 32px high, this head 20.
- **A grid in a column flexbox or in multicol** is laid out twice here and once in Chrome, so the gutter described above can differ.
- **A subgrid with `overflow-y: auto` in a `min-content` column** can differ by the 15px of its horizontal scrollbar (in one page 5px high, Chrome 20). Ordinary blocks in that place also differ from Chrome by a scrollbar on master.
- **An empty subgrid broken over columns** that spans three equal implicit rows of its parent: its last fragment is 30px high, Chrome's 26.6875. Chrome treats the three rows as one set and applies the gap difference once per set. With explicit rows both give 30.
- **`justify-items: last baseline`:** in one page an item is off by 2px.
- **Nested fixed-size grids in multicol:** this breaks their overflowing content, Chrome doesn't. The same happens without subgrids.
- **`subgrid[a]`**, without a space before the bracket, is rejected by the shared value splitter. `[a]20px[b]` is too, on master.
- **`contain-intrinsic-size` on ordinary grids** is left to LOU-641.

Three test pages from the first review round were removed, because they fail for causes outside subgrids. In all three the grid `g` has `width:min-content`:

| Subgrid `s` | Chrome (x, width) | Here | Ticket |
|---|---|---|---|
| `width:calc(50% + 20px)`, column `25%` | s 0, 20 | s 0, 0 | LOU-1461 |
| `width:50%`, columns `minmax(25%,auto) minmax(auto,25%) minmax(10px,25%)` | a 0, 1.25; b 1.25, 0; c 1.25, 10 | a 0, 0; b 0, 0; c 0, 10 | LOU-1173 |
| `width:50%`, `column-gap:calc(10% + 4px)`, columns `25% 25%` | a 0, 0; b 4, 0 | a 0, 0; b 0, 0 | none yet, see below |

The third page fails because of `Style.ResolveGap` (`style.go:10255`), which is the same on master: a gap like `calc(10% + 4px)` becomes 0 instead of 4 when the available size is 0. Ordinary grids and flex containers with `width:0` show it too. With `base <= 0` in place of `base < 0` in that line, this page and all 81 variants of it match Chrome (76 do now). This PR may not change that function, so the line is left for its own ticket.

Left out: grid lanes and gap decorations. Subgrids aren't told about track changes made by fragmentation; Blink doesn't do that either.

## Checks

**Gate:** `wpt-gate.py` at head `87245758`, merge-base `89275b5d`, run in two parts: both parts **pass (exit 0)**, one test fixed, no new failures.

| Section | Failing before | After |
|---|---|---|
| css-grid | 7 | 6 |
| css-align | 0 | 0 |
| css-sizing | 6 | 6 |
| css-multicol | 5 | 5 |
| css-break | 0 | 0 |
| css-contain | 2 | 2 |

**Against Chrome 159:** WPT has only two subgrid tests here, so most of the evidence comes from these.

- `TestSubgridGeometry` has 155 pages, with every expected rectangle measured in Chrome 159.
- 6,342 random pages with subgrids, laid out at `387061c3` (before the fixes of rounds 3 and 4), at this head and in Chrome. 172 changed: 122 are closer to Chrome, 35 of them now exact, and 6 are further from it. No page went from exact to wrong. For the 1,355 of them used in the earlier rounds: 29 closer, 7 of them exact, 1 further. The 6 come from the limits listed here, from the missing automatic minimum of `aspect-ratio` boxes (also on master), and from pages where Chrome lays the grid out twice or ours shows a viewport scrollbar.
- 168 pages for measuring on demand, over both axes and both writing modes: all exact (100 at `387061c3`).
- An earlier check at `387061c3` took 139 random pages one by one: 2 differed because of subgrids, LOU-1480 and the empty subgrid above.
- The random pages use definite lines and avoid known bugs of ordinary grids. Elements that Chrome puts 2^25 px off the page are left out of the comparison.

**Grids without a subgrid** are laid out as before: 11,100 random grids are identical to the merge-base.

**Cost** for a grid nested 6 deep without subgrids, medians of 3 alternating runs. This and the table of nested levels above are measured at `87245758`:

| Items | Before | After | Allocations before | After |
|---|---|---|---|---|
| parallel | 14.96 ms | 15.39 ms (+3%) | 52,084 | 52,898 |
| orthogonal | 84.03 ms | 86.07 ms (+2%) | 297,673 | 299,450 |

The fixes of round 3 make one nesting do more layouts than `387061c3` (not measured again after round 4): horizontal ordinary grids in turn with vertical-rl subgrids. At depths 1, 3, 5 and 7 the counts go from 10, 56, 360, 2,396 to 12, 84, 552, 3,684, so about 1.5 times as many at the same rate of growth.

**Review:** four rounds of `/code-review high`.

- Rounds 1 and 2: every finding is fixed or listed above.
- Round 3, 8 findings: two bugs and one nit, now fixed; four are also on master without subgrids; one is refuted (the removed pages, which was agreed).
- Round 4, only the commits after `387061c3`, 4 findings: three bugs, now fixed. The fourth, a rounding residue in the gutter, did not show in 60 pages with fractional track sizes, so nothing was changed for it.
- The fixes for round 4 (`87245758`) have not been reviewed again.

## Commits

1. `e5d39824`: the tests, failing.
2. `d04867ab`, `ac1ab045`, `5ee5974d`: the implementation. `TestSubgridGeometry` first passes at `ac1ab045`.
3. `53852ac0`, `86bcdeef`, `0f0d380d`, `96f9ce09`: review round 1. Tests, the three removed pages, more tests, fixes.
4. `e210748a`, `9e3b0eb5`: the measure cache, test first.
5. `0fdac00f`, `387061c3`: review round 2, tests first.
6. `214d7f0a`, `ec3617d4`, `07203623`: review round 3, tests first.
7. `7a9afb6f`, `87245758`: review round 4, tests first.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

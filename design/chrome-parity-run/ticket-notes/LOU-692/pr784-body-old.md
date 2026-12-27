Adds `subgrid` for columns, rows or both, ported from Chrome 159.

Until now layout ignored the keyword: the `subgrid` track became a fixed 0px track, and the grid sized its own tracks instead of taking its parent's.

Fixes `css-grid/subgrid/item-percentage-height-001.html`. `css-contain/contain-subgrid-001.html` still passes.

**Not ready to merge.** Review round 3 found two more bugs in subgrids (see "Open after review round 3"), and Ian has not yet decided on the first item under "Where this differs from Chrome".

## How it works

It follows Blink's structure. Line numbers below are at `feb46ee808abee961e9321277b70b55697d3f8ad` (Chrome 159). The code comments cite each function, also at `a9f50e522efa9005e6ec765a9a785c74f5c2c86b` where that differs.

- **One sizing tree.** A grid's tree (`grid_sizing_tree.go`) now has a node for each subgrid below it. The parent's track sizing sees the items of its subgrids, with the subgrid's margin, border, padding and gap difference added at its edges.
- **Inherited tracks.** A subgrid's track collection is cut from its parent's (`CreateSubgridTrackCollection`, `grid_track_collection.cc:638`).
- **Line names.** A subgrid's own names, its parent's names and its parent's areas are merged in `grid_line_resolver.go`. The parsing of `<line-name-list>` into names is in `computed_grid_track_list.go`.
- **Layout.** A subgrid gets its node through its constraint space (`gridLayoutSubtree`, Blink's `GridLayoutSubtree`, `grid_subtree.h:46`).
- **`min_max_sizing.go`:** in `measureNodeContentMinMax`, the `contain-intrinsic-size` override is skipped while a subgrid's contribution is measured. Nothing else in that file changes.

No exported symbol is renamed or changes its signature. In `style.go` only the three `subgrid` conditions change.

### The measure cache on `LayoutContext`

A subgrid is measured for the baselines of every grid around it. Without a cache the layouts doubled at each level. The new unexported field `subgridMeasures` stands in for Blink's measure cache on the box (`LayoutBox::measure_cache_`, `layout_box.h:1332`, `layout_box.cc:2595-2616 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b`).

- **Key:** the node and its whole constraint space, which includes the inherited tracks, the gaps, the baseline requests and the fragmentation state.
- **Lifetime:** one computation of sizing baselines. It is dropped around every layout that stores results. So nothing that such a layout settles, scrollbars for example, can make an entry stale.
- **Side effects:** only measure passes read or fill it.
- **`orthogonalContributions`**, the existing cache beside it, works differently. It holds one entry per node, keyed by four sizes, is never dropped, and has no guard against scrollbars that settle between two measures. This PR leaves it as it is.

One test measures the same node in two different spaces and expects two results. It is a guard: it also passed on the older code.

| Levels | 16 | 28 | 32 | 40 |
|---|---|---|---|---|
| Subgrid in subgrid | 988 layouts, 14 ms | 4,526, 51 ms | 6,580, 72 ms | 12,384, 128 ms |
| Subgrid with fixed rows, in turn with an ordinary grid | 388, 18 ms | 1,726, 122 ms | 2,500, 165 ms | 4,684, 358 ms |
| The same with auto rows | 28, 4 ms | 46, 8 ms | 52, 9 ms | 64, 13 ms |

Before the cache, the second row took 114,686 layouts and 12.2 s at 28 levels. The third took 24 s at 40 levels, because the min/max sizes doubled.

One shape still doubles, at every other level: an ordinary grid in a subgrid that also takes its rows from its parent (20, 80, 320, 1,280 layouts at 4, 8, 12, 16 levels). On master, stretched ordinary grids already double at every level (50, 770, 12,290, 196,610). Both need a layout cache on the box, as in Blink.

## Where this follows Chrome and not the spec

- An auto-placed subgrid spans 1 track. css-grid-2 derives the span from its line names.
- `subgrid` on a grid that is not a subgrid acts as a fit-content limit of zero when its tracks are sized.
- A subgrid's block contribution has no baseline shim.
- Under `contain: size`, a subgrid's items still count in its block contribution.
- Items of an orthogonal subgrid use the axis flags untranslated (`hasUntranslatedAutoBehaviors`).

## Open after review round 3

Both are confirmed against Chrome 159. They are not fixed in this head, since the three review rounds are used up.

1. **Percentage rows, height from `aspect-ratio`.** `grid-template-columns:subgrid; grid-template-rows:50% 50%; aspect-ratio:1` in a 400px wide grid with one auto column: Chrome makes both rows 200px, this head 0.
2. **Percentage height under `align-items: last baseline`** in a subgrid with its own rows, in a 52px high grid: an item with `height:100%` and 27px of content is 27px high in Chrome, 2px here when its neighbour is 25px high.

Also a nit: some citations in `computed_grid_track_list.go` and one in `grid_line_resolver.go` have no line numbers.

## Where this differs from Chrome

- **On purpose, for Ian to confirm:** take a subgrid's item that asks for baseline alignment but whose percentage size made it fall back, in a track with no shared baseline. Chrome places it from an unset baseline, 2^25 px off the page. Here it gets its fallback alignment, as Chrome does in an ordinary grid (`TestSubgridItemWithoutSharedBaseline`).
- **LOU-1480:** a right-to-left subgrid narrower than its own padding has its item at 8, Chrome at 2. The cause is a clamp in `fragment_builder.go` that other boxes hit too.
- **An empty subgrid broken over columns** that spans three equal implicit rows of its parent: its last fragment is 30px high, Chrome's 26.6875. Chrome treats the three rows as one set and applies the gap difference once per set. With explicit rows both give 30.
- **`justify-items: last baseline`:** in one page an item is off by 2px.
- **Min/max sizes cache:** it lives as long as the sizing tree. Blink keeps it on the box, where it outlives the min-content pass (LOU-1462).
- **Nested fixed-size grids in multicol:** this breaks their overflowing content, Chrome doesn't. The same happens without subgrids.
- **`subgrid[a]`**, without a space before the bracket, is rejected by the shared value splitter. `[a]20px[b]` is too, on master.
- **`contain-intrinsic-size` on ordinary grids** is left to LOU-641.

Three test pages from the first review round were removed, because they fail for causes outside subgrids. In all three the grid `g` has `width:min-content`:

| Subgrid `s` | Chrome (x, width) | Here | Ticket |
|---|---|---|---|
| `width:calc(50% + 20px)`, column `25%` | s 0, 20 | s 0, 0 | LOU-1461 |
| `width:50%`, columns `minmax(25%,auto) minmax(auto,25%) minmax(10px,25%)` | a 0, 1.25; b 1.25, 0; c 1.25, 10 | a 0, 0; b 0, 0; c 0, 10 | LOU-1173 |
| `width:50%`, `column-gap:calc(10% + 4px)`, columns `25% 25%` | a 0, 0; b 4, 0 | a 0, 0.5; b 4.6875, 0.5 | LOU-1462 |

Left out: grid lanes and gap decorations. Subgrids aren't told about track changes made by fragmentation; Blink doesn't do that either.

## Checks

**Gate:** `wpt-gate.py` at head `387061c3`, merge-base `89275b5d`, run in two parts: both **PASS, exit 0**. No new failures.

| Section | Failing before | After |
|---|---|---|
| css-grid | 7 | 6 |
| css-align | 0 | 0 |
| css-sizing | 6 | 6 |
| css-multicol | 5 | 5 |
| css-break | 0 | 0 |
| css-contain | 2 | 2 |

**Against Chrome 159:** WPT has only two subgrid tests here, so most of the evidence comes from these.

- `TestSubgridGeometry` has 120 pages, with every expected rectangle measured in Chrome 159.
- 139 random pages with subgrids were compared with Chrome at this head. 2 differ because of subgrids: LOU-1480 and the empty subgrid above. Pages that differ without a subgrid too are not counted.
- The random pages use definite lines and avoid known bugs of ordinary grids. Elements that Chrome puts 2^25 px off the page are left out of the comparison.

**Grids without a subgrid** are laid out as before: 11,100 random grids are identical to the merge-base.

**Cost** for a grid nested 6 deep without subgrids, medians of 3 alternating runs:

| Items | Before | After | Allocations before | After |
|---|---|---|---|---|
| parallel | 15.13 ms | 15.76 ms (+4%) | 52,096 | 52,178 |
| orthogonal | 85.04 ms | 87.63 ms (+3%) | 297,673 | 297,762 |

**Review:** three rounds of `/code-review high`. The findings of rounds 1 and 2 are fixed or listed above. Of the 8 in round 3, two are the open bugs, one is the nit, four are also on master without subgrids, and one is refuted (the removed pages, which was agreed).

## Commits

1. `e5d39824`: the tests, failing.
2. `d04867ab`, `ac1ab045`, `5ee5974d`: the implementation. `TestSubgridGeometry` first passes at the last of these.
3. `53852ac0`, `86bcdeef`, `0f0d380d`, `96f9ce09`: review round 1. Tests, the three removed pages, more tests, fixes.
4. `e210748a`, `9e3b0eb5`: the measure cache, test first.
5. `0fdac00f`, `387061c3`: review round 2, tests first.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

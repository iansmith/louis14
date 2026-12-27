# LOU-516 length-entry audit

Line numbers are louis14 at 1266fee8. Blink is cited as `file:line` at
a9f50e522efa9005e6ec765a9a785c74f5c2c86b, then `/` the line at
feb46ee808abee961e9321277b70b55697d3f8ad when it differs. Paths are under
`third_party/blink/renderer/`.

How Blink cuts a float length: `MinimumValueForLength` / `ValueForLength`
(platform/geometry/length_functions.cc:60-86) and `LayoutUnit(float)`
(platform/geometry/layout_unit.h:127) truncate. Below, "LayoutUnit()" means that.

Verdicts: OK = already truncated; FIX = needs truncation, fixed in this PR;
ROUND = Blink rounds or snaps instead; OUT = out of my files (follow-up);
NL = not a specified length (presence test, keyword, derived size).

## Files held

### fragment_geometry.go
| line | value | Blink converter | verdict |
|---|---|---|---|
| 144 | border widths | snapped at computed-value time (LOU-1368 owns) | ROUND |
| 160-164 | padding | ComputePadding, core/layout/length_utils.cc:1514 / :1518 | OK (lengthEdges) |
| 188-196 | scrollbar 17/10px | constants, LOU-882 | NL |
| 241-247 | isAutoSizeValue | presence | NL |
| 377-386 | margins | ComputePhysicalMargins, length_utils.cc:1443 | OK (lengthEdges) |
| 400 | margin auto flags | - | NL |
| 512-558 | inline size: length, %, calc | ResolveInlineLengthInternal, length_utils.cc:29 | OK (applyBoxSizing*) |
| 564-641 | min/max inline size | same | OK |
| 646-757 | min/max/block size | ResolveBlockLengthInternal, length_utils.cc:162 | OK |
| 420, 552-748 | percent | MinimumValueForLength kPercent | OK (layoutunit.ResolvePercent truncates; float64 product where Blink's is float) |
| 462, 476 | `declared < 0` | clamp after truncation | OK |
| 978-1033 | aspect-ratio transfer | derived arithmetic (Blink works in LayoutUnit) | NL, follow-up |
| 1103-1124 | fit-content() argument | ResolveInlineLengthInternal kFitContent | OK |
| 1163-1243 | `== Indefinite` | on clamped, non-negative sizes | OK |

### length_utils.go
| line | value | Blink converter | verdict |
|---|---|---|---|
| 88-91 | gap (flex, grid) | RowGap, flex/flex_layout_algorithm.cc:155; CalculateGutterSize, grid/grid_track_sizing_algorithm.cc:156 | OK |
| 97-103 | multicol column/row gap | ResolveColumnGapForMulticol :1356 / :1358, ResolveRowGapForMulticol :1370 / :1372 (length_utils.cc) | OK |
| 107-109 | column-width | ResolveUsedColumnCount, length_utils.cc:1311 / :1313 | OK |
| 208 | indefinite inline sentinel | available size | NL |
| 573-592 | contain-intrinsic-size | LayoutBox::OverrideIntrinsicContent*Size, core/layout/layout_box.cc:1271 / :1174 | OK |
| 406-532 | aspect-ratio | a ratio | NL |

### flex_layout.go
| line | value | Blink converter | verdict |
|---|---|---|---|
| 1278 | line-clamp x line-height | no Blink analog (Blink counts lines); number line-height truncated by GetLineHeight, fixed ones see css/style.go below | NL |
| 1431, 1710, 1939, 2067, 2230, 3249 | margins | ResolveMargins | OK |
| 1763-1768 | flex-basis `v < 0` | validity test on the raw value | NL |
| 1810-1836 | auto flex basis | ResolveInlineLengthInternal | OK |
| 1847-1896 | flex-basis length, %, calc | ResolveInlineLengthInternal | OK (contentBasis truncates) |
| 1860-1895 | `v >= 0` on negative calc() | Blink clamps calc() to 0; louis14 ignores it (not truncation, older than this PR) | follow-up |
| 2170-2185 | max main size | Resolve* | OK |
| 3409-3410 | gaps | RowGap, :155 | OK |
| 3454 | margin auto flags | - | NL |
| 3487-3500 | min main size | Resolve*MinSize | OK |
| 3636-3725 | suggestions, `-1` sentinel | from Resolve*, non-negative | OK |
| 3751-3770 | percent presence | - | NL |

### grid_layout.go, grid_track_sizing_algorithm.go
| line | value | Blink converter | verdict |
|---|---|---|---|
| algorithm 99-144 | track length, %, minmax, fit-content | InitializeSets, grid/grid_track_collection.cc:1216-1243 / :1258-1285 | OK |
| algorithm 99-144 | negative calc() track | Blink clamps to 0; louis14 keeps it (older than this PR) | follow-up |
| layout 779-815 | auto-repeat template | CalculateAutomaticRepetitions, grid/grid_layout_utils.cc:185 / :316 | OK |
| layout 82-83, 138, 175, 404-405; algorithm 1142 | gaps | CalculateGutterSize, :156 | OK |
| layout 190-196; algorithm 933, 1069-1110 | keyword / presence; min via Resolve* | - | NL / OK |
| layout 321, 1340; algorithm 1018-1296 | margins | ResolveMargins | OK |

### multicol_layout.go
| line | value | Blink converter | verdict |
|---|---|---|---|
| 227-228, 532 | column-width / -height presence, `< 0` = auto | - | NL |
| 546-550 | column-height (rowHeight) | `LayoutUnit(Style().ColumnHeight())`, core/layout/column_layout_algorithm.h:241 / :246 | **FIX**, done in 6246bca4 |
| 652-653, 696 | column width, gaps | as length_utils.go | OK (the used column width stays a float: LOU-1371) |
| 702 | column rule | painting; width snaps | ROUND |
| 1306, 1503 | margins | ResolveMargins | OK |

### min_max_sizing.go
| line | value | Blink converter | verdict |
|---|---|---|---|
| 99-107, 433-458 | fit-content, keywords | ResolveInlineLengthInternal | OK |
| 290, 663, 1031, 1252, 1264, 1637, 1655 | margins | ResolveMargins | OK |
| 584-599 | column width, gap | as length_utils.go | OK |
| 765 | text-indent | MinimumValueForLength, core/layout/inline/line_breaker.cc:856 / :860 | needs truncation, **not changed: paired with inline_layout.go:748** (below) |
| 867 | percent inline size | ResolveInlineLengthInternal | OK |
| 959, 1296 | gaps | as above | OK |
| 1329-1359 | flex-basis | ResolveInlineLengthInternal | OK |
| 1436-1454 | `>= 0`, `== Indefinite` | computed sizes | NL |

text-indent pairing, measured: with min_max_sizing.go alone truncating, 1440 of
1500 shrink-to-fit floats of text wrap, against 28 at head (the same 28 at the
merge-base). The line breaker compares against the raw indent, so the two sites
must change in one commit.

### intrinsic_sizing.go
| line | value | Blink converter | verdict |
|---|---|---|---|
| 156 | border, padding | ComputeBorders / ComputePadding | ROUND / OK |
| 184-205 | SVG width/height/viewBox attributes | natural size, not a CSS length | NL |

### table_layout.go
| line | value | Blink converter | verdict |
|---|---|---|---|
| 84-86, 1719-1727 | cell/column width, min, max | InlineSizesFromStyle, core/layout/table/table_layout_algorithm_types.cc:39-53 | OK (cellFixedLength; a negative calc() is not clamped to 0, older than this PR, follow-up) |
| 914, 1526-1535, 1687 | row/section block size | `LayoutUnit(height.Pixels())`, core/layout/table/table_layout_utils.cc:314 / :315 | OK |
| 2307 | `specifiedBlockSize(..) != Indefinite` | Blink clamps calc() to 0, so the row is constrained | **FIX**: a truncated calc(-1px) equals the sentinel (-1); confirmed by running (rows 50/50, merge-base 10/90); done in 6246bca4 (`max(0, truncateLength(v))`) |
| 1059, 1171, 2117 | margins | ResolveMargins | OK |
| 2175-2177 | border-spacing | ComputedStyle::TableBorderSpacing, core/style/computed_style.h:2105 / :2120 | OK |
| 2298 | row percent | a percentage | NL |
| 2503-2560 | percent rows share the excess | derived; Blink computes a target, table_layout_utils.cc:1149 / :1152 | NL (behavior difference) |

### writing_mode_converter.go, relative_utils.go
| line | value | Blink converter | verdict |
|---|---|---|---|
| writing_mode 256-257 | insets (relative, out of flow) | ResolveInset, core/layout/relative_utils.cc:36 / :37; ComputeOutOfFlowInsets, core/layout/absolute_utils.cc:473 / :475 | OK |
| relative 30-72 | insets | pass through PhysicalInsetsToLogical | OK |
| relative 41 | `== Indefinite` | container size | NL |

## Out of my files (not edited)

| site | value | Blink converter | verdict |
|---|---|---|---|
| pkg/layout/inline_layout.go:748 | text-indent (with min_max_sizing.go:765) | line_breaker.cc:856 / :860 | OUT, needs truncation |
| pkg/layout/inline_box_state.go:517 (css/style.go:8795) | vertical-align length/% | `ValueForLength(length, line_height)`, core/layout/inline/inline_box_state.cc:1314 / :1338 | OUT, needs truncation |
| pkg/layout/table_types.go:170 | percent column inline size | `LayoutUnit(*percent * size / 100)`, core/layout/table/table_layout_algorithm_types.h:107 | OUT, needs truncation |
| pkg/layout/engine.go:769 | sticky insets | MinimumValueForLength | OUT, needs truncation |
| pkg/css/style.go GetLineHeight, length and % branches | line-height px/em/% | ComputedLineHeightAsFixed, `FromFloatRound`, core/style/computed_style.cc:2456 / :2476 | ROUND (kept raw) |
| pkg/css/style.go:9083 GetColumnHeight | negative calc() reads as auto | Blink clamps to 0 | OUT (not truncation) |
| pkg/css GetFlexBasisValue | negative calc() reads as auto | Blink clamps to 0 | OUT (not truncation) |
| pkg/css/style.go `lh` unit | truncates the font size | used line height rounds it | OUT |
| pkg/layout/{out_of_flow_layout.go:477, positioned_root.go:261} | insets | go through PhysicalInsetsToLogical | OK |
| pkg/layout/{block_layout.go:184, out_of_flow_layout.go:483-894, positioned_root.go:267, :363, grid_item.go:87, fieldset_layout_algorithm.go:32, inline_box_state.go:267-300} | presence / auto-margin flags | - | NL |
| pkg/layout/table_layout_utils.go:100-130 | percentages | - | NL |

## Sentinel check by running (6246bca4 against the merge-base)

179 layouts (every property kind above), each with calc(-1px), calc(-1.01px),
calc(-10px) and -1px. calc(-1px) lays out the same as at the merge-base in all
of them. calc(-1.01px), which now truncates to -1px, lays out as calc(-1px)
does in all but the table with `text-indent` (read raw, above). So the row
height was the only place truncation newly met the -1 sentinel.

## /code-review round 1 (head 6246bca4)

No missing row, no new sentinel collision, no wrong verdict. Older than this PR,
listed as PR follow-ups: grid auto-repeat count (grid_layout.go
expandAutoFillFit), negative calc() border-spacing and table-cell padding.
Refuted by running: a percent calc() row height is not taken as fixed
(GetLength returns ok=false for it). Nits: citation added; the duplicate
conversion in GetLineHeight stays a follow-up (orchestrator: leave layoutunit).

## Head 488bd3e9

Comment-only citation; css-tables re-gated PASS; pushed. No review comments on the PR.

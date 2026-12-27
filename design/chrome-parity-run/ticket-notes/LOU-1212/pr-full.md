## What was wrong

louis14 had no display value for `table-column` and `table-column-group`. Only `<col>` and `<colgroup>`, recognised by tag, acted as columns. Any other element with one of these displays became a block or an anonymous table cell, so `css-contain/contain-paint-cell-001` painted boxes Chrome does not make.

## What changes

Both are display values, `<col>` and `<colgroup>` get theirs from the UA styles, and the tag tests are gone. The tree builder and the table now follow Blink's `LayoutTableColumn`:

- A column or group outside a table gets an anonymous table around it. In a row or a row group it is wrapped like any other stray child, and the wrapper gets the missing table too.
- A column has no children, and a group has only columns. Anything else in them makes no box and does not count, neither in counters, `reversed()` ones included, nor in the numbering of an `<ol reversed>`. This includes the content of a column's own `::before` and `::after`.
- Replaced elements, form controls and fieldsets are never columns.
- Floated, absolutely positioned, flex and grid items with these displays become blocks.
- Columns are collected as `VisitLayoutTableColumn` does. A group's width goes to columns that have none (not with `table-layout: fixed`), and widths are read along the table's inline axis.
- In a group with a width, a column's `max-width` has no effect. Blink reads it and never applies it (`TableTypes::CreateColumn`). A column outside such a group, and the group itself, are still limited by their own `max-width`, as before; Chrome does not do that.
- A column no cell reaches adds a column to the grid when it has a width or a percentage, or the table is fixed. Trailing columns without one are dropped, as before.
- `span` is read in one place, from `<col>` and `<colgroup>` only, and limited to 1000, also when the number overflows.

Expected values in the new tests were measured in Chrome 159, except those for `reversed()`, which Chrome does not ship: they follow CSS Lists 3.

## Blink reference

All @ `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`, under `core/`:

- `LayoutTableColumn::CanHaveChildren` / `IsChildAllowed` / `UpdateFromElement`: `layout/table/layout_table_column.cc:118-129`, `:152-172`
- `VisitLayoutTableColumn`: `layout/table/layout_table_column_visitor.h:34-79`
- `ColumnConstraintsBuilder`: `layout/table/table_layout_utils.cc:336-393`
- `TableTypes::CreateColumn`: `layout/table/table_layout_algorithm_types.cc:86-115`
- `ApplyCellConstraintsToColumnConstraints`: `layout/table/table_layout_utils.cc:90-118`
- `HTMLTableColElement::ParseAttribute`: `html/html_table_col_element.cc:62-74`
- `LayoutTheme::AdjustStyle`: `layout/layout_theme.cc:296-309`
- `ListItemOrdinal::Get` / `NextListItem`: `html/list_item_ordinal.cc:66-74`, `:118-145`

## Tests fixed

`css-contain/contain-paint-cell-001`

## Comparison with Chrome

15,456 generated tables (`<col>`/`<colgroup>` and the display values, auto and fixed layout, spans, widths, `box-sizing`, percentages, 2,160 of them right-to-left or `vertical-rl`), widths compared with Chrome 159 to 1/32 px:

| | Equal to Chrome |
|---|---|
| Merge-base | 4,981 |
| This branch | 11,964 |

24 cases were equal at the merge-base and are not any more:

- 22 with a display-value column. The merge-base ignored these columns, which happened to give Chrome's result. They now behave as `<col>` and `<colgroup>` already did: 10 have a 500px column that Chrome shrinks and louis14 does not, 12 have a `max-width` below the column's own width.
- 2 with `<colgroup style="min-width:60px"><col style="width:30%">` and a `colspan="2"` cell. The merge-base wrongly counted the group's `min-width`, which Blink ignores without a width. That hid a fault in `DistributeColspanCellToColumnsAuto` (`table_layout_utils.go:539-541`): it gives width to an empty column that Blink skips as mergeable. The same table without the `min-width` is wrong at the merge-base too.

A second set of 6,480 tables with columns that no cell reaches goes from 1,862 to 5,736 equal. 6 cases there were equal at the merge-base and are not any more: `table-layout: fixed`, border spacing, a `colspan="2"` cell and then `<col style="width:0">`. The merge-base ignored that column, and its cell was also one spacing too narrow, because a spanning cell's width leaves out the spacing between its columns (`table_layout.go:398`). The two faults cancelled out. Now only the second is left.

Each of these four causes is older than this branch and is left to a follow-up.

One known gap in the new behaviour: an empty column without a width that sits before a column with one takes border spacing, which Blink does not give it (66px instead of 61px for a one-cell table with 5px spacing). The merge-base was further off (26px).

## Gate

Head `a0a27461`, merge-base `01ac8423`: PASS in all 16 sections, no new failures.

css-text, css-contain, css-ruby, css-writing-modes, css2, css-sizing, css-break, css-flexbox, css-multicol, css-tables, css-display, css-variables, css-backgrounds, css-pseudo, css-grid, css-position.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

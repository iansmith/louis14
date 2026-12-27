# LOU-1496 notes

Branch fix/LOU-1496-nested-selector-list, merge-base 79207eb8.
RED fa5dc880, fix 860461ef.

## Found in passing, not fixed (master already differs from Chrome 159 for a single selector)

- `&` inside an attribute string is substituted: `.a { [data-x="&"] {} }` matches nothing.
- An escaped `\&` is substituted: `.a { c\& {} }` drops the rule (with a list: the whole list).
- A list with an invalid selector at TOP level still expands its nested rules:
  `b,,c { .e {} }`, `.a, !c { .e {} }` (the parent's own declarations are dropped).
- A nested leading-combinator selector that also names `&` (`> b &`) gets no implicit anchor.
- css_style_sheet.go:231 writes the loop isValidSelectorList now does (file outside this ticket).

PR https://github.com/iansmith/louis14/pull/791, head 860461ef. Gate exit 0. /code-review high: 1 round, no new bug.
Also found by the review (reproduced in louis14 by the reviewer; Chrome not run), all older than the PR:
- `@scope (.a) { b,,c {} }` and `@scope (.a) { b, {} }` also match the scope root (style_scope.go:393, `*|*& `).
- `.a { > & {} }` matches .a itself (a case of the leading-combinator item above).
- isValidSelector accepts a lone `.` and unknown pseudo-classes, so `.a { b, . {} }` still applies to b.

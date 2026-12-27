# Follow-ups from LOU-1545 / #832 (no tickets filed). Fonts: Ahem ("A") and Liberation Serif from louis14/fonts. "V": confirmed by me in Chrome 159; "R": measured by review round 3 only.
1. V Animated background + `background: inherit` under ::first-line: animated-inherit-first-line.html (#a ::before: Chrome yellow, louis14 blue; #b keyframe inherit: Chrome blue, louis14 yellow). Fix in pkg/css: record per property whether the winning value, animations included, is `inherit` (activeInterpolations.apply), instead of comparing values in Style.InheritsExplicitly.
2. Pre-existing: `<ruby><span style="border:3px solid;padding:4px">X</span><rt>y</rt></ruby>`: the span's border and padding in a ruby base are not painted.
3. Pre-existing (review round 2, not run in Chrome by me): a font-relative background-size/-position that a box inherits from ::first-line (`p::first-line{background-size:1em 1em;font-size:40px}`, span with background: inherit and its own font size) resolves against the child's font.
4. V Block caret before a text in a padded inline box: `<div contenteditable style="font:20px/60px Ahem;caret-shape:block">a<b style="font-size:40px;font-weight:400;padding:10px">b</b></div>`, offset 1: Chrome 20-40 x 26-46 (1ch of its own text), louis14 20-60 x 10-50.
5. V No caret in an editable inline element: `<div contenteditable style="display:inline;font:20px/60px Ahem;padding:10px;background:silver">ab</div>`, offset 1: Chrome a 1px bar at x 30, y 20-40; louis14 none.
6. V Text inside display:none in an editable block: Chrome paints the empty block's caret, louis14 none. `<div contenteditable><span style="display:none">ab</span></div>`.
7. The `hidden` attribute does not hide: `<b hidden>b</b>` gets a box in louis14.
8. V Box in <rt> is as wide as its text, Chrome's as the column.
9. selectionRectCrossAxis unites with the line box only when the text's direct parent is the line box; Blink always does (not checked in Chrome).
10. R The ten of review round 3: see RESUME.md.

# F7b (LOU-1203): the five text-emphasis tests, louis14 @ ce9c4ed0 against Chrome 159 screenshots

Chrome's screenshots: ~/louis14/scratch/chrome159-screens/. louis14: output/reftests of the worktree. "dark" = luma < 128.
Rows/columns are device pixels of the 800x600 screenshot.

## text-emphasis-line-height-001a, -001b (lang=ja on the div; louis14's two test renders are byte-identical, Chrome's are one hash)
| | Chrome test | louis14 test | Chrome ref | louis14 ref |
|---|---|---|---|---|
| border line | row 50 | row 50 | row 50 | row 50 |
| marks (dark rows) | 51-68 | 51-68 | 51-67/68 | 51-67/68 |
| mark columns, 5 marks | 19-36, 59-76, 99-116, 139-156, 179-196 | same | same (ruby) | same |
| mark dark pixels each | 251 | 248 | 247-251 | 244-248 |
| base text columns | 10-46, 49-86, 92-124, 132-163, 181-201 | same | same | same |
| base text rows | 69-106 | 69-105 | 68-105 | 68-104 |
| row profile of the marks | 20 50 60 70 80 80 80 90 90 90 90 85 80 80 70 60 50 30 | 20 50 60 70 80 80 80 90 90 90 90 80 80 80 70 60 50 20 | one row up | one row up |
Test vs ref: Chrome rows 51-106 (966 px), louis14 rows 51-105 (2464 px). Same cause: the whole line (marks and base text)
is one pixel lower in the test than in the reference. The pixel counts differ because louis14 antialiases and Chrome's
screenshot is aliased; the last text row (106 in Chrome) is the aliased bottom edge of the kanji (Chrome's Noto Sans CJK JP,
louis14's bundled Noto Sans CJK SC).

## text-emphasis-line-height-001z (textarea, `all: inherit`: the content language is not ja inside it, in both engines)
| | Chrome test | louis14 test |
|---|---|---|
| marks: small dot, rows | 56-64 | 56-64 |
| mark columns (cells 0, 1, 4) | 24-31, 64-71, 184-191 | 23-30, 63-70, 183-190 |
| mark row profile | 20 30 40 40 40 40 40 30 20 | 20 30 40 40 40 40 40 30 10 |
| base text rows | 70-105 | 69-105 |
Reference as above. Test vs ref: Chrome rows 51-105 (1755 px), louis14 rows 51-105 (3169 px). Same cause: the test's marks
are the small dot of the default-language fallback font and the reference's are the large CJK dot of lang=ja.
The small dot is one pixel left of Chrome's: see below.

## text-emphasis-position-over-left-001, -over-right-001 (no lang)
| | Chrome test | louis14 test | Chrome ref | louis14 ref |
|---|---|---|---|---|
| marks rows (dark) | 87-90 | 87-90 | 88-91 | 88-91 |
| marks columns | 17-20, 37-40, 57-60 | 16-19, 36-39, 56-59 | 17-20, ... | 16-19, ... |
| base text | x 9-120, y 95-114 | same | same | same |
| second block (ruby in both) | identical | identical | | |
Test vs ref: Chrome rows 87-91 (24 px), louis14 rows 87-92 (72 px; row 92 is an antialiased edge). Same cause: the marks are
one pixel higher in the test than in the reference's ruby text; nothing else differs.

## The one difference left
The small dot (Liberation, no content language) is one pixel left of Chrome's in the test AND in the reference's ruby text,
at 10px and at 20px. The centred pen is fractional (x = 21.96 for the 20px mark); mazarin floors the pen
(drawTextUntransformed, see render.go slantedPenOffset's comment) where Skia without subpixel positioning rounds it.
General text paint, not emphasis; not changed here.

## text-emphasis-line-height-002a, -002b (new failures of this PR; Chrome fails them too)
Chrome's screenshots (same wpt.fyi run): chrome-lh2-test.png sha1:1c38d8a3d206a058c7533a6c52ce2821ffd49908,
chrome-lh2-ref.png sha1:f78cd8df96ad6b284ec47a1089dca0c9cfad41d8, in this directory.
| | Chrome test | louis14 test | Chrome ref | louis14 ref |
|---|---|---|---|---|
| base text rows | 48-85 | 48-84 | 48-85 | 48-84 |
| marks rows | 88-105 | 88-105 | 86-103 | 86-103 |
| border line | row 107 | row 107 | row 106 | row 106 |
Test vs ref: Chrome box x 8-791 y 86-107 (1928 px), louis14 box x 8-791 y 86-107 (2208 px). Same cause: the under marks are
two pixels lower in the test than the reference's ruby text and the block is one pixel taller.
Before this PR the mark was Liberation's small dot and the test happened to match the reference.

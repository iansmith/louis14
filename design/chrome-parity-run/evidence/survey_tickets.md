# Open Linear backlog triage, louis14 @ de13d8c9 (2026-12-22)

475 open tickets (461 backlog, 14 active). Classes: P 290, S 88, T 55, N 28, X 10, C 4.

T = fixes an in-scope test; P = Blink-parity gap, no in-scope test; N = no behaviour change; X = test infra; S = stale or done; C = Chrome fails too.
'Probe' = an HTML/CSS snippet run through this tree. 'By test only' = the named test passes and nothing else was checked. 'Inferred' = matched from the ticket text and the test source, not traced.

In-scope tests with no ticket (24, outside css-text): css-backgrounds/background-image-shared-stylesheet, bg-color-with-gradient; css-color/system-color-hightlights-vs-getSelection-001, -002; css-fonts/font-language-override-01, font-size-adjust-014, font-variant-emoji-003, -004, -005, rcap-in-monospace, rex-in-monospace, small-caps-001, -002, standard-font-family, standard-font-family-6; css-inline/vertical-align-length-001; css-nesting/nesting-basic; css-overflow/overflow-clip-003; css-sizing/dynamic-available-size-iframe; css-ui/text-overflow-string-006, -007; selectors/has-display-none-checked, popover-open-with-has-sibling-selector, remove-hovered-element.

| id | class | area | importance | reason |
| -- | -- | -- | -- | -- |
| LOU-1312 | T | layout-block/flex/grid/table | M | grid-baseline-align-001 (its -002/-003 mixed-baseline part is X) |
| LOU-1311 | P | text | M | No synthetic bold on fallback faces (oblique landed in LOU-1245) |
| LOU-1310 | P | svg | M | <use> to other documents, <use> in <clipPath>, listeners, id-observer invalidation |
| LOU-1309 | T | text | H | 8 css-text regressions between 3acd6eb7 and 7df7b63f (auto-phrase ×5, break-all-005, text-spacing-trim-end-span-001, pre-wrap-trailing-spaces-013) |
| LOU-1308 | T | css | H | variable-declaration-51, -52, variable-reference-18, variable-reference-visited (all inferred from the ticket text, not traced); also covers LOU-808 and LOU-1042 |
| LOU-1307 | N | svg | - | lengthAdjust identity guard and tests |
| LOU-1306 | P | css | M | Unforgiving :has()/:not() arguments do not void the rule (probe: span:not(.a >) is accepted) |
| LOU-1305 | P | layout-inline | M | CJK base text about 4px off across the line in vertical text (central-baseline metrics) |
| LOU-1304 | P | dom/js/html | H | Tree builder does not adjust SVG attributes: gradientUnits, maskUnits etc. are lower-cased in inline SVG |
| LOU-1303 | P | text | H | No RunSegmenter: mixed-script text is shaped in one call; PR #722 held; blocks #717 (LOU-1239) |
| LOU-1301 | P | text | M | No glyph-bounds primitive; mark centring and skip-ink approximate it |
| LOU-1299 | P | svg | H | Ten SVG paint gaps: opacity on shapes/<g>/<image>, multi-shape clipPath, clip-rule, filter on text (opacity verified by probe) |
| LOU-1298 | P | dom/js/html | M | Mutation paths without insertion/removal steps |
| LOU-1297 | P | dom/js/html | L | Directionality of text controls, input type=tel, pseudo-class name case |
| LOU-1296 | T | text | M | css-text/text-encoding (9 tests), hanging-punctuation-last-001 |
| LOU-1295 | T | text | M | css-text/hyphens (24 tests) |
| LOU-1294 | T | text | M | css-text/text-fit (19 tests); a new feature |
| LOU-1293 | T | text | H | css-text/tab-size (11), letter-spacing (7), word-spacing (5) |
| LOU-1292 | T | text | H | css-text/shaping (19), boundary-shaping (6) |
| LOU-1291 | T | text | H | css-text/text-justify (12), text-indent (9), text-align (5) |
| LOU-1290 | T | text | M | css-text/text-autospace (23), text-spacing-trim (12) |
| LOU-1289 | T | text | H | css-text/text-transform (40, two of them math-auto) |
| LOU-1288 | T | text | H | css-text/word-break (15), auto-phrase (9), overflow-wrap (13) |
| LOU-1287 | T | text | H | css-text/white-space (144); 34 of them come with PR #717 |
| LOU-1286 | T | text | H | css-text/line-break (32), line-breaking (2), i18n opclns-201 (1) |
| LOU-1285 | T | text | H | Umbrella of LOU-1286..1296 and 1309: all 418 in-scope css-text tests |
| LOU-1284 | P | layout-inline | H | Soft hyphen at an item boundary (no break there, verified by probe), tag-driven wrap style, break-spaces hang; may also move css-text hyphens/white-space tests |
| LOU-1282 | P | svg | M | <g> bbox without its text; ::selection across text nodes; clip-path without a filter |
| LOU-1281 | P | svg | M | baseline-shift and RTL chunks in SVG text |
| LOU-1280 | P | svg | M | <textPath> missing |
| LOU-1279 | P | svg | M | rotate is not painted; shape-then-cut |
| LOU-1275 | P | text | M | Only Noto CJK SC is bundled; JP/KR/TC faces are not chosen by language |
| LOU-1274 | P | text | M | Pen x floored where Skia rounds: glyphs 1px left |
| LOU-1270 | P | text | L | Upright emphasis mark across-line placement; draft PR #718; waits for LOU-1305 |
| LOU-1265 | P | text | L | Tabs, capitalize, dashes at a vertical orientation cut |
| LOU-1249 | P | svg | M | Umbrella for SVG text left-overs (LOU-1279..1282, 1299, 1304, 1307) |
| LOU-1246 | P | text | M | Quoted "sans-serif" is read as the generic (verified by probe) |
| LOU-1243 | P | text | L | Emphasis marks in upright vertical text and vertical-align room |
| LOU-1240 | P | dom/js/html | M | Tokenizer: EOF after =, &copy=, CR handling, ASCII trimming |
| LOU-1239 | T | text | H | PR #717 open; the local r717.json run flips 34 css-text/white-space tests to PASS (full-width-leading-spaces ×3, trailing-ideographic-space ×18, trailing-other-space-separators-break-spaces ×12, hanging-whitespace-001); held on LOU-1303 |
| LOU-1238 | P | css | H | A never-matching @container rule still styles ::before (verified by probe); same bug as LOU-1034 |
| LOU-1237 | P | css | M | section ::first-letter / ::first-line match nothing |
| LOU-1230 | P | text | M | CJK umbrella: its 7 target tests pass; open only for its children |
| LOU-1229 | P | images | M | LUT/CMYK profiles, PQ/HLG, 16-bit samples, WebP |
| LOU-1228 | P | layout-inline | L | Ruby gaps; ruby-intrinsic-isize-002 now passes |
| LOU-1227 | T | layout-inline | M | css-ruby/ruby-dynamic-removal-003 |
| LOU-1226 | P | dom/js/html | M | setAttribute keeps case, attributes serialised in name order (both verified by probe); link/style never fire error |
| LOU-1225 | P | layout-block/flex/grid/table | M | Percentage and calc() padding in intrinsic sizing; orthogonal boxes |
| LOU-1223 | P | css | M | Selector namespaces and nested rules under an invalid parent; items 6-7 are done by LOU-1257 |
| LOU-1221 | P | css | M | font shorthand does not reset its other longhands; validation gaps; the ticket names no test (font-variant-emoji-003..005 fail in the area, cause not traced) |
| LOU-1220 | T | text | M | css-fonts/alternates-order (layout shapes without the face's own features) |
| LOU-1217 | P | css | M | @supports accepts any value for unvalidated properties (part of LOU-684) |
| LOU-1215 | P | text | H | Fonts open at whole-pixel sizes, so 14.4px text renders at 14px; same root as LOU-517 and LOU-662 |
| LOU-1214 | P | layout-block/flex/grid/table | L | border attributes, marker without line boxes, IsMonolithic |
| LOU-1213 | T | images | H | css-contain/contain-size-replaced-006 (no srcset or <picture> selection at all) |
| LOU-1212 | T | layout-block/flex/grid/table | M | css-contain/contain-paint-cell-001 |
| LOU-1211 | T | paint | M | css-contain/contain-layout-017, contain-paint-021 |
| LOU-1210 | T | text | M | css-contain/contain-content-004, contain-layout-cell-001, contain-layout-cell-002 |
| LOU-1208 | P | paint | L | Root view background with a mask or singular transform |
| LOU-1207 | P | paint | H | z-index on a static grid item is ignored (verified by probe) |
| LOU-1206 | T | paint | H | css-color/clip-opacity-out-of-flow |
| LOU-1205 | T | layout-inline | M | css-will-change/will-change-stacking-context-opacity-2 |
| LOU-1204 | P | text | M | Baseline rounded before the matrix; wrong under scale() |
| LOU-1198 | P | layout-inline | L | Ruby line-break differences read from Blink, not measured |
| LOU-1195 | P | paint | L | Outline union and caret ignore inline list-item |
| LOU-1194 | P | paint | M | <col>/<colgroup> backgrounds are not painted (verified by probe); row background crosses the spacing |
| LOU-1193 | P | dom/js/html | M | Frame load order, script fetcher, self-reference check |
| LOU-1192 | T | dom/js/html | M | css-values/vh-update-and-transition-in-subframe (with LOU-868); window.parent and postMessage missing |
| LOU-1191 | P | paint | L | 3d-scene-with-iframe-001 passes by accident |
| LOU-1190 | P | css | L | scale accepts Inf, NaN, hex |
| LOU-1189 | P | animation | L | Neutral keyframe easing |
| LOU-1188 | P | animation | M | initial/unset/invalid var() in a keyframe |
| LOU-1187 | P | animation | H | translate and rotate properties do not interpolate |
| LOU-1186 | P | css | M | light-dark() with currentcolor resolved before inheritance |
| LOU-1185 | P | paint | M | -webkit-text-stroke missing |
| LOU-1184 | P | paint | H | background-clip: text missing (common gradient text; no code for it) |
| LOU-1183 | P | css | L | -webkit-text-fill-color validation |
| LOU-1182 | P | css | L | Pseudo-elements inside :is()/:not() (verified by probe) |
| LOU-1181 | P | css | L | Extra pseudo-element names accepted |
| LOU-1180 | N | layout-inline | - | Shape once per line item; no rendering change |
| LOU-1178 | P | dom/js/html | L | classList non-canonical indices |
| LOU-1177 | P | svg | L | SVG transform DOM methods |
| LOU-1176 | P | css | H | Monospace default is 16px, Chrome 13px (verified by probe); rcap/rex-in-monospace and font-size-adjust-014 fail in the area, link not proven |
| LOU-1175 | P | css | L | attr() in ::marker content |
| LOU-1174 | P | css | L | Invalid pseudo-element chains accepted (verified by probe); no specificity |
| LOU-1173 | P | layout-block/flex/grid/table | M | Inherited track lists use the child's font; percentages in fit-content()/minmax() lost |
| LOU-1172 | P | dom/js/html | M | Element.scroll/scrollBy missing (verified by probe) |
| LOU-1170 | P | css | M | Font longhands stored without validation (part of LOU-684) |
| LOU-1169 | P | text | H | Glyphs under a transform: the mazarin half is merged (mazarin #130), the louis14 half is not |
| LOU-1168 | P | paint | M | A <body> whose overflow is propagated still scrolls its own contents |
| LOU-1163 | T | fragmentation | M | css-multicol/balance-grid-container; grid-item-mixed-baseline-004 needs the same grid fragmentation (from LOU-978) |
| LOU-1162 | P | text | L | unicode-range enforced by cutting the text, not in the glyph lookup (mazarin) |
| LOU-1161 | P | text | L | Shaping direction is guessed (mazarin) |
| LOU-1160 | P | paint | M | Symbol markers drawn as glyphs where Blink paints shapes |
| LOU-1159 | N | text | - | Test-only functions still present: delete |
| LOU-1158 | P | text | M | font-family: Ahem, X resolves to X (verified by probe: 57.75px instead of 80px) |
| LOU-1156 | N | text | - | PrimaryFontPath wrapper still there |
| LOU-1155 | P | text | L | UnderlineThickness truncated to 1/64px (mazarin) |
| LOU-1154 | P | paint | L | Sideways run misses a block's overline |
| LOU-1153 | P | paint | L | Relative fragment carries the ancestor's underline; check Chrome first |
| LOU-1152 | P | paint | L | Ruby base not stamped with the decorating box |
| LOU-1151 | P | paint | M | underline-position: under uses the fragment's font |
| LOU-1150 | P | paint | H | text-decoration-thickness: auto is a hard-coded 1px; Blink uses font-size/10 (verified: 1px underline at 40px) |
| LOU-1148 | N | svg | - | SVG painter helpers; item 4 (outline) is a small behaviour change |
| LOU-1147 | P | images | L | Pixelated images resampled twice on fractional boxes |
| LOU-1146 | P | svg | M | <clipPath> content is not laid out |
| LOU-1145 | P | svg | M | Child renderers use the default font config |
| LOU-1144 | P | svg | H | opacity on SVG elements ignored (verified by probe); same as LOU-1299 item 1 |
| LOU-1143 | P | css | L | SVG presentation attributes apply to non-SVG elements |
| LOU-1140 | P | svg | H | SVG strokes do not scale with their transform (needs mazarin) |
| LOU-1139 | P | css | L | list-style shorthand files a gradient under list-style-type (verified by probe) |
| LOU-1138 | P | css | L | list-style-image not validated |
| LOU-1129 | T | text | M | css-text-decor/text-decoration-inset-008, -011 (needs Noto Naskh Arabic) |
| LOU-1128 | P | text | M | mazarin DrawText takes no direction or script |
| LOU-1124 | S | text | - | Fallback landed in LOU-1126, 1127, 1203; only children LOU-1128 and LOU-1129 remain |
| LOU-1123 | P | paint | L | Justified decorating box: unverified review finding |
| LOU-1122 | P | paint | M | Decoration insets resolved at layout time, not per fragment |
| LOU-1118 | T | dom/js/html | H | css-pseudo/selection-input-011 (text fields never paint their value; verified by probe) |
| LOU-1116 | P | layout-block/flex/grid/table | L | ::scroll-marker and ::scroll-button states |
| LOU-1113 | P | text | L | text-combine-upright compression and decorations |
| LOU-1111 | P | dom/js/html | L | Unhandled promise rejections are lost |
| LOU-1110 | P | dom/js/html | M | FontFace objects and FontFaceSet members |
| LOU-1108 | N | layout-block/flex/grid/table | - | Skip forced layout when nothing changed |
| LOU-1107 | P | dom/js/html | H | getComputedStyle ignores the pseudo argument (verified by probe) and frames |
| LOU-1105 | P | paint | L | Highlight parts from one shape result |
| LOU-1104 | P | paint | M | Vertical and sideways text paint no text-shadow (verified by probe) |
| LOU-1103 | P | css | M | Root highlight style seeded from the element, not the initial style; system-color-hightlights-vs-getSelection-001/-002 fail in the area, cause not traced |
| LOU-1102 | P | css | M | Shadow values validated when read, not when parsed (verified by probe) |
| LOU-1101 | P | css | L | drop-shadow() has its own shadow parser |
| LOU-1098 | P | css | L | Highlight styles with em or var() not re-resolved |
| LOU-1096 | P | layout-inline | M | Break-anywhere and emphasis step one rune, not a grapheme; may touch LOU-1286/1288 tests |
| LOU-1094 | P | layout-inline | M | A zero-height line with content is treated as empty (still in inline_layout.go:1145) |
| LOU-1092 | P | dom/js/html | L | Text fragments search uncollapsed text |
| LOU-1091 | P | dom/js/html | L | Text-fragment word boundary |
| LOU-1089 | S | animation | - | PR #615 merged |
| LOU-1087 | S | dom/js/html | - | PR #613 merged |
| LOU-1086 | S | css | - | PR #612 merged |
| LOU-1085 | S | css | - | PR #611 merged |
| LOU-1084 | S | dom/js/html | - | PR #609 merged |
| LOU-1083 | S | paint | - | PR #610 merged |
| LOU-1082 | S | animation | - | PR #607 merged |
| LOU-1081 | S | animation | - | PR #600 merged |
| LOU-1080 | S | animation | - | PR #596 merged |
| LOU-1079 | S | animation | - | PR #590 merged |
| LOU-1078 | P | css | M | revert goes back to the presentational hint, not the UA value |
| LOU-1077 | P | layout-inline | L | vertical-align offsets ignore flipped lines |
| LOU-1076 | P | paint | L | Selection decorations painted per segment |
| LOU-1075 | P | css | L | Escapes in block helpers |
| LOU-1074 | P | layout-inline | M | Over-tall top/bottom items always grow the block-end side |
| LOU-1072 | P | css | L | :lang()/:dir() arguments not unescaped (verified by probe) |
| LOU-1071 | P | text | H | letter-spacing counts n-1 gaps (verified by probe: 40px for 45px); likely moves LOU-1293 tests |
| LOU-1070 | P | css | L | Negative flex-basis accepted (verified by probe) |
| LOU-1068 | P | css | M | [x="a" i] never matches (verified by probe) |
| LOU-1067 | P | layout-inline | M | In-line OOF static offset ignores text-align and line direction |
| LOU-1066 | P | layout-inline | L | Empirical rule for block-level OOF after inline boxes |
| LOU-1065 | S | dom/js/html | - | Done by LOU-1273 (#715): a dir-less <bdi> is auto |
| LOU-1064 | P | dom/js/html | L | dir getter trims the attribute |
| LOU-1062 | N | layout-block/flex/grid/table | - | Dedupe stretch predicates (with LOU-833, LOU-1061) |
| LOU-1061 | P | layout-block/flex/grid/table | M | Own align-items parser in itemStretchesInCrossAxis |
| LOU-1060 | P | dom/js/html | M | querySelector does not throw on an invalid selector (verified by probe) |
| LOU-1057 | P | layout-block/flex/grid/table | M | Orthogonal flex item 60px, Chrome 20px (verified by probe) |
| LOU-1056 | S | css | - | :is(.a]), .b and :is(.a, ]) are valid now (probe); LOU-1257 and LOU-1283 |
| LOU-1052 | P | css | L | font-family names not unescaped |
| LOU-1051 | N | css | - | Shared split helper |
| LOU-1045 | P | css | L | Function ends found without string awareness (now partly on matchClosingParen) |
| LOU-1042 | S | css | - | Superseded by LOU-1308 (custom properties computed at the parent) |
| LOU-1034 | S | css | - | Duplicate of LOU-1238 (the bug is still there) |
| LOU-1024 | T | text | H | css-text-decor/text-decoration-thickness-from-font-variable, text-underline-offset-variable |
| LOU-1021 | P | paint | H | Underline sits on the baseline for auto and from-font; Blink's gap is not ported (text_decoration_info.go) |
| LOU-1019 | S | text | - | Used-font em height is on master through LOU-1179 (90810426); EmHeightAscent/EmHeightOverAdjustment take usedFonts |
| LOU-1017 | N | css | - | Exported signature change; needs Ian |
| LOU-1008 | S | paint | - | Done by LOU-1053 (#570): decorationClipMaxDilation = 13 |
| LOU-1007 | P | dom/js/html | L | webkitX CSSOM names |
| LOU-998 | P | svg | M | Gradient stroke on a zero-height line paints nothing |
| LOU-987 | X | - | - | Run testharness check-layout tests |
| LOU-984 | X | - | - | Unit tests fall back silently without fonts/ |
| LOU-982 | P | layout-block/flex/grid/table | L | ForceVerticalScrollbarForFirstLayout |
| LOU-978 | S | layout-block/flex/grid/table | - | PRs #520 and #522 merged; LOU-991/993 took the rest. Residual grid-item-mixed-baseline-004 needs grid fragmentation: moved to LOU-1163 here |
| LOU-975 | N | css | - | GridTrackSize shape; needs Ian |
| LOU-974 | P | paint | M | No OffsetMapping; selection maps DOM offsets by guesswork; structural, needs Ian |
| LOU-971 | N | dom/js/html | - | Focus-visible option ownership; parked |
| LOU-966 | S | text | - | Per-glyph fallback landed: LOU-1126, 1127, 1203 |
| LOU-963 | P | paint | M | NOT done: render.go:4922-4960 still gives every highlight layer the ::selection cross-axis rect; no commits |
| LOU-960 | P | paint | M | NOT done: caretBlockExtent still holds the old rule (frame_caret.go:412); after LOU-963 |
| LOU-939 | P | text | M | monospace face; same fix as LOU-1210; waits on Ian's OK for the font |
| LOU-934 | P | paint | L | Marker image and inline image snap differently |
| LOU-919 | P | layout-block/flex/grid/table | M | Auto-scrollbar freeze scope and flex relayout |
| LOU-918 | P | layout-block/flex/grid/table | L | Table-cell auto scrollbars on the final size |
| LOU-917 | P | layout-block/flex/grid/table | L | hasUnsplittableScrollingOverflow and replaced elements |
| LOU-915 | P | svg | L | Nested svg/symbol/marker ignore overflow: visible |
| LOU-914 | P | svg | L | Document-element svg not clipped to its box |
| LOU-912 | P | css | M | Table and img border hints stored unexpanded; frame unmapped |
| LOU-911 | P | svg | H | circle/ellipse/rx geometry ignores CSS (verified by probe: r in style paints nothing) |
| LOU-909 | P | css | L | SVG overflow presentation attribute |
| LOU-896 | P | dom/js/html | H | window is not its own EventTarget; no Event constructor (verified by probe) |
| LOU-895 | P | css | L | Integer parsers without calc() |
| LOU-894 | T | layout-block/flex/grid/table | H | css-sizing/range-percent-intrinsic-size-1 (inputs laid out as replaced boxes; verified: button input 173px wide) |
| LOU-892 | P | layout-block/flex/grid/table | L | Grid shorthand read-back and subgrid line names |
| LOU-891 | P | css | M | Units matched case-sensitively in several parsers |
| LOU-890 | P | layout-inline | M | box-decoration-break: clone on inline boxes; only block fragmentation and the decorating box use it |
| LOU-888 | S | paint | - | Both named tests pass at de13d8c9 (by test only) |
| LOU-886 | S | dom/js/html | - | scrollWidth is 3000 now (probe); LOU-1083 |
| LOU-884 | P | layout-block/flex/grid/table | M | calc(% + length) padding in intrinsic contributions |
| LOU-882 | T | paint | M | css-overflow/scrollbar-gutter-root-both-edges still fails (400px) after #602 |
| LOU-881 | S | layout-block/flex/grid/table | - | PR #594 merged; overflow-body-propagation-016 passes |
| LOU-880 | T | dom/js/html | M | css-overflow/column-style-change-triggers-relayout (scroll snap missing) |
| LOU-875 | S | paint | - | PR #597 merged; overflow-no-frameset-propagation passes |
| LOU-874 | T | dom/js/html | H | css-overflow/scrollbar-gutter-scroll-into-view (scrollIntoView missing; verified) |
| LOU-870 | P | layout-inline | L | newLineSpace block sizes |
| LOU-869 | P | paint | L | Caret details |
| LOU-868 | T | dom/js/html | M | css-values/inline-cache-base-uri, inline-cache-base-uri-cssom, vh-update-and-transition-in-subframe |
| LOU-867 | S | paint | - | Shipped in #610; viewport-units-scrollbars-scroll-vhw-001 passes |
| LOU-865 | T | animation | M | css-values/min-max-percentage-length-interpolation |
| LOU-864 | T | css | M | css-values/calc-background-size-1 |
| LOU-858 | P | layout-inline | L | Negative text-indent gives min-content 0 (verified by probe) |
| LOU-856 | P | layout-inline | M | Hanging trailing spaces in the line box size; near LOU-1287 |
| LOU-855 | P | layout-inline | L | Atomic inline percentage padding without a base; a probe case came out right |
| LOU-854 | T | paint | M | css-ui/caret-shape-block-002 |
| LOU-853 | T | paint | M | css-ui/caret-shape-block-001-rtl, -rtl-sideways-rl, -rtl-vlr, -rtl-vrl, -sideways-lr |
| LOU-850 | T | dom/js/html | H | css-sizing/intrinsic-percent-replaced-006 (no quirks mode; document.compatMode undefined) |
| LOU-848 | P | animation | L | var() shorthand keyframes interpolate discretely |
| LOU-847 | P | layout-block/flex/grid/table | M | Flex base size: calc-with-% basis and clamping |
| LOU-846 | P | css | M | display fallback is block; the UA block list should be stamped instead |
| LOU-845 | P | layout-inline | L | Ruby annotation over a truncated base |
| LOU-843 | P | layout-inline | L | text-align follow-ups; near LOU-1291 |
| LOU-842 | S | css | - | Done by LOU-1302 (#721) |
| LOU-841 | P | css | M | A shorthand with one invalid part still sets the rest (source comment cascade.go:3674); part of LOU-684 |
| LOU-838 | S | text | - | Duplicate of LOU-1071 (the bug is still there) |
| LOU-837 | P | layout-inline | H | line-clamp ellipsis missing (only a flex-container cap exists) |
| LOU-836 | P | layout-inline | L | LineTruncator ignores tabs and small caps |
| LOU-835 | P | layout-inline | L | Ellipsis takes the relative offset |
| LOU-833 | P | layout-block/flex/grid/table | M | DoesItemStretch copies and definite-0 percentage sizes |
| LOU-831 | N | css | - | Store overflow and font-variant as longhands |
| LOU-830 | P | dom/js/html | L | Shorthand serialisation |
| LOU-827 | P | layout-block/flex/grid/table | M | Hand-written min/max inline clamps |
| LOU-826 | P | layout-block/flex/grid/table | L | Percentage padding not clamped to 0 in intrinsic sizing |
| LOU-825 | T | layout-block/flex/grid/table | M | css-sizing/intrinsic-percent-replaced-006, through LOU-850 |
| LOU-824 | P | layout-block/flex/grid/table | M | Grid item min-height % ignores the row (verified by probe: 10, Blink 110) |
| LOU-823 | P | layout-block/flex/grid/table | M | Column flex min-height % uses the inline size (probe: 200, Blink 110) |
| LOU-821 | P | dom/js/html | M | CSSOM stores invalid values and does not normalise cssText (verified by probe) |
| LOU-820 | P | layout-block/flex/grid/table | M | Flex calc-% min sizes: the inline case is right now (probe: 110); the block case is still open in flex_layout.go:4023 |
| LOU-819 | P | layout-block/flex/grid/table | L | Indefinite available inline size in intrinsic spaces |
| LOU-814 | P | css | M | ul/ol keep a physical 16px top margin in vertical-rl (verified by probe) |
| LOU-813 | P | css | M | background-size parsing splits calc(); fix with LOU-864 |
| LOU-812 | S | css | - | Container rules now sort in the cascade: LOU-1233 (element_rule_collector.go); probe right for id and layer order |
| LOU-811 | P | dom/js/html | M | innerHTML under <svg> makes HTML nodes |
| LOU-810 | P | svg | M | userSpaceOnUse ignores viewBox and nested <svg> |
| LOU-809 | N | svg | - | Mask buffer sizes |
| LOU-808 | P | css | M | Custom properties resolved in three places; do with LOU-1308 |
| LOU-807 | P | svg | M | opacity ignored on filtered SVG (verified by probe) |
| LOU-806 | N | paint | - | Filter builder cleanups |
| LOU-805 | P | css | M | Pending substitution uses a hand-kept shorthand list |
| LOU-804 | P | css | H | font shorthand does not reset style and weight (verified by probe); the list-style half is done |
| LOU-803 | S | paint | - | PR #418 merged; probe: background-size 0 0 paints nothing; vars-background-shorthand-001 passes |
| LOU-802 | P | css | M | Invalid margin values override valid ones (verified by probe); part of LOU-684 |
| LOU-799 | P | svg | L | Filter residuals |
| LOU-798 | P | paint | H | mask-image url() is stretched, no mask longhands; its named test passes since LOU-1222 |
| LOU-797 | S | svg | - | PR #415 merged; svg-empty-element-with-filter-001 passes |
| LOU-796 | P | css | M | url() parsed ad hoc outside filter and @import |
| LOU-795 | S | svg | - | SVG text boxes came with the text layout port (T1-T4); the <g> case is LOU-1282 (by landed notes, not probed) |
| LOU-794 | P | svg | M | SVG visual overflow without filters |
| LOU-792 | N | layout-block/flex/grid/table | - | Range-based track collections |
| LOU-791 | P | layout-block/flex/grid/table | M | No implicit tracks before line 1 (verified by probe) |
| LOU-789 | S | css | - | PR #416 merged |
| LOU-787 | P | svg | M | Mask box inflated by the stroke |
| LOU-786 | P | svg | H | clip-path and mask ignored on <g> (verified by probe) |
| LOU-784 | N | paint | - | Matrix accessor; mazarin |
| LOU-783 | P | layout-inline | M | text-wrap: balance never changes breaks (per ticket; my probe did not separate the cases); no in-scope test |
| LOU-781 | P | svg | L | SVG number grammar |
| LOU-780 | P | paint | M | url() filter chains crop overflow (source comment confirms) |
| LOU-779 | P | layout-block/flex/grid/table | L | Orthogonal fallback sizes derived twice |
| LOU-778 | P | svg | L | Paint servers under perspective |
| LOU-777 | P | svg | L | Filtered zero-height line; check Chrome first |
| LOU-775 | N | svg | - | Light-source resolution place |
| LOU-773 | P | svg | M | feDropShadow ignores its in (svg_filter_builder.go:560) |
| LOU-772 | P | svg | M | Pattern ignores CSS scale on <svg> |
| LOU-768 | P | svg | M | Light positions not mapped |
| LOU-766 | P | svg | L | External filter documents |
| LOU-762 | P | svg | M | patternContentUnits; multi-child clipPath (with LOU-1299) |
| LOU-761 | P | paint | L | Device-space compositing audit |
| LOU-756 | P | svg | L | <title>/<desc> built as containers |
| LOU-755 | N | layout-inline | - | Dead parameter, still present |
| LOU-754 | P | layout-inline | M | No line-over/line-under model |
| LOU-753 | T | dom/js/html | H | css-contain/contain-body-overflow-002 (focus() does not scroll) |
| LOU-745 | S | layout-block/flex/grid/table | - | contain-layout-baseline-004 passes; RowBaselineTabulator is on master |
| LOU-744 | P | animation | M | Transitions do not set the compositing flags |
| LOU-741 | S | paint | - | Done by LOU-1222 (bf7273b7: the masked buffer is its mask clip); backdrop-filter-backdrop-root-mask passes |
| LOU-738 | N | dom/js/html | - | Dirty tracking for layout getters |
| LOU-737 | S | layout-block/flex/grid/table | - | PR #586 merged; the listed scrollbar-gutter tests pass |
| LOU-736 | T | images | L | css-contain/contain-size-replaced-006, only through LOU-1213 (source dimensions) |
| LOU-731 | P | paint | L | Backdrop-filter under perspective |
| LOU-729 | P | css | L | counters(c) accepted (verified by probe) |
| LOU-728 | N | paint | - | Skip hidden subtrees |
| LOU-724 | P | paint | L | Inline paint-group follow-ups |
| LOU-723 | S | layout-inline | - | root-ruby and root-block-ruby pass |
| LOU-722 | S | paint | - | contain-paint-clip-003/-004/-005 pass |
| LOU-721 | S | layout-inline | - | Done by LOU-1202 (#708): a ruby without ruby-text is plain line items |
| LOU-716 | X | - | - | Order-dependent tests; its named test passes; font-language-override-01 may be one of them |
| LOU-715 | P | layout-block/flex/grid/table | L | Floated root |
| LOU-714 | P | paint | M | clip-path is not a clip-tree node |
| LOU-711 | P | paint | L | Empty filter region (probe: paints black) |
| LOU-710 | T | layout-inline | M | selectors/first-line-bidi-001, -002; mediaqueries/prefers-color-scheme-svg-image, -normal-with-meta-dark |
| LOU-709 | T | paint | M | css-position/replaced-object-backdrop; also contain-layout-017 and contain-paint-021 (LOU-1211); the other 12 pass |
| LOU-708 | T | paint | M | css-backgrounds/background-position-subpixel-at-border, border-image-image-type-001; css-values/calc-background-size-1 |
| LOU-707 | S | layout-inline | - | All listed ruby tests pass |
| LOU-706 | T | text | M | css-fonts/variation-sequences, font-palette-empty-font-family; the other listed tests pass |
| LOU-704 | P | paint | M | No reverse MapRect for filter bounds |
| LOU-702 | P | paint | H | No ink overflow for box-shadow, outline, glyphs |
| LOU-700 | P | paint | H | No per-chunk clip-state switch (source comments confirm); root of LOU-1206 |
| LOU-699 | P | paint | L | overflow-clip-margin predicate; overflow-clip-003 fails in the area, not traced |
| LOU-698 | N | paint | - | Two MapRect helpers |
| LOU-697 | N | paint | - | Quadratic bounds walk |
| LOU-694 | X | - | - | Reference audit: #374, #377-#379 merged; filter-effects, css-masking, compositing left |
| LOU-693 | S | paint | - | viewport-scrollbar and viewport-scrollbar-body pass; LOU-1083 |
| LOU-692 | T | layout-block/flex/grid/table | H | css-grid/subgrid/item-percentage-height-001 (subgrid layout missing) |
| LOU-687 | T | dom/js/html | M | css-inline/empty-span-size-001 (needs LOU-874 and LOU-894) |
| LOU-686 | N | layout-block/flex/grid/table | - | IsFloating cost |
| LOU-685 | P | layout-block/flex/grid/table | L | Orthogonal floats all booked as left |
| LOU-684 | P | css | H | Invalid declarations override valid ones (verified for width, position, float, opacity, font-size, z-index, margin) |
| LOU-683 | P | css | H | Upper-case property names have no effect (verified by probe) |
| LOU-682 | P | svg | M | feConvolveMatrix kernel not reversed; backdrop url() colour space |
| LOU-681 | P | paint | L | Opacity rounding paths |
| LOU-680 | P | paint | L | SVG mask paints the subtree twice |
| LOU-679 | P | paint | L | premultipliedRGBA truncates |
| LOU-678 | P | layout-inline | L | <br> clear direction |
| LOU-677 | P | layout-block/flex/grid/table | M | clear in mixed directions |
| LOU-675 | P | css | M | Case-sensitive keyword getters (still in style.go:10043) |
| LOU-674 | P | paint | H | mask-image bypasses filter, opacity and blend |
| LOU-673 | P | paint | L | Perspective CTM; mazarin |
| LOU-672 | P | paint | M | Effect layers drop rounded clips |
| LOU-671 | N | paint | - | Effect buffer size |
| LOU-670 | P | paint | L | Filter parameters in layer space |
| LOU-669 | P | dom/js/html | H | getComputedStyle returns "" for unset properties (verified by probe) |
| LOU-667 | P | svg | L | Exact stroke bounds of paths |
| LOU-663 | N | paint | - | AA performance |
| LOU-662 | T | text | H | css-text-decor/text-decoration-subelements-002, text-underline-offset-calc |
| LOU-661 | P | dom/js/html | M | innerHTML without a context element (verified by probe) |
| LOU-660 | S | dom/js/html | - | LOU-1087 (#613) names the same test and it passes; body-attribute merge not probed |
| LOU-659 | S | dom/js/html | - | Done by LOU-1222 (#670) |
| LOU-658 | P | dom/js/html | M | onload/onerror done by #670; other handler attributes left |
| LOU-652 | P | layout-block/flex/grid/table | M | Row groups have no fragment unless painted |
| LOU-650 | P | css | L | Tree-counting functions by text substitution |
| LOU-648 | P | svg | M | SVG transform attribute is not a presentation attribute |
| LOU-647 | N | paint | - | Gradient sampler; may change rounding |
| LOU-644 | P | paint | L | 3D content cut granularity |
| LOU-643 | N | paint | - | 3D leaf rendered per piece |
| LOU-642 | P | paint | L | 3D bounds without ink overflow (with LOU-702) |
| LOU-641 | P | layout-block/flex/grid/table | M | contain-intrinsic height ignored on non-replaced boxes (verified by probe) |
| LOU-639 | T | dom/js/html | L | css-images/image-orientation-none-cross-origin-canvas-css-image-value |
| LOU-638 | P | images | L | Two bilinear samplers |
| LOU-636 | S | dom/js/html | - | Element listeners landed in LOU-887; the rest is LOU-896 |
| LOU-633 | P | images | M | Top-level document has no base URL |
| LOU-632 | P | paint | M | Abspos escaping an overflow: hidden stacking context (with LOU-700) |
| LOU-631 | T | dom/js/html | M | selectors/of-type-selectors.xhtml (inferred: namespaced XHTML) |
| LOU-630 | P | svg | M | oksvg still used for mask, feImage, border-image |
| LOU-629 | T | svg | H | filter-effects/backdrop-filter-svg-foreignObject; transform-box/view-box-mutation-003 (inferred); foreignObject never paints (verified by probe) |
| LOU-627 | X | - | - | One copy of the reftest helpers |
| LOU-625 | P | images | L | Natural-size corners |
| LOU-622 | P | images | M | content: url() on an element renders nothing (verified by probe) |
| LOU-620 | P | css | L | clip-path inset() parser |
| LOU-616 | T | images | M | image-orientation-none-cross-origin (.html, -border-image, -canvas, -canvas-pattern, -svg) |
| LOU-615 | T | dom/js/html | M | css-images/image-orientation-none-image-document |
| LOU-608 | S | - | - | variable-declaration-58 passes in the sweep; the ordering class is LOU-716 |
| LOU-605 | P | css | L | Other UA !important rules |
| LOU-604 | P | images | M | <object> image load failure |
| LOU-603 | P | dom/js/html | M | <object> fallback content (probe: 300x150 box) |
| LOU-602 | P | css | H | UA stylesheet hard-coded instead of a cascade origin |
| LOU-599 | P | css | M | calc kept as a re-parsed string |
| LOU-589 | P | svg | M | Umbrella: <use> and <tspan> targets pass; open for LOU-1249 and LOU-1310 |
| LOU-588 | P | dom/js/html | M | Umbrella: Shadow DOM targets pass; open for children |
| LOU-587 | P | layout-block/flex/grid/table | L | Anonymous flex items built in layout |
| LOU-586 | P | layout-block/flex/grid/table | L | display: contents wrapper corners |
| LOU-585 | P | dom/js/html | M | Frames load at first layout, not insertion |
| LOU-584 | P | dom/js/html | M | <select> rendering; with LOU-894 |
| LOU-583 | P | css | L | Stylesheet dirty tracking and document.styleSheets |
| LOU-582 | P | css | L | StyleAdjuster remainder |
| LOU-580 | S | layout-block/flex/grid/table | - | sizing-orthog-htb-in-vrl-001/-004 pass (LOU-562) |
| LOU-579 | P | dom/js/html | L | Open tag at EOF emitted: TestIntegration_MalformedHTMLRecovers still fails (run) |
| LOU-578 | P | paint | L | AA fills; css-border-radius-001 passes; remaining corners |
| LOU-577 | P | text | M | Layout feature parity; item 1 is LOU-1220 |
| LOU-576 | S | text | - | Done by LOU-1127 (#650): the fragment keeps its shape result |
| LOU-575 | P | dom/js/html | M | replaceChild(x,x), cssText splitting; getBoundingClientRect gave 0,0,0,0 for all 16 boxes probed |
| LOU-574 | P | paint | L | LayoutView leftovers; items 1-2 done |
| LOU-563 | P | layout-inline | L | Ruby span fragments and RTL span stack |
| LOU-559 | P | paint | M | groove/ridge/inset/outset painted flat (verified by probe); items 7-8 merged (#524) |
| LOU-558 | P | images | L | SVG natural sizing in three places |
| LOU-557 | S | layout-block/flex/grid/table | - | Its test passes |
| LOU-555 | P | css | M | Gradient colour hints rejected |
| LOU-553 | S | paint | - | Its test passes; remaining opacity-group work is LOU-1206 |
| LOU-551 | P | css | L | Collapsed-border initial width; drop-shadow currentColor |
| LOU-549 | P | dom/js/html | M | No foster parenting (verified by probe) |
| LOU-546 | P | layout-inline | L | inline list-item mapping; partly done by LOU-1137 |
| LOU-545 | P | layout-inline | L | Atomic inlines in ruby sub-lines |
| LOU-544 | P | paint | L | BoxBackgroundPaintContext corners |
| LOU-541 | P | css | M | FillLayer negative-percent encoding; background-position-x/-y |
| LOU-540 | P | layout-inline | L | Leading-float heuristic; unverified |
| LOU-538 | P | paint | L | Border-image storage |
| LOU-537 | P | fragmentation | L | Column as fixedpos containing block |
| LOU-536 | P | layout-inline | L | Exclusion top-edge bookkeeping |
| LOU-534 | P | layout-block/flex/grid/table | M | Containing-block borders from style, not fragment |
| LOU-530 | P | images | M | data: SVG sized as raster and four small items |
| LOU-529 | P | layout-inline | L | Relative offsets in ruby and small items |
| LOU-528 | X | - | - | Image cache leaks between unit tests |
| LOU-527 | P | layout-block/flex/grid/table | M | Inflow bounds, sticky scrollport |
| LOU-525 | P | css | L | font-feature-settings calc() |
| LOU-524 | P | svg | M | SVG text at small viewports; likely fixed by the T1-T4 port, not probed |
| LOU-523 | S | text | - | LOU-565 gave layout the style's features; the face-dependent rest is LOU-1220 |
| LOU-522 | P | layout-block/flex/grid/table | M | Grid/flex auto behaviours |
| LOU-521 | P | css | M | Logical inherit under vertical and RTL |
| LOU-520 | P | css | L | Font-relative media lengths; MediaValues exists, partly done |
| LOU-518 | S | text | - | Per-run fallback landed: LOU-1126, 1127, 1203 (font_fallback_iterator.go) |
| LOU-517 | P | text | H | Metrics measured at a rounded size (measure.go:219); with LOU-1215 |
| LOU-516 | T | css | M | css-values/calc-rounding-003 |
| LOU-464 | S | text | - | mazarin honours USE_TYPO_METRICS now (rasterize.go:539-622); probe: 18px line at 16px serif |
| LOU-463 | C | images | - | Remaining object-fit/object-position SVG tests fail in Chrome too |
| LOU-462 | X | - | - | Import support files |
| LOU-461 | X | - | - | download-wpt-tests.py gaps |
| LOU-460 | P | layout-block/flex/grid/table | L | Authored tables nested in cells |
| LOU-459 | S | css | - | StyleAdjuster blockifies: a floated table-cell computes to block (probe); LOU-566 |
| LOU-455 | S | images | - | Duplicate of LOU-1213 (the gap is still there) |
| LOU-449 | P | animation | M | Interpolations applied after the font step |
| LOU-448 | P | css | M | border-spacing is not inherited (verified by probe) |
| LOU-447 | P | css | L | rem in the viewport pre-pass resolves against 16 |
| LOU-446 | P | text | L | CSSFontSelector corners |
| LOU-445 | S | layout-block/flex/grid/table | - | PR #264 merged |
| LOU-444 | P | svg | M | UA overflow rule for inline svg; painter fallback clip (partly in cascade.go now) |
| LOU-442 | S | svg | - | TestSVG_FilterFeFloodWithOpacity passes (run) |
| LOU-430 | N | text | - | Move UpdateAdjustedSize to pkg/css |
| LOU-420 | S | fragmentation | - | Done by LOU-485 (204be109) |
| LOU-419 | S | fragmentation | - | 1eab64c0 and f465f17b on master |
| LOU-413 | S | layout-block/flex/grid/table | - | Probe: a 100x100 canvas in a 50px block stays 100x100 |
| LOU-412 | S | fragmentation | - | multicol-span-float-003 passes (by test only) |
| LOU-409 | P | fragmentation | M | Sticky balanceColumns flip still in multicol_layout.go; held by Ian |
| LOU-407 | S | fragmentation | - | Probe: the inline-block is 92px, the column width; the named test passes |
| LOU-402 | P | fragmentation | M | Spanner umbrella; LOU-409 left; its remaining tests fail in Chrome |
| LOU-399 | S | fragmentation | - | PR #237 merged |
| LOU-398 | S | fragmentation | - | The guard is gone from multicol_layout.go; column-height-022 passes |
| LOU-397 | S | fragmentation | - | GetOrphans/GetWidows are used; multicol-nested-007/-018 pass |
| LOU-388 | S | fragmentation | - | Nine PRs merged; its blockers LOU-397/398 are done; children LOU-384 and LOU-382 stand alone |
| LOU-384 | P | fragmentation | L | Nested column-wrap: nowrap cap |
| LOU-382 | C | fragmentation | - | -001 passes; -002 fails in Chrome too |
| LOU-381 | S | fragmentation | - | multicol-nested-margin-002..005 are not in the failing inventory |
| LOU-380 | S | fragmentation | - | The listed multicol-nested tests pass |
| LOU-371 | S | fragmentation | - | No inline copies left (grep) |
| LOU-366 | S | fragmentation | - | PR #164 merged; multicol-rule-px-001 and multicol-span-all-020 pass (rule-stacking-001 is not in the failing inventory) |
| LOU-362 | S | text | - | LOU-565: cross-span kerning uses the style's features; the test passes |
| LOU-361 | S | layout-inline | - | Probe: the glued word moves whole; LOU-964, LOU-1202 |
| LOU-360 | S | paint | - | LOU-1119 joints; the three tests pass |
| LOU-357 | S | svg | - | Same unit test as LOU-442; passes (run) |
| LOU-355 | S | paint | - | PR #155 merged; all three highlight-painting tests pass |
| LOU-350 | S | paint | - | target-text-006/-010/-dynamic-002 pass |
| LOU-348 | S | paint | - | PR #154 merged; selection-background-painting-order passes |
| LOU-343 | S | paint | - | mask-opacity-1d passes |
| LOU-342 | S | paint | - | text-decoration-inset-018/-021/-023 pass |
| LOU-341 | S | text | - | The four tests pass in the sweep |
| LOU-339 | S | paint | - | All 7 listed box-shadow tests pass at de13d8c9 (none in the inventory) |
| LOU-336 | S | paint | - | backdrop-filter-clip-rect-2 passes at de13d8c9 |
| LOU-334 | S | svg | - | Same unit test as LOU-442; passes (run) |
| LOU-331 | S | fragmentation | - | multicol-span-all-children-height-006 passes |
| LOU-329 | C | text | - | flex-container-min-content-001 fails in Chrome too |
| LOU-324 | S | layout-inline | - | flexbox-align-self-vert-004 passes |
| LOU-323 | P | dom/js/html | L | XHTML comment stripping; goes with LOU-631 |
| LOU-321 | S | fragmentation | - | multicol-span-all-children-height-002/-003 pass |
| LOU-319 | S | text | - | The four marker break and skip-ink tests pass; LOU-358 |
| LOU-318 | S | layout-inline | - | marker-content-012 and -008 pass |
| LOU-315 | S | text | - | PRs #125-#129 merged; every listed marker-* test passes |
| LOU-310 | P | paint | L | Nested opacity inline on ::first-line |
| LOU-304 | P | animation | M | Transform interpolation gaps |
| LOU-302 | S | css | - | Probe: calc(10% + 1vw) padding is 48px, right; margin path not probed |
| LOU-248 | S | svg | - | TestSVG_FilterFeFloodWithOpacity, the symptom, passes (run); other generator primitives not probed |
| LOU-198 | P | svg | L | feConvolveMatrix check; with LOU-682 |
| LOU-173 | X | - | - | Ledger; of-type-selectors and item-percentage-height-001 have their own tickets |
| LOU-172 | X | - | - | Corpus remediation |
| LOU-157 | C | layout-inline | - | Nested ruby; nested-ruby-pairing-001 fails in Chrome too |
| LOU-127 | P | paint | M | drop-shadow() after another filter uses the source alpha (filter_effect_builder.go:507) |

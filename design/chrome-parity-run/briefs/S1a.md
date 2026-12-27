# S1a: script, symbols and small-caps iterators, RunSegmenter (first of S1's two PRs)
Ticket: see your task text (child of LOU-1303). Branch and baseline: see your task text.

**New files only.** T1 (#717) holds harfbuzz_shaper.go, harfbuzz_face.go, character.go, measure.go, text_break_iterator.go; do not edit them, nor font.go or shape_result.go. Nothing calls the new code yet; the second PR (S1b) makes HarfBuzzShaper::Shape use it. So no rendering may change, and the only proof is unit tests: they must be complete.

Files: `pkg/text/{script_run_iterator,symbols_iterator,small_caps_iterator,run_segmenter}.go`, their `_test.go`, generated Unicode tables with a generator beside them (model: `gen_line_break_class.go`). `orientation_iterator.go` exists: use it; change it only if RunSegmenter needs it, keeping its present callers.

Blink (pin a9f50e52 in ~/blink-a9f50e52, 159 in ~/lane-scratch/plan-2026-12-22/b159; port the 159 form, cite both; all under platform/fonts):
- script_run_iterator.{h,cc} (Consume :325; bracket stack, common/inherited resolution, script extensions)
- symbols_iterator.{h,cc} (Consume :34). Blink scans with third_party/emoji-segmenter, not in our copy: fetch the version Chromium's DEPS pins at that SHA, port the grammar, keep its licence with it. font-variant-emoji parts of the 159 form belong in the signature if they are there; item S8 uses them.
- small_caps_iterator.{h,cc} (Consume :18)
- shaping/run_segmenter.{h,cc} (18, 30, 44; RunSegmenterRange)

Tests first: port every case of script_run_iterator_test.cc, symbols_iterator_test.cc, small_caps_iterator_test.cc and run_segmenter_test.cc. List any case not ported in the PR, with the reason. Add cases for offsets in non-ASCII text, invalid UTF-8 (no panic, always advances), empty text and very long bracket nesting.

Rules for the port:
- UTF-8 byte offsets, as orientation_iterator.go does; do not convert to UTF-16. Blink's UTF-16 limits in the tests must be converted, not copied.
- Script type: use the one the shaper passes to HarfBuzz today (see harfbuzz_shaper.go, go-text `language.Script`); no second script type. go-text has scripts but no Script_Extensions, so generate that table from ScriptExtensions.txt of the same Unicode version as go-text's tables. Bracket pairs: reuse an existing table if go-text or x/text exports one.
- Look for existing helpers first (locale_to_script_mapping.go, vertical_orientation.go, bidi code). Do not copy one you may not edit: call it.
- Linear time on long text, and no allocation per character.

Gate: css-fonts, css-writing-modes (expect zero changes either way).
Notes for S1b (which shaper code each iterator replaces, traps you met) go into the ticket's notes directory.

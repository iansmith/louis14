# LOU-1577 resume (S7 PR 2: text-spacing-trim, adjacent and paragraph start)

- Worktree /home/ubuntu/.t3/worktrees/louis14/t3-b1ee6d3e-f74ce848db512f58, branch feat/LOU-1577-text-spacing-trim-adjacent,
  merge-base b7f0c39f5. Baseline /home/ubuntu/louis14/scratch/baseline-b7f0c39f.
- Orchestrator: T3 thread <id>. It merges and closes the ticket; the lane does not.
- PR #835 (https://github.com/iansmith/louis14/pull/835), final head e38ff2a0cd543ea87f5d6a50afaac17c363ba39e.
- Status 3 (2026-12-27): done, handed to the orchestrator to merge. Gate on e38ff2a0c: only text-spacing-trim-feature-001 to resolve; Ian approved
  merging with it (LOU-1580: run the variants of a test). Three review rounds done (the maximum); round-3 fixes had no further review.
- Blink facts are @ feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159).

## Decisions by the orchestrator
- pkg/layout/text_fit_utils.go may be edited as this ticket needs; list the edits in the report.
- text-spacing-trim-feature-001 (bare URL) is a new failure and makes the gate exit 1: wpt.fyi has only its 8 variants, which are equal to
  their references in Chrome 159 and in louis14; the bare page and its bare reference differ in Chrome 159 too. Ian
  approved merging with it.
- text-spacing-trim-fallback-001: Chrome fails it (needs TextSpacingTrimFallback2, a test-only flag, not ported).

## Design
- text.HarfBuzzShaper.shapeSegment makes one HanKerning per segment and gives its ranges (byte offsets of the whole text) to shapeRange;
  itemFeatures turns them into the character indices textshape wants. appendContextualSpacingFeature adds chws/vchw (newRangeContext).
- Layout hands text.ShapeOptions through itemShaper.shape. shapeText finds the paragraph's first text (isNextStartOfParagraph,
  hasControlsBetween, isOpaqueForTextProcessing) and uses paragraphStartOptions.
- InlineItemResult.isStartOfParagraph (set by finishLine) is only for text-fit.
- Upright vertical text: verticalPositioning keeps what GPOS adds (vhal, vpal, vkrn work).

- Text drawn as strings (render.go shapeResultToDraw returns nil) is shaped again piece by piece. ShapeResult.AppendHanKerningFeatures gives
  such a piece ranged halt/vhal for the characters whose glyphs are marked isHanKerned; the shaper's splitFeatureRanges makes them ranges of
  the whole text. render.go: fontFeatureInputs.shaped/start, stringInputs, runFeatures; spaced_text.go; text_decoration_skip_ink.go.

## For the agent of S7 PR 3 (line start and line end)
- Hooks: comments "S7 (closing punctuation)" in pkg/text/shaping_line_breaker.go and in pkg/layout/line_breaker.go newShapingLineBreaker
  (Blink: breaker.SetTextSpacingTrim, line_breaker.cc:1687). The shape callback passes its ShapeOptions through already; atLineEnd
  (line_break_candidate.go) and truncateText pass none (Blink's TruncateLineEndResult, :2406-2440, passes none either).
- Blink: shaping_line_breaker.cc:99-103, :287-320, :346-350; flag LineBreakerHanKerningEnd is on at 159.
  Unit tests to port: shaping_line_breaker_test.cc:344 and :379.
- WPT: text-spacing-trim-start-002, -end-001, -end-span-001. trim-all-001 fails in Chrome too.
- Chrome 159, 20px: "start-wrap" lines 50/30/30; `（国）「国」` at text-spacing-trim: normal fits at 1000 in 1050px (the last ） or 」 is halved
  only if the line would not fit otherwise).
- Text-fit: additionalPaintTimeScale shapes untrimmed on purpose (Blink's cleared flag); addLine likewise. Line-start/-end trimming will need
  flexibleInlineSize looked at again.
- What a line's reshaped start or end halves is marked isHanKerned by the shaper, so strings should follow without more work (not tried); add line-start and
  line-end cases to pkg/render/text_spacing_trim_page_test.go.
- Speed: Latin +1.6%, CJK +3 to 4% against b7f0c39f5; keep new work behind MayApply.
- Not checked: whether reshaping a line end whose last safe offset is the paragraph start loses the halved first character as Blink does.

## Chrome facts (20px; full-width = 20)
- `国（国` 60, `国））国` 70, `（（国` 50, `国）（国` 70; `（国` 30 with trim-start, 40 otherwise.
- Paragraph start is trimmed after: leading spaces, <br>, preserved newline, float, abspos, empty span, unicode-bidi: plaintext.
  Not after: <wbr>, <bdi>, spans with dir, ruby base, atomic inline, tab, ZWSP, &shy;, &lrm;.
- At odd font sizes Chrome's halved brackets are whole pixels (RoundHarfBuzzBufferPositions, harfbuzz_shaper.cc:299-310, without subpixel
  positioning); louis14 rounds no advances: older, general difference.
- grow font-size (text-fit) computes to none in 159: not testable.

## Comparison (its tools are deleted)
- Comparison with Chrome: 785 spans; 94 differ (58 with go-text's bug below fixed), none by the kerning itself.

## Findings to follow up (not filed)
- go-text/typesetting v0.3.4 and v0.3.5 harfbuzz/set_digest.go:85 addRange returns early with || instead of &&: GPOS lookups of large CJK fonts
  are skipped (full Noto CJK vertical). Fixed on its main branch. Needs go.mod of louis14 and mazzy.
- The rest is in the PR and in the lane's final report.

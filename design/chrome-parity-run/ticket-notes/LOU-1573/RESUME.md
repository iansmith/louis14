# LOU-1573 (lane 3): text-autospace gaps in layout
Branch feat/LOU-1573-text-autospace, base c1a2a722c (rebased 2026-12-27, approved by the parent; baseline scratch/baseline-c1a2a722). Worktree ~/.t3/worktrees/louis14/t3-67e959c2-9527f72a9a899135. Scratch ~/lane-scratch/lou1573.
Parent thread: <id>.

## Design
- pkg/layout/text_auto_space.go: textAutoSpace (MayApply, Apply), spacingApplier; called at the end of shapeText.
- The loop runs over the text WITH the bidi controls (itemShaper.controls), as Blink's text has them: a control is type Other, so no gap across an isolate. The controls of ruby columns and the annotation text are skipped (Blink masks them as U+0300) if the node has an inline <rt>.
- Annotation ranges are taken before StripBidiControls (collectAndShapeInlines).
- Painter: fillGlyphs (shape_result_bloberizer.go) already draws OffsetX; to be confirmed by mixed-001.

## State
- [x] before-benchmark  [x] RED commit  [x] implementation (committed, 21 tests green)  [x] after-benchmark (plain unchanged, cjk with the property +10%)  [x] gate on old head 14d913544 PASS (7 sections)  [x] text-fit shapeInStyle keeps gaps (file granted by parent)  [x] PR #830, head d7f925059  [x] gate PASS on final head c05fbf6eb (7 sections, 21 fixed, 0 new)  [x] /code-review high 830: round 1 one nit (fixed), round 2 clean
- Done. Waits for the parent's merge check and merge. Scratch deleted.

# LOU-854 lane 4 (textarea caret)

Worktree: /home/ubuntu/.t3/worktrees/louis14/t3-3f8c9af3-c836db97e3de8665
Branch: fix/LOU-854-textarea-caret, base b7dffe4e8, pushed head fc07dd3a4.
PR: https://github.com/iansmith/louis14/pull/845 (do NOT merge).
Orchestrator thread: <id>.
Scratch: /home/ubuntu/lane-scratch/lou854.

## State (2026-12-27)
- All 3 review rounds used (at 939197953, 63b280768, ccc7d8ece). NO further review.
- Round 3 fix (frame textarea leaves page selection alone): 8e300db00 RED, fc07dd3a4 fix. Not re-reviewed.
- Gate PASSED at fc07dd3a4 (merge-base b7dffe4e8), all sections exit 0; logs gate-*.log in scratch.
- PR body updated. Only the final report remained; nothing running.
- merge-tree clean against master 4f5be6690 and PR #842 head 708c2c57c: no rebase.

## Follow-ups for the report
- Textarea value ending in "\n" with pre-wrap: caret one line high (Blink adds a placeholder <br>; needs layout).
- No UA textarea white-space: pre-wrap / overflow-wrap (css/cascade.go); whitespace-only textarea shows no caret.
- Cached selection not stored (needs html/dom.go): value then focus() gives caret at 0 (Chrome: end).
- Stale Range.TextControl doc comment (html/dom.go, held by another lane).
- focus() on an <input> after a textarea keeps the textarea's selection (input not ported).
- Value getter in js/dom.go reads all descendants (Blink: Text children only); then SetTextAreaValue's element-child condition can go.
- textarea.value = null sets "null" (js/dom.go; Blink LegacyNullToEmptyString).
- Frame elements and the page's selection: a frame's contenteditable focus() from page script still writes it
  (editing.go, pre-existing); so may getSelection().collapse/selectAllChildren on a frame node (dom_selection.go, not verified).
- focus() from page script on a frame's textarea places no selection/caret in the frame.
- execCommand("selectAll") with a focused textarea selects the body (pre-existing).
- Ranges made directly in a shadow tree are not retargeted by getSelection() (pre-existing).
- getRangeAt out of range throws TypeError, Blink IndexSizeError (pre-existing).
- html/parser.go does not drop the newline after <textarea>; no CR LF preprocessing seen in tokenizer/parser (not verified).
- RTL paragraph with LTR text: caret at offset 0 is at the run's left, Chrome at the right edge (same in contenteditable).
- No placeholder rendering; <input> not handled; selectionStart/End and most getSelection() members not in pkg/js.
- `all: unset` empty textarea layout differs from Chrome; Chrome's disabled textarea grey background is not in ours.
- cmd/l14render-file paints no editing state: render carets with visualtest.RenderHTMLFile.

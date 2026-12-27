# C15 re-plan 2: caret model cut out of PR #745 (2026-12-23)

- Cut: caretLocator and all it used (lines, bidi, baselines, caret/selection rects) and the LayoutView font helpers. Ticket: LOU-1352.
- The code: commit e3fe3caa on fix/LOU-874-scroll-into-view, and copies in caret-attempt/.
- Kept: innerEditorCaretRect (<input> only), a bounded rule for an empty inline without a box.
- Removed tests: listed in the PR body.
- Review rounds on the smaller diff: 1 and 2 fixed; 3 (final head 3c7dcf94) found 4 important + 1 minor in focus(), confirmed in Chrome 159, NOT fixed (round limit). Probe pages: /home/ubuntu/lane-scratch/c15/fuzz/r3.txt, results r3.chrome and r3.go.
- Suggested fix: focus() checks focusability before FocusElement and refuses as Element::Focus does; delete refusedFocus/focusedElement. Then SupportsFocus: iframe/frame, area through its img, tabindex overflow.
- Gate on 3c7dcf94: 2 fixed, 1 accepted failure (css-inline/empty-span-scroll, LOU-1205).

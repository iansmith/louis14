# LOU-1295 T7 hyphen string (branch fix/LOU-1295-hyphen-string)
Briefs: ~louis14/docs/plan-2026-12-22/briefs/{COMMON,T7,T7-replan2}.md
DONE (2026-12-26). PR #786, head 739c1ed2 pushed, merge-base d8dfe2de, gate passed
(nine sections), review round 3 of 3 found no caret regression. PR body is current.
The orchestrator merges; never merge from this lane. master moved to 6cfb17c9
afterwards (LOU-692, no shared files, merges cleanly; not re-gated).
Known regression for a follow-up ticket: 45 RTL-block caret offsets (plus one
measured row of the same cause) need AdjustInlineCaretPositionForBidiText.
Comparison harness: /tmp/t7probe/rand (bash par.sh SEED COUNT MODE) and
/tmp/t7probe/m (runall.sh); both need scratch worktrees at /tmp/t7probe/m/{master,headwt},
removed now.

Other-ticket findings:
- measureTextContent omits the letter-spacing after a text's last character (only added back before tab/ZWSP/hyphen); 5px off in letter-spaced RTL
- ruby columns: never broken inside (Blink does), and <br>/preserved newlines inside them are dropped
- justified text without a hyphen gives every piece the same decorating box
- inter-character justification: caret wrong
- RTL multi-fragment decorating box with text-decoration-inset: Chrome cuts gaps at interior joints, louis14 fills them
- selection/caret offsets do not count collapsed spaces (no offset mapping); caret gone after a collapsed trailing space
- DOM Node.Text is white-space-collapsed, so caret/selection offsets in preserved white space are wrong
- findOriginatingTextNode guesses the node though box.TextNode records it; wrong under truncation (ellipsis gets selected)
- textOffsetMap is rebuilt per fragment for soft-hyphen text while selection paints; selection painting should use Box.TextOffset
- line_truncator.go: glyph fallback helper duplicated with hyphenString's; unspacedStyle doc names only the ellipsis
- caret has no bidi adjustment (mid-line direction change, RTL paragraph positions, LTR in RTL block; overflowing RTL line shows no caret)
- IsRTLLine uses the block's direction, not the line's base direction (unicode-bidi: plaintext); no visible case
- caret on ::first-letter text fails (synthetic text nodes)
- trailing preserved space: Chrome clamps the caret to the line box end, we do not
- contenteditable lacks UA overflow-wrap:break-word / line-break:after-white-space
- caret height takes Arabic fallback metrics when in the font list (38px vs 20px; LOU-960 area)
- render/focus_ring_rects.go isInlineBoxFragment could use layout.Box.IsInlineBox
- Box has no text/inline-box kind, so show-nothing fragments live outside Children (Box.FragmentItems)

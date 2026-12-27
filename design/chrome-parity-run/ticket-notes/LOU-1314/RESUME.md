# LOU-1314 (plan S10): font-language-override reaches shaper and painter

**FINISHED, waiting for the orchestrator to merge. Do NOT merge from the lane.**

PR https://github.com/iansmith/louis14/pull/853, head 738241338a719987b99b850344525f1eb4ea4617, merge-base 5d4c8c14, pushed.
Worktree: /home/ubuntu/.t3/worktrees/louis14/t3-87346a5f-a69aab607e96b34a, branch fix/LOU-1314-language-override-paint.
Parent (orchestrator) thread: <id>. Scratch: ~/lane-scratch/lou1314.

- Gate at 73824133 vs 5d4c8c14 (gate2/gate-{A,B,C,D}.log): all exit 0, css-fonts 18 -> 17 (font-language-override-01), no new failures.
- Comparison (cmp/result2.txt): 236 cases, 128 agree, 83 FIXED, 23 differ, 2 differ-changed, 0 lost.
- Review rounds 1 and 2 found real things, all handled; round 3 (the two commits since round 2) found no new bug.
  Its one note is pre-existing and already a follow-up (other `font` longhands on textarea/select/checkbox/radio/date).
- Further from Chrome than master: font-variant-alternates and @font-face font-feature-settings, TRK, box 120 -> 123px,
  ink 118px both (Chrome box 122, ink 120). String path; left as is by the orchestrator (LOU-1220 moves alternates).

## Follow-ups (listed in the PR, not filed)
- Other `font` longhands (caps, kerning, ligatures...) inherited by textarea, select, checkbox, radio, date.
- No general ::first-letter / ::first-line allow-list (`all: initial` drops inherited lang; Chrome keeps it).
- `all` and keyframe values on pseudo-elements skip the property filter for other properties.
- String path ignores lang and override.
- lang="ro-MD" gets MOL only (go-text); HarfBuzz tries ROM too.
- <select> with a 40px font is 18px tall and clips its text.
- Placeholder ignores lang.
- l14render-file does not give @font-face fonts to layout.
- Style fields set on a Font after NewFont (Font.WithStyle) could move into FontConfig.

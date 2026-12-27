Branch feat/LOU-1522-han-kerning in /home/ubuntu/.t3/worktrees/louis14/t3-34725b6f-90b7f0a2b183f528, base 70dc5583, PR #801, head 1ed77ac7, pushed, tree clean. DONE under re-plan 1: gate of the three sections exit 0 on this head, /code-review high found nothing in this PR (one pre-existing: uprightVerticalGlyphShaper drops vhal, harfbuzz_shaper.go:855, for PR 2). Waiting for the orchestrator to merge.
Proposed fixes, all in held files:
1. han_kerning.go newHanKerningFontData: horizontal advance = the glyph's own hmtx advance rounded + (shaped advance - own unrounded advance). With FreeType's scale (round(size*64*65536/upem), units*scale/64 rounded, 16.16) the own advance is Chrome's exactly, and the differences at 4.5px (horizontal) and 18px go too. RED test: halt font with a kern pair of a part of a pixel, types measured in Chrome 159.
2. Tests: delete the tests' keys from hanKerningDataByFont (t.Cleanup); check with -count=2.
3. Tests: size sweeps on a layout with its own provider, or fewer sizes.
4. One helper for halt/vhal by direction.
Never merge.

# Independent review: /dev/show-design prototype + approval packet (2026-11-19)

Reviewer: Claude Opus 5.5 (stand-in for Gemini), Claude Code subagent on the founder's Mac.
Reviewed-Head: 73d59b4 (branch amastage-studio-mocks; author head 75155e6 + one reviewer fix commit)
Base: a5def01. Note: origin/main is now e365895 (#115 merged as 099d454, #125 merged); the branch conflicts with main in `app.routes.ts` (comment lines only).

## How it was checked

- `pnpm nx serve amastage-app` on :4341 (stopped afterwards); own Playwright script `scratchpad/rv-check.cjs` (desktop 1280 + iPhone 13 device at 390), plus the author's `sd-verify.cjs quick` re-run after the fixes (0 offenders, 0 console errors, 0 failures).
- `pnpm nx build amastage-app` (production config, uncached): no `show-design`, `__showDesignBlocked` or `amastage-sd` string anywhere in `dist/apps/amastage-app/browser` (before and after the fix commit).
- Targeted tests: `pnpm nx test amastage-app --include='**/show-design/*.spec.ts' --include='**/app.routes*.spec.ts' --include='**/app-router*.spec.ts'` → 3 files, 46 tests passed. ESLint on the folder: clean.

## Findings

### Blocker

None.

### Major

1. **Packet is stale against origin/main (fix before sending).** decision-register header/R2b/X5/X9 and feature-matrix rows still say "#115 OPEN at 719ebdf" and "#125 in review"; `gh pr view 115` shows MERGED 18:50 (099d454) and #125 landed (e365895). phased-plan A1 already says "DONE — #115 landed as 099d454" but still says "Re-check mergeability", so the three documents contradict each other. The header "decisions-incoming.md (R1–R4b)" also predates R4c–R7.
2. **Guest-join semantics contradicted R4d and packet P-5/A8 (fixed in 73d59b4).** The mock disabled Join while a moderator edit was merely _pending_. R4d says the moderator's version overwrites unless the user _rejects_. P-5/A8 say admission refuses only `rejected-by-user`. Now Join is blocked only after a rejection, and the pending note reads "The moderator's line applies unless you reject it (R4d)".
3. **Mock labels contradicted the packet (fixed in 73d59b4).** Public MVP "Your private follow-up" was tagged "embedded on #115". #115 keeps `/follow-up/{code}` as an interim route, and the embed (A2) has not started. Studio MVP's route move was tagged "MVP · in progress", but the matrix says MVP-M (not started). The `/show/{code}` labels said "on #115" although it is merged. Studio Future's Stage block was tagged "MVP · missing" as a whole, but backstage vs on air is MVP-I. That tag is now split into built (L07, R6.9a) and missing (guest join R7.1a).

### Minor

4. Safety escape hatch: the real AudiencePage "Sign in" (public-current) navigates out of the frame to `/login`, which POSTs `/v0/auth/telegram-oidc-nonce` to `sneat-api.dev.localhost:4300`. That is local only, because the localhost gate forces the emulator environment. Footer links go to amastage.tv marketing pages. Neither can reach production APIs, Daily, YouTube/Twitch, payments or invites. Optional fix: block navigation off `/dev/show-design` with a capture listener like `blockVideoRoom`.
5. The `apis.google.com` gapi loads under a mobile user agent are app-shell Firebase Auth baseline, not mock actions. The author documents this. Accepted.
6. Stream tabs lacked arrow-key support (ARIA tabs pattern). Fixed in 73d59b4 with roving tabindex and ArrowLeft/Right. The tabs still have no `aria-controls`/tabpanel, which is acceptable for a prototype.
7. Studio Future "Destinations" is tagged Exploratory, while the matrix calls the status panel PM-P (proposed) and B3 is a low-cost add. Pick one label.
8. Channel-link frames carry "MVP · approved (R6c) · missing" but don't say "storage pending AP-6". Consider adding it to the note.
9. The spec's documented test command (`pnpm nx test amastage-app -- app.routes app-router`) fails ("Schema does not support positional arguments"). Use `--include=…` as above. Also fix this in the packet's test lines (phased-plan legend uses `-- <spec>`).
10. phased-plan A3 status says "NEED APPROVAL (A1 below)". It should be **AP-1**.
11. Code-reference spot-check (5+). The streamMark comment at `stream_channels.go:407–410` ✓. `records.go:28` unlisted ✓. `question-form.ts:70` SHOW_CODE_PATTERN ✓. `collections.go:66` alphabet ✓. `records.go:118–123` ShowChannel.ChannelID ✓. `show-meta.ts:73` planning-only noindex ✓ at a5def01, but superseded by #125. `records.go:427–428` presentedAt/finishedAt matches origin/main, not a5def01 (417–418). The docs mix two bases, so state the SHA per citation. `video-start-panel.component.ts:70–75` is `validVideoTarget` (single-target validation) and is weak evidence for "multistream implemented"; cite `rtmpURLs` only.

## Verified OK

- Gate: `ngDevMode` define plus a localhost/127.0.0.1 `canMatch` at the top level and again on the child. Lazy `loadChildren`. The prod bundle is clean. A spec covers the gate.
- Isolation: all code is under `apps/amastage-app/src/app/dev/show-design/`. The only change outside it is one entry in `app.routes.ts`. No production component or lib file is modified (only deep imports). The API client is replaced route-level by a refusing stub. VideoStartSource.start throws GoLiveRefused. "Open video room" is intercepted. No iframes or third-party scripts in frames.
- MVP creep: Public MVP has no embedded player, polls, discovery or QR. Twitch/YouTube link-outs and share appear only behind the "low-cost additions" toggle with dashed outline plus `Low-cost add · needs approval`. The player, polls, profiles, QR and AI slot appear only in Future frames, tagged P5/P3/Exploratory. Every ion-card in proposal frames carries a scope tag. The only card without one inside it is the real VideoStartPanel, whose tag sits directly above it.
- "Current" frames mount the real `AudiencePageComponent` and `HostDashboardPageComponent` (deep import, demo sources).
- Interactions:
  - A stream switch keeps the poll vote and the typed draft, merges `?stream=` with no reload, and announces the switch through aria-live.
  - Precedence works: URL beats the remembered choice, which beats the creator default. An invalid `?stream=` falls through to the next level.
  - One stream shows no selector; three streams show a dropdown.
  - When a stream goes offline the page shows a fallback and never auto-switches.
  - Queue upvotes work, and backstage→stage moves a person in both directions.
  - The caption name falls back to the user ID, and the MVP caption is one line.
  - Guest reject blocks Join, and a simulated moderator accept unblocks it.
  - The one-live dispatcher redirects into the show page. Many-live and idle land on `/youtube/@TheCreator/profile`, and an unknown handle shows not-found with no redirect.
  - The question page has prev/next navigation and a VOD-missing state.
- Accessibility/responsive:
  - No horizontal overflow at 390px in any frame or state.
  - No card-in-card, and every card header is `ion-item-divider color="light"`.
  - No nameless buttons or unlabelled inputs (two hits were Ionic hidden aux inputs).
  - The shell controls are native buttons with `aria-pressed`, keyboard-operable.
  - Tag and muted text contrast against the tokens is ≥5.5:1. The 10px tag font is small but acceptable for a prototype.
- Packet: no claim that HTML overlays are clickable on YouTube/Twitch. architecture.md:104 states the opposite correctly. AP-1…AP-7 numbering is consistent with R5's renumbering apart from item 10.

## Fixed by reviewer

Commit **73d59b4** (local, not pushed), covering findings 2, 3 and 6. Re-verified with Playwright, the author's verifier, targeted tests, ESLint and a production-build grep.

## Remains for the packet owner

Findings 1, 7, 8, 9, 10 and 11, and a merge of origin/main into the branch. The conflict is the comment lines in `app.routes.ts` only. After it, "Current" public is `/show/{code}`.

## Non-blocking cost/speed/simplicity tips

1. Pin every evidence citation to one SHA (now e365895) and regenerate line refs with a single `git grep -n` pass, rather than mixing a5def01 and main.
2. Collapse the three status sources (register, matrix, plan) into one table keyed by row ID that the others reference. Every stale-status finding here came from duplicated status cells.
3. Drop `streams=three` and the ion-select branch from the mock until 3+ destinations are even proposed (L38 caps at 2). That removes code with no decision attached.

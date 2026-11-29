---
name: patch
description: /patch <comment> — Backward-compatible fix for production (fix/* from main, PR to main, next M.m.(p+1)). Refused when it contains a breaking change.
argument-hint: <comment describing the fix>
---
# /patch $ARGUMENTS

Common procedure: skill `release-flow`. The branch is never picked by hand: it comes from `release.py`.

1. `python3 .claude/skills/release-flow/release.py plan patch "$ARGUMENTS"` → `base` (main), `branch`,
   `worktree`, `target_version`. Tell the user in one line.
2. `git worktree add -b <branch> <worktree> origin/main` and work **only** in that worktree.
3. Failing test first (docs/tdd.md), then the fix, `scripts/test.sh` green, `fix:` commits.
4. **Guard**: `python3 .claude/skills/release-flow/release.py check origin/main HEAD`.
   - Fixes only: a `feat:` in the range → say so and offer `/minor` (go on only on a yes).
   - **Breaking change reported by `check` → REFUSED.** Do not open the PR, do not work around it:
     explain the reasons and offer to make it compatible (additive migration, column with a default,
     old route kept) or to go through `/major`.
5. PR to `main` after the user's yes; once merged, merge `main` back into `release-0.x`
   (`release-flow` § 3). Version, tag and release come from release-please.

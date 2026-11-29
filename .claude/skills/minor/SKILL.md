---
name: minor
description: /minor <comment> — Backward-compatible improvement (feat/* from release-0.x, PR to release-0.x, next M.(m+1).0). Refused when it contains a breaking change.
argument-hint: <comment describing the change>
---
# /minor $ARGUMENTS

Common procedure: skill `release-flow`. The branch is never picked by hand: it comes from `release.py`.

1. `python3 .claude/skills/release-flow/release.py plan minor "$ARGUMENTS"` → `base` (release-0.x),
   `branch`, `worktree`, `target_version`. Tell the user in one line (and the `warning` if any).
2. `git worktree add -b <branch> <worktree> origin/<base>` and work **only** in that worktree.
3. Failing test first (docs/tdd.md), then the code, `scripts/test.sh` green, `feat:` / `fix:` commits.
   Every new screen works empty and at 390px; every new env key is in `.env.example` with a default.
4. **Guard**: `python3 .claude/skills/release-flow/release.py check origin/<base> HEAD`.
   - **Breaking change reported by `check` → REFUSED.** Do not open the PR, do not work around it:
     explain the reasons and offer to make it compatible (additive migration, column with a default,
     old route kept, optional env key) or to go through `/major`.
5. PR to `<base>` after the user's yes, then `release-flow` § 2 and § 3.

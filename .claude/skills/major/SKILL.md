---
name: major
description: /major <comment> — Change that breaks compatibility (feat/* from release-0.x, commit marked `!`, release-please bumps the minor before 1.0 and the major after). Every break is listed with its migration.
argument-hint: <comment describing the breaking change>
---
# /major $ARGUMENTS

Common procedure: skill `release-flow`. The branch is never picked by hand: it comes from `release.py`.

1. `python3 .claude/skills/release-flow/release.py plan major "$ARGUMENTS"` → `base`, `branch`,
   `worktree`, `target_version`. Tell the user in one line.
2. `git worktree add -b <branch> <worktree> origin/<base>` and work **only** in that worktree.
3. Failing test first (docs/tdd.md), then the code, `scripts/test.sh` green. The commit that breaks is
   marked `type!:` with a `BREAKING CHANGE: <what breaks and how to migrate>` footer: release-please puts
   it in the CHANGELOG, and it is what tells clients what to change.
4. `python3 .claude/skills/release-flow/release.py check origin/<base> HEAD`: every reason it lists must be
   covered by a `BREAKING CHANGE:` footer (new env keys to set in each client's Dokploy, data migrations,
   removed routes). Show the list to the user before the PR.
5. PR to `<base>` after the user's yes, then `release-flow` § 2 and § 3. Production needs the owner's yes and,
   for each client, the Dokploy env changed before the deploy.

---
name: release-flow
description: Branches, versions and production for the CRM (main = production through GitHub PRs, release-0.x = dev line, release-please tags vX.Y.Z and keeps VERSION / CHANGELOG.md). Follow it for every feature, fix, release and deploy, before creating a branch or pushing. Entry point of /patch, /minor, /major.
---
# Skill: release-flow

`main` **is production**: every client's production Dokploy environment builds `main`. Nobody — agent or
human script — runs `git push` to `main`. It only moves through PRs merged on GitHub after the owner says yes.

```
main ─────────── production; release-please opens a "release PR" on every push, merging it tags vX.Y.Z
release-0.x ──── dev line (was develop) ← feat/* PRs (/minor, /major); Dokploy "development" env
demo/<client> ── always equal to release-0.x (fast-forward); Dokploy "demo" env
fix/* ────────── from main, PR to main (/patch), then main is merged back into release-0.x
```

## Commands /patch, /minor, /major
Always go through one of them (or follow exactly what they do). `release.py` (same folder) decides:

| Command | Base / PR target | Branch | Version (release-please) | Breaking change |
|---|---|---|---|---|
| `/patch` | `main` | `fix/<slug>` | `M.m.(p+1)` | **refused** |
| `/minor` | `release-0.x` | `feat/<slug>` | `M.(m+1).0` | **refused** |
| `/major` | `release-0.x` | `feat/<slug>` | `M.(m+1).0` before 1.0, then `(M+1).0.0` | allowed, listed |

- `release.py plan <kind> "<comment>"`: base, branch, worktree, expected version (JSON). Until GitHub has
  `release-0.x` it falls back to `develop` and says so in `warning`.
- `release.py check origin/<base> HEAD`: exit 1 + reasons when the range breaks compatibility —
  commit `type!:` or `BREAKING CHANGE:`, migration in `backend/internal/db/migrations` that is destructive
  (`DROP`, `RENAME`, `ALTER … TYPE`, `SET NOT NULL`, `TRUNCATE`, `DELETE FROM`), adds a `NOT NULL` column
  without `DEFAULT`, or edits / removes an existing migration; chi route removed or renamed
  (`backend/internal/api`); new required environment variable (`… is required` in
  `backend/internal/config`, `${X:?}` in a compose file). Breaking on `/patch` or `/minor` = refused, no
  workaround: make the change compatible, or use `/major`.
- `release.py next <kind>`: version the next release will get. `release.py version`: `VERSION` here.
- `release.py notes X.Y.Z`: that section of `CHANGELOG.md`.

## Versions are written by release-please, never by hand
- Commit messages are the input: Conventional Commits (`feat:` → minor, `fix:` → patch, `type!:` /
  `BREAKING CHANGE:` → breaking; before 1.0.0 a breaking change bumps the minor, `bump-minor-pre-major`).
- Each push to `main` updates the release PR (`chore(main): release X.Y.Z`): `VERSION`, `CHANGELOG.md`,
  `frontend/package.json`, `backend/cmd/server/main.go`, `.release-please-manifest.json`. Merging it
  (owner's yes) creates the tag `vX.Y.Z` and the GitHub release. Never edit those files or create a `v*`
  tag yourself; never push tags.
- Reaching 1.0.0: a commit on main with the footer `Release-As: 1.0.0`, decided by the owner.

## 1. Start
- Worktree next to the main checkout (path given by `plan`): the main checkout may hold another session's
  work. Never start from `main` except for `/patch`.

## 2. Deliver
- `scripts/test.sh` green, then `release.py check origin/<base> HEAD`.
- PR `<branch>` → `<base>` (`gh pr create --base <base>`), description = change + output of `check`.
  Merging is the owner's call (shared branch).
- After a merge into `release-0.x`: fast-forward `demo/<client>` to it (`git push origin
  release-0.x:demo/<client>`, after the user's yes) and redeploy development / demo in Dokploy.

## 3. Production — the owner's yes every time
1. PR `release-0.x` → `main` (or the `fix/*` PR). Show `git log --oneline origin/main..origin/release-0.x`
   and the `check` output for that range; the owner merges on GitHub.
2. release-please updates its release PR; the owner merges it → tag `vX.Y.Z`, GitHub release.
3. Merge `main` back into `release-0.x` (brings the release commit and any hotfix).
4. Deploy production in Dokploy (manual), then check
   `curl -s https://<client domain>/api/health` → `"version":"X.Y.Z","release":"vX.Y.Z","ref":"main","channel":"release"`.
- The `.claude/hooks/guard-release-flow.py` hook refuses any `git push` whose destination is `main`
  (including `HEAD` while on main, deletes, `--all`/`--mirror`) and pushes to the retired `develop`.

## Version served (contract with crm-control-plane)
- The control plane lists the CRM versions from the GitHub tags `vX.Y.Z` and reads the deployed one from
  `GET /api/health` (`version` = plain `X.Y.Z`). Keep both: tags only from release-please, `version` never
  prefixed or decorated.
- `backend/Dockerfile` (build context = repo root) reads `VERSION`, the branch and the commit from `.git`
  without git, and bakes them with `-ldflags -X`. `internal/release`: branch `main` + valid VERSION =
  `release: vX.Y.Z`, `channel: release`; any other branch = `channel: dev` (`ref`, `sha` say which build).

## Migrations
`backend/internal/db/migrations/NNNN_*.sql`, next number of the base branch. A migration already applied
anywhere never changes or gets renamed. A patch that adds a migration numbers it after `main`; when main is
merged back into `release-0.x`, renumber the dev-line migrations that collide (they are not in production
yet). Patch and minor migrations are additive.

## Renaming develop (one-off, done on GitHub by the owner)
GitHub › Branches › rename `develop` to `release-0.x` (keeps open PRs, redirects the old name), set it as
the default branch, then point every Dokploy "development" environment at `release-0.x`. Local clones:
`git branch -m develop release-0.x && git fetch origin && git branch -u origin/release-0.x`.

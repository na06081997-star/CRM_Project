# CRM קהילה+ — working rules

- **TDD, always** (docs/tdd.md). Write a failing test before the code for every feature and bug fix, then make it pass, then refactor. Commit the test with the fix. `scripts/test.sh` must be green before a push.
- **Every screen is tested empty.** Production and dev start without demo data.
- **Mobile first.** Every screen must work at 390px without horizontal scroll. Managers and coordinators mostly use a phone.
- Hebrew RTL UI. Code, comments and docs in English. Talk to the owner in French.
- Branches and versions: skill `release-flow`, entry points `/patch`, `/minor`, `/major` (see below).
- Never commit `.env*` files or secrets. Secrets live in `../envs/<client>/*.env` and in Dokploy.
- Notifications are e-mail only in the basic pack (docs/notifications.md). Paid channels are quoted per client.
- Contracts: digital signatures go through the self-hosted OpenSign when enabled, built-in pad as fallback (docs/opensign.md).
- Auth: password + e-mail code (docs/authentication.md). The demo instance uses the user picker (`AUTH_MODE=dev`).

## Branches, versions, production (mandatory for every agent — skill `release-flow`)
- **`main` = production.** Nobody runs `git push` to `main`: it only moves through PRs merged on GitHub after
  the owner validates. The hook `.claude/hooks/guard-release-flow.py` blocks every push to `main`.
- `release-0.x` = dev line (formerly `develop`), `feat/*` branches come from it; `demo/<client>` stays equal
  to it. `fix/*` for production come from `main` and `main` is merged back into `release-0.x`.
- Start every change with `/patch`, `/minor` or `/major <comment>`: `release.py` picks the branch, and a
  breaking change (destructive migration, removed route, new required env variable) is refused outside `/major`.
- Versions are release-please's job (Conventional Commits): its release PR on `main` writes `VERSION`,
  `CHANGELOG.md` and the tag `vX.Y.Z`. Never bump, tag or push tags by hand.
- crm-control-plane reads the version list from the `vX.Y.Z` tags and the deployed version from
  `/api/health` (`version`, plus `release`, `ref`, `sha`, `channel`): keep that contract.

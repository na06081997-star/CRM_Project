# Contributing

## Branches

| Branch | Purpose |
| --- | --- |
| `main` | Production. Changes only after the owner validates them on `develop`. Deploys are manual in Dokploy. Protected: PR + passing CI required. |
| `develop` | Integration branch: every change lands here first. |
| `demo/<client>` | Demo instance of a client, kept equal to `develop`. |
| `feat/<topic>` | New features, branched from `develop`. |
| `fix/<topic>` | Bug fixes, branched from `develop`. |
| `chore/<topic>`, `docs/<topic>` | Tooling and documentation. |

Open a PR into `develop`; squash-merge with a Conventional Commit title. `develop` goes to `main` through a PR once validated.

## Commit messages — Conventional Commits

```
feat(calendar): drag bookings between rooms
fix(payments): reject check payments without a number
docs: explain Dokploy domains
chore(deps): bump pgx
feat!: rename booking statuses        ← "!" = breaking change
```

## Releases — semantic versioning

`release-please` watches `main`:

- `fix:` → patch (`0.1.0 → 0.1.1`)
- `feat:` → minor (`0.1.1 → 0.2.0`)
- `feat!:` / `BREAKING CHANGE:` → major (pre-1.0 it bumps minor)

It keeps a "release PR" open with the next version and CHANGELOG. Merging it creates the `vX.Y.Z` tag and GitHub release.

## Checklist before a PR

Tests first: see [docs/tdd.md](docs/tdd.md).

```bash
scripts/test.sh        # gofmt, vet, Go unit + integration tests, type check, Vitest
cd frontend && npm run build
```

Never commit `.env` or any credential — configuration comes only from environment variables (see `.env.example`).

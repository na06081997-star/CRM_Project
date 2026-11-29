#!/usr/bin/env python3
"""CRM_Project — branches and versions: main = production (via GitHub PRs), release-0.x = dev line,
release-please tags vX.Y.Z and keeps VERSION / CHANGELOG.md.

  release.py plan  patch|minor|major "<comment>"   base branch, work branch, worktree, expected version
  release.py check <base> [<head>]                 breaking change? (exit 1 if so)
  release.py next  patch|minor|major               version release-please will give the next release
  release.py version                               VERSION of this checkout
  release.py notes <X.Y.Z>                         section X.Y.Z of CHANGELOG.md

The /patch, /minor and /major skills rely on it: one rule for every agent.
"""
from __future__ import annotations

import json
import re
import subprocess
import sys
import unicodedata
from pathlib import Path

TAG_RE = re.compile(r"^v(\d+)\.(\d+)\.(\d+)$")
LINE_RE = re.compile(r"^release-(\d+)\.x$")
LEGACY_DEV = "develop"
KINDS = ("patch", "minor", "major")
MIGRATIONS = "backend/internal/db/migrations"
CONFIG = "backend/internal/config"


def git(*args: str) -> str:
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout.strip()


def root() -> Path:
    return Path(git("rev-parse", "--show-toplevel"))


def main_checkout() -> Path:
    return Path(git("rev-parse", "--path-format=absolute", "--git-common-dir")).parent


def tags() -> list[tuple[int, int, int]]:
    git("fetch", "-q", "--tags", "origin")
    out = [TAG_RE.match(t) for t in git("tag", "--list", "v*").splitlines()]
    return sorted(tuple(int(g) for g in m.groups()) for m in out if m)  # type: ignore[misc]


def remote_branches() -> set[str]:
    raw = git("ls-remote", "--heads", "origin").splitlines()
    return {line.split("refs/heads/", 1)[1] for line in raw if "refs/heads/" in line}


def slug(comment: str) -> str:
    ascii_ = unicodedata.normalize("NFKD", comment).encode("ascii", "ignore").decode().lower()
    words = re.sub(r"[^a-z0-9]+", "-", ascii_).strip("-")
    return words[:40].rstrip("-") or "change"


def bump(version: tuple[int, int, int], kind: str) -> str:
    """release-please with bump-minor-pre-major: before 1.0.0 a breaking change bumps the minor."""
    major, minor, patch = version
    if kind == "major" and major > 0:
        return f"{major + 1}.0.0"
    if kind in ("major", "minor"):
        return f"{major}.{minor + 1}.0"
    return f"{major}.{minor}.{patch + 1}"


def latest() -> tuple[int, int, int]:
    known = tags()
    if not known:
        sys.exit("no vX.Y.Z tag on origin: release-please has not published a version yet")
    return known[-1]


def dev_line(branches: set[str]) -> str:
    lines = sorted(int(m.group(1)) for b in branches if (m := LINE_RE.match(b)))
    if lines:
        return f"release-{lines[-1]}.x"
    if LEGACY_DEV in branches:
        return LEGACY_DEV
    sys.exit("origin has neither release-M.x nor develop: the dev line is missing (skill release-flow)")


def plan(kind: str, comment: str) -> dict:
    branches = remote_branches()
    line = dev_line(branches)
    base, prefix = ("main", "fix") if kind == "patch" else (line, "feat")
    name, n = f"{prefix}/{slug(comment)}", 2
    while name in branches:
        name, n = f"{prefix}/{slug(comment)}-{n}", n + 1
    out = {
        "kind": kind,
        "base": base,
        "branch": name,
        "pr_target": base,
        "target_version": bump(latest(), kind),
        "worktree": str(main_checkout().parent / f"{main_checkout().name}-{name.split('/', 1)[1]}"),
        "after_merge": (f"merge main back into {line} (and fast-forward demo/<client>)" if kind == "patch"
                        else f"fast-forward demo/<client> to {line}; production = PR {line} -> main"),
    }
    if line == LEGACY_DEV:
        out["warning"] = "origin/release-0.x does not exist yet: develop is still the dev line (rename pending)"
    return out


# --- Breaking changes --------------------------------------------------------

BREAKING_SQL = re.compile(
    r"\b(DROP\s+(TABLE|COLUMN|TYPE|SCHEMA|VIEW|FUNCTION)|RENAME\s+(TO|COLUMN)|"
    r"ALTER\s+COLUMN\s+\w+\s+(SET\s+DATA\s+)?TYPE|ALTER\s+COLUMN\s+\w+\s+SET\s+NOT\s+NULL|TRUNCATE|"
    r"DELETE\s+FROM)\b", re.I)
ADD_NOT_NULL = re.compile(r"\bADD\s+(COLUMN\s+)?\w+\s+[^,;]*\bNOT\s+NULL\b", re.I)
HAS_DEFAULT = re.compile(r"\bDEFAULT\b", re.I)
CHI_ROUTE = re.compile(r'\br\.(Get|Post|Put|Patch|Delete|Route|Mount)\(\s*"([^"]+)"')
REQUIRED_ENV = re.compile(r"\$\{([A-Z0-9_]+):?\?[^}]*\}")
REQUIRED_CONFIG = re.compile(r"\b(is|are) required\b")
ENV_NAME = re.compile(r"\b[A-Z][A-Z0-9]*_[A-Z0-9_]+\b|\b[A-Z]{3,}\b")


def diff_lines(base: str, head: str, *paths: str) -> list[tuple[str, str, str]]:
    """(file, '+' or '-', line) for added or removed lines."""
    out, current_file = [], ""
    for line in git("diff", "--unified=0", f"{base}...{head}", "--", *paths).splitlines():
        if line.startswith("+++ "):
            current_file = line[6:] if line.startswith("+++ b/") else ""
        elif line.startswith("--- "):
            if line.startswith("--- a/"):
                current_file = current_file or line[6:]
            continue
        elif line[:1] in "+-":
            out.append((current_file, line[0], line[1:]))
    return out


def removed_files(base: str, head: str, *paths: str) -> list[str]:
    return [f for f in git("diff", "--name-only", "--diff-filter=DR", f"{base}...{head}", "--", *paths).splitlines() if f]


def check(base: str, head: str) -> list[str]:
    reasons: list[str] = []
    for subject_body in git("log", "--format=%s%n%b%x00", f"{base}..{head}").split("\x00"):
        subject = subject_body.strip().splitlines()[0] if subject_body.strip() else ""
        if re.search(r"(?m)^BREAKING[ -]CHANGE:", subject_body) or re.match(r"^\w+(\([^)]*\))?!:", subject):
            reasons.append(f"commit marked breaking: \"{subject}\"")

    for f in removed_files(base, head, MIGRATIONS):
        reasons.append(f"migration removed or renamed {f}: an applied migration never changes")
    edited: set[str] = set()
    for f, sign, text in diff_lines(base, head, f"{MIGRATIONS}/*.sql"):
        if sign == "-":
            edited.add(f)
        elif BREAKING_SQL.search(text):
            reasons.append(f"destructive migration {f}: {text.strip()[:90]}")
        elif ADD_NOT_NULL.search(text) and not HAS_DEFAULT.search(text):
            reasons.append(f"NOT NULL column without DEFAULT {f}: {text.strip()[:90]}")
    for f in sorted(edited - set(removed_files(base, head, MIGRATIONS))):
        reasons.append(f"existing migration edited {f}: write a new migration instead")

    routes: dict[str, set[str]] = {"-": set(), "+": set()}
    required: set[str] = set()
    for f, sign, text in diff_lines(base, head, "backend/*.go"):
        if f.endswith("_test.go"):
            continue
        if m := CHI_ROUTE.search(text):
            routes[sign].add(f"{m.group(1).upper()} {m.group(2)} ({f.rsplit('/', 1)[-1]})")
        if f.startswith(CONFIG) and REQUIRED_CONFIG.search(text):
            for var in ENV_NAME.findall(text.split("required", 1)[0]):
                (required.add if sign == "+" else required.discard)(var)
    for route in sorted(routes["-"] - routes["+"]):
        reasons.append(f"API route removed or renamed: {route}")
    for var in sorted(required):
        reasons.append(f"new required environment variable {var} ({CONFIG}): every client's Dokploy env must change")

    for f, sign, text in diff_lines(base, head, "docker-compose*.yml", "deploy/*.yml"):
        if sign == "+":
            for var in REQUIRED_ENV.findall(text):
                reasons.append(f"new required environment variable {var} ({f}): every client's Dokploy env must change")
    return reasons


def changelog_section(version: str) -> str | None:
    path = root() / "CHANGELOG.md"
    if not path.exists():
        return None
    m = re.search(rf"^##+ \[?{re.escape(version)}\]?[^\n]*\n(.*?)(?=^##+ \[?\d+\.\d+\.\d+|\Z)",
                  path.read_text(), re.M | re.S)
    return m.group(1).strip() if m and m.group(1).strip() else None


def main() -> None:
    args = sys.argv[1:]
    if len(args) >= 2 and args[0] == "plan" and args[1] in KINDS:
        print(json.dumps(plan(args[1], " ".join(args[2:])), ensure_ascii=False, indent=2))
    elif len(args) in (2, 3) and args[0] == "check":
        reasons = check(args[1], args[2] if len(args) == 3 else "HEAD")
        print(json.dumps({"breaking": bool(reasons), "reasons": reasons}, ensure_ascii=False, indent=2))
        sys.exit(1 if reasons else 0)
    elif len(args) == 2 and args[0] == "next" and args[1] in KINDS:
        print(bump(latest(), args[1]))
    elif args == ["version"]:
        print((root() / "VERSION").read_text().strip())
    elif len(args) == 2 and args[0] == "notes":
        section = changelog_section(args[1])
        if not section:
            sys.exit(f"CHANGELOG.md: no section {args[1]}")
        print(section)
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    main()

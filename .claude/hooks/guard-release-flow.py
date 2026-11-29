#!/usr/bin/env python3
"""Hook PreToolUse (Bash): main is production and only moves through GitHub.

Code reaches main by a PR release-0.x -> main (or fix/* -> main) merged on
GitHub after the owner validates; release-please then tags vX.Y.Z when its
release PR is merged. No agent ever runs `git push` to main. Blocks (exit 2)
any push whose destination is main, a deletion of main, and pushes to the
retired `develop` line. Full procedure: skill release-flow.
"""
import json
import re
import shlex
import subprocess
import sys

FROZEN = {"develop": "develop was renamed release-0.x: push to release-0.x (skill release-flow)."}


def refspecs(args: list[str]) -> list[str]:
    positional, skip = [], False
    for a in args:
        if skip:
            skip = False
        elif a in ("-o", "--push-option", "--repo", "--receive-pack", "--exec"):
            skip = True
        elif not a.startswith("-"):
            positional.append(a)
    return positional[1:]


def dst(spec: str) -> str:
    target = spec.lstrip("+").split(":")[-1]
    return target.removeprefix("refs/heads/")


def current_branch(cwd: str | None) -> str:
    try:
        return subprocess.run(["git", "branch", "--show-current"], cwd=cwd or None, capture_output=True,
                              text=True, timeout=5).stdout.strip()
    except (OSError, subprocess.SubprocessError):
        return ""


MAIN_REASON = ("main is production: never push to it. Open a PR to main, merged on GitHub once the owner "
               "says yes; release-please then tags vX.Y.Z (skill release-flow).")


def check(command: str, cwd: str | None = None) -> str | None:
    for segment in re.split(r"&&|\|\||;|\||\n", command):
        try:
            words = shlex.split(segment)
        except ValueError:
            continue
        if "git" not in words:
            continue
        rest = words[words.index("git") + 1:]
        if "push" not in rest:
            continue
        args = rest[rest.index("push") + 1:]
        if any(a in ("--all", "--mirror") for a in args):
            return "git push --all/--mirror is not allowed: push one named branch (skill release-flow)."
        specs = refspecs(args)
        if not specs or any(dst(s) == "HEAD" for s in specs):
            here = current_branch(cwd)
            specs = specs + [here] if here else specs
        for spec in specs:
            target = dst(spec)
            if target in FROZEN:
                return FROZEN[target]
            if target == "main":
                return MAIN_REASON
    return None


def main() -> None:
    try:
        data = json.load(sys.stdin)
    except json.JSONDecodeError:
        return
    reason = check(data.get("tool_input", {}).get("command", ""), data.get("cwd"))
    if reason:
        print(reason, file=sys.stderr)
        sys.exit(2)


if __name__ == "__main__":
    main()

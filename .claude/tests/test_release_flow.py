"""Tests of the release-flow hook and release.py: python3 -m unittest discover -s .claude/tests"""
import importlib.util
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent.parent


def load(name: str, path: Path):
    spec = importlib.util.spec_from_file_location(name, path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


guard = load("guard", HERE / "hooks" / "guard-release-flow.py")
release = load("release", HERE / "skills" / "release-flow" / "release.py")


def sh(cwd, *args):
    subprocess.run(args, cwd=cwd, check=True, capture_output=True)


class GuardTest(unittest.TestCase):
    def setUp(self):
        self.repo = tempfile.mkdtemp()
        sh(self.repo, "git", "init", "-q", "-b", "main")
        sh(self.repo, "git", "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "init")

    def blocked(self, cmd, cwd=None):
        return guard.check(cmd, cwd or self.repo) is not None

    def test_every_push_to_main_is_blocked(self):
        for cmd in ["git push origin main", "git push origin HEAD:main", "git push origin feat/x:refs/heads/main",
                    "git push --force origin main", "git push origin +main", "git push origin :main",
                    "git push origin --delete main", "cd x && git push -u origin main",
                    "git -C repo push origin v0.2.0^{commit}:refs/heads/main", "git push --all origin",
                    "git push origin develop"]:
            self.assertTrue(self.blocked(cmd), cmd)

    def test_bare_push_on_main_is_blocked(self):
        self.assertTrue(self.blocked("git push"))
        self.assertTrue(self.blocked("git push origin HEAD"))

    def test_work_branches_pass(self):
        sh(self.repo, "git", "checkout", "-q", "-b", "feat/x")
        for cmd in ["git push -u origin feat/x", "git push", "git push origin HEAD", "git push origin release-0.x",
                    "git push origin fix/main-menu", "git commit -m 'push main'", "gh pr create --base main"]:
            self.assertFalse(self.blocked(cmd), cmd)


class BumpTest(unittest.TestCase):
    def test_pre_1_0_breaking_bumps_the_minor(self):
        self.assertEqual(release.bump((0, 2, 3), "patch"), "0.2.4")
        self.assertEqual(release.bump((0, 2, 3), "minor"), "0.3.0")
        self.assertEqual(release.bump((0, 2, 3), "major"), "0.3.0")
        self.assertEqual(release.bump((1, 2, 3), "major"), "2.0.0")

    def test_slug(self):
        self.assertEqual(release.slug("Export PDF des contrats — été"), "export-pdf-des-contrats-ete")


class CheckTest(unittest.TestCase):
    def setUp(self):
        self.repo = Path(tempfile.mkdtemp())
        self.cwd = os.getcwd()
        os.chdir(self.repo)
        sh(self.repo, "git", "init", "-q", "-b", "main")
        self.write("backend/internal/db/migrations/0001_init.sql", "CREATE TABLE a (id int);\n")
        self.write("backend/internal/api/router.go", 'r.Get("/api/health", s.health)\nr.Get("/api/a", s.a)\n')
        self.write("backend/internal/config/config.go", 'errs = append(errs, errors.New("DATABASE_URL is required"))\n')
        self.write("docker-compose.yml", "services: {}\n")
        self.commit("feat: init")
        sh(self.repo, "git", "branch", "base")

    def tearDown(self):
        os.chdir(self.cwd)

    def write(self, path, text):
        p = self.repo / path
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text)

    def commit(self, msg):
        sh(self.repo, "git", "add", "-A")
        sh(self.repo, "git", "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "-m", msg)

    def test_additive_change_is_compatible(self):
        self.write("backend/internal/db/migrations/0002_b.sql",
                   "CREATE TABLE b (id int);\nALTER TABLE a ADD COLUMN n text NOT NULL DEFAULT '';\n")
        self.write("backend/internal/api/router.go", 'r.Get("/api/health", s.health)\nr.Get("/api/a", s.a)\nr.Post("/api/b", s.b)\n')
        self.commit("feat: b")
        self.assertEqual(release.check("base", "HEAD"), [])

    def test_breaking_changes_are_listed(self):
        self.write("backend/internal/db/migrations/0001_init.sql", "CREATE TABLE a (id bigint);\n")
        self.write("backend/internal/db/migrations/0002_b.sql",
                   "ALTER TABLE a DROP COLUMN x;\nALTER TABLE a ADD COLUMN y int NOT NULL;\n")
        self.write("backend/internal/api/router.go", 'r.Get("/api/health", s.health)\n')
        self.write("backend/internal/config/config.go",
                   'errs = append(errs, errors.New("DATABASE_URL is required"))\n'
                   'errs = append(errs, errors.New("OPENAI_KEY is required"))\n')
        self.write("docker-compose.yml", "services:\n  b:\n    environment:\n      X: ${NEW_SECRET:?set it}\n")
        self.commit("refactor!: drop a.x")
        text = "\n".join(release.check("base", "HEAD"))
        for needle in ["commit marked breaking", "destructive migration", "NOT NULL column without DEFAULT",
                       "existing migration edited", "GET /api/a", "OPENAI_KEY", "NEW_SECRET"]:
            self.assertIn(needle, text)
        self.assertNotIn("DATABASE_URL", text)

    def test_changelog_notes_read_release_please_format(self):
        self.write("CHANGELOG.md", "# Changelog\n\n## [0.2.0](https://x/compare/v0.1.0...v0.2.0) (2026-11-01)\n\n"
                                   "### Features\n\n* a\n\n## 0.1.0 (2026-10-01)\n\n* first\n")
        self.commit("chore: changelog")
        self.assertEqual(release.changelog_section("0.2.0"), "### Features\n\n* a")
        self.assertEqual(release.changelog_section("0.1.0"), "* first")


if __name__ == "__main__":
    unittest.main()

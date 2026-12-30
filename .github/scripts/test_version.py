import unittest

from version import next_tag


class VersionTests(unittest.TestCase):
    def test_versions(self):
        for message, expected in [
            ("fix(api): validate input", "v1.2.4"),
            ("perf: reduce polling", "v1.2.4"),
            ("feat(ui): add alerts", "v1.3.0"),
            ("refactor(cli)!: remove flag", "v2.0.0"),
            ("fix: change defaults\n\nBREAKING CHANGE: replace keys", "v2.0.0"),
            ("docs: explain setup", ""),
            ("ci: add check", ""),
        ]:
            with self.subTest(message=message):
                self.assertEqual(next_tag((1, 2, 3), [message]), expected)

    def test_first_release_and_precedence(self):
        commits = ["feat: add client", "fix: handle disconnect"]
        self.assertEqual(next_tag(None, commits), "v0.1.0")
        self.assertEqual(next_tag((0, 8, 4), commits), "v0.9.0")
        self.assertEqual(next_tag((0, 8, 4), []), "")

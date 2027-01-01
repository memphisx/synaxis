import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class Promotion(unittest.TestCase):
    def simulate(self, ref="refs/heads/main", tag="v1.0.0", **overrides):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            for name, body in {
                "gh": """
if [ "$1" = api ]; then echo "$HEAD_SHA"; exit; fi
if [ "$2" = view ]; then echo false; exit; fi
case " $* " in
  *" release/SYNAXIS-SHA256 release/SYNAXIS-SHA256.sig "*) ;;
  *) exit 2 ;;
esac
echo release >> actions
exit "${FAIL:-0}"
""",
                "docker": 'echo "$5 $6" >> actions',
                "git": 'echo "$EXISTING"',
            }.items():
                file = root / name
                file.write_text("#!/bin/sh\n" + body)
                file.chmod(0o700)
            env = dict(PATH=folder + os.pathsep + os.environ["PATH"],
                       GITHUB_REF=ref, GITHUB_REPOSITORY="Owner/App",
                       GITHUB_SHA="1" * 40, HEAD_SHA="1" * 40,
                       TAG=tag, DIGEST="sha256:" + "a" * 64)
            env.update(overrides)
            script = Path(__file__).resolve().with_name("promote.sh")
            log = root / "actions"
            log.touch()
            result = subprocess.run(["bash", script], env=env, cwd=root, capture_output=True)
            return result.returncode, log.read_text().splitlines()

    def test_release_failure_keeps_aliases(self):
        self.assertEqual(self.simulate(FAIL="1"), (1, ["release"]))

    def test_superseded_build(self):
        self.assertEqual(self.simulate(HEAD_SHA="2" * 40), (0, []))
        self.assertNotEqual(self.simulate(HEAD_SHA="")[0], 0)

    def test_aliases(self):
        def alias(tag):
            return f"ghcr.io/owner/app:{tag} ghcr.io/owner/app@sha256:" + "a" * 64
        version, latest = alias("v1.0.0"), alias("latest")
        self.assertEqual(self.simulate(), (0, ["release", version, latest]))
        self.assertEqual(self.simulate(tag=""), (0, [latest]))
        self.assertEqual(self.simulate(tag="", EXISTING="v1.0.0"), (0, [version, latest]))
        self.assertEqual(self.simulate("refs/tags/v1.0.0", ""), (0, [version]))

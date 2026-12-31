import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class AndroidSigningTests(unittest.TestCase):
    def test_release_requires_both_secrets_before_build(self):
        script = Path(__file__).resolve().parents[2] / "scripts/package-android.sh"
        key = "ANDROID_KEYSTORE_BASE64"
        password = "ANDROID_KEYSTORE_PASSWORD"
        for supplied, missing in [({}, key), ({key: "test"}, password), ({password: "test"}, key)]:
            with self.subTest(missing=missing), tempfile.TemporaryDirectory() as out:
                result = subprocess.run(
                    [script, "v1.0.0", out],
                    env={"PATH": os.environ["PATH"], **supplied},
                    capture_output=True,
                    text=True,
                )
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("Missing " + missing, result.stderr)
                self.assertFalse(list(Path(out).iterdir()))

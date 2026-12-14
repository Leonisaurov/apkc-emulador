"""Run host tic through the actual staging helper and inspect the fixed data."""
import hashlib
from pathlib import Path
import tempfile
import unittest

import stage


class StageTerminfo(unittest.TestCase):
    def test_fixed_data_profile(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            (root / "opt").mkdir()
            stage.stage_terminal_terminfo(root)
            profile = root / "opt/apkc-terminfo"
            files = {p.relative_to(root).as_posix() for p in root.rglob("*") if p.is_file()}
            self.assertEqual(files, {"opt/apkc-terminfo/v1.sha256", "opt/apkc-terminfo/a/apkc-256color"})
            data = (profile / "a/apkc-256color").read_bytes()
            self.assertEqual(data[:2], b"\x1e\x02")
            self.assertLessEqual(len(data), 4096)
            self.assertEqual((profile / "v1.sha256").read_text(), hashlib.sha256(data).hexdigest()+"\n")
            self.assertEqual(profile.stat().st_mode & 0o777, 0o555)
            self.assertEqual((profile / "a").stat().st_mode & 0o777, 0o555)
            for file in files:
                self.assertEqual((root / file).stat().st_mode & 0o777, 0o444)
            # Restore disposable tree modes for tempfile cleanup as ordinary UID.
            (profile / "a").chmod(0o755)
            profile.chmod(0o755)


if __name__ == "__main__":
    unittest.main()

#!/usr/bin/env python3
"""Exercise the real cloud runner's signal traps using isolated command fixtures."""
import json
import os
from pathlib import Path
import signal
import subprocess
import tempfile
import time
import unittest


COMMAND = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
root = pathlib.Path(os.environ["GOSS_SIGNAL_FIXTURE"])
a = sys.argv[1:]
mode = pathlib.Path(sys.argv[0]).name
with (root / "calls").open("a") as out:
    out.write(json.dumps([mode, *a]) + "\n")
if mode == "linuxkit":
    sys.exit(0)
if mode == "zellij":
    (root / "ready").touch()
    sys.exit(0)
if a[:2] == ["auth", "list"]:
    print("isolated-signal-test")
elif a[:3] == ["storage", "buckets", "create"]:
    (root / "bucket").touch()
elif a[:2] == ["storage", "cp"]:
    (root / "object").touch()
elif a[:3] == ["compute", "images", "create"]:
    (root / "image").touch()
elif a[:3] == ["compute", "instances", "create"]:
    (root / "vm").touch()
    (root / "disk").touch()
elif a[:3] == ["compute", "instances", "delete"]:
    (root / "vm").unlink()
    (root / "disk").unlink()
elif a[:3] == ["compute", "images", "delete"]:
    (root / "image").unlink()
elif a[:2] == ["storage", "rm"]:
    (root / "object").unlink()
    (root / "bucket").unlink()
elif a[:2] == ["compute", "instances"] or a[:2] == ["compute", "disks"] or a[:2] == ["compute", "images"]:
    key = {"instances": "vm", "disks": "disk", "images": "image"}[a[1]]
    if (root / key).exists(): print("not-cleaned")
elif a[:3] == ["storage", "buckets", "list"]:
    if (root / "bucket").exists(): print("not-cleaned")
else:
    raise SystemExit("unexpected fixture command: " + repr(a))
'''


class SignalCleanup(unittest.TestCase):
    def test_each_termination_signal_runs_full_cleanup(self):
        runner = Path(__file__).with_name("gcp.sh").resolve()
        for sig in (signal.SIGHUP, signal.SIGINT, signal.SIGTERM):
            with self.subTest(signal=sig.name), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                tools = root / "bin"
                tools.mkdir()
                for name in ("gcloud", "linuxkit", "zellij"):
                    tool = tools / name
                    tool.write_text(COMMAND)
                    tool.chmod(0o755)
                sentinel = root / "user-resource"
                sentinel.write_text("untouched")
                env = dict(os.environ, GOSS_SIGNAL_FIXTURE=tmp,
                           GCLOUD=str(tools / "gcloud"), LINUXKIT=str(tools / "linuxkit"),
                           GOSS_EVIDENCE=str(root / "evidence"), PATH=f"{tools}:{os.environ['PATH']}")
                proc = subprocess.Popen(["/bin/sh", str(runner)], env=env,
                                        stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
                try:
                    deadline = time.monotonic() + 15
                    while not (root / "ready").exists():
                        if proc.poll() is not None or time.monotonic() > deadline:
                            self.fail("fixture did not reach created-resource phase")
                        time.sleep(0.01)
                    proc.send_signal(sig)
                    output, _ = proc.communicate(timeout=15)
                    self.assertEqual(proc.returncode, 128 + sig, output)
                    self.assertIn("GOSS GCP CLEANUP VERIFIED:", output)
                    for name in ("vm", "disk", "image", "object", "bucket"):
                        self.assertFalse((root / name).exists(), name)
                    calls = [json.loads(line) for line in (root / "calls").read_text().splitlines()]
                    for kind in ("instances", "disks", "images"):
                        self.assertEqual(sum(call[1:4] == ["compute", kind, "list"] for call in calls), 1)
                    self.assertEqual(sum(call[1:4] == ["storage", "buckets", "list"] for call in calls), 1)
                    self.assertEqual(sentinel.read_text(), "untouched")
                finally:
                    if proc.poll() is None:
                        proc.kill()
                        proc.communicate()


if __name__ == "__main__":
    unittest.main()

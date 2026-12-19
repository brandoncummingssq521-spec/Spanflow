"""Black-box CLI checks. Usage: python tests/smoke.py PATH_TO_BINARY [--full]."""
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
import wave
from pathlib import Path

EXE = Path(sys.argv[1]).resolve(strict=True)
FULL = "--full" in sys.argv[2:]


class CLI(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="spanflow sample ")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()

    def call(self, *args, rc=0, path=None):
        env = dict(os.environ, SPANFLOW_PYTHON=sys.executable, TMPDIR=str(self.root),
                   TMP=str(self.root), TEMP=str(self.root))
        if path is not None:
            env["PATH"] = path
        job = subprocess.run([EXE, *args], cwd=self.root, capture_output=True, check=False,
                             timeout=60, env=env, encoding="utf8")
        self.assertEqual(job.returncode, rc, (args, job.stdout, job.stderr))
        return job.stdout

    def test_cli(self):
        self.assertIn("vault-check", self.call("--help"))
        self.assertIn("python", self.call("doctor"))
        self.assertEqual("0.1.0", self.call("version").strip())
        self.call("unknown", rc=2)

    def test_start(self):
        (self.root / "STATUS.md").write_text("\n".join(map(str, range(36))), "utf8")
        (self.root / "BRIEF.md").write_text("Current task\n", "utf8")
        (self.root / "main.py").touch()
        data = json.loads(self.call("start", ".", "--brief"))
        self.assertEqual(data["status"].splitlines()[-1], "29")
        self.assertEqual(data["brief"], "Current task")
        self.assertEqual(data["entries"], ["main.py"])
        if shutil.which("git"):
            subprocess.run(["git", "init", "-q"], cwd=self.root, check=True)
            self.assertGreater(json.loads(self.call("start"))["git"]["changed"], 0)
            self.assertNotIn("git", json.loads(self.call("start", "--no-git")))

    def test_code(self):
        p = self.root / "语法 & demo.py"
        p.write_text("class A:\n    @staticmethod\n    async def read():\n        return 1\n"
                     "class B:\n    def read(self): pass\nraise RuntimeError()\n", "utf8")
        self.assertIn("@staticmethod", self.call("code", p.name, "A.read"))
        self.assertIn("omitted", self.call("code", p.name, "A.read", "--lines", "2"))
        missing = json.loads(self.call("code", p.name, "read", "absent", rc=1))
        self.assertEqual([x["count"] for x in missing["unresolved"]], [2, 0])
        self.call("code", p.name, "A", "--lines", "1", rc=2)
        self.call("code", "credentials.py", "f", rc=2)

    def test_text(self):
        p = self.root / "two words.txt"
        p.write_bytes("一\r\ntwo\nthree".encode())
        got = self.call("lines", p.name+":3-4", p.name+":1-1")
        self.assertEqual(got, "two words.txt:3-3/3\nthree\ntwo words.txt:1-1/3\n一\n")
        self.assertIn("@2", self.call("find", "two", p.name))
        self.call("find", "nope", p.name, rc=1)
        self.assertIn("three", self.call("lines", "absent.txt:1-1", p.name+":3-3", rc=2))
        self.assertIn(hashlib.sha256(p.read_bytes()).hexdigest(), self.call("hash", p.name))
        self.call("hash", ".env", rc=2)

    def test_json(self):
        p = self.root / "data.json"
        p.write_text('{"a/b":[null,123456789123456789]}', "utf8")
        self.assertEqual(json.loads(self.call("json", p.name, "/a~1b/1", "/a~1b/0")),
                         [123456789123456789, None])
        self.assertEqual("", self.call("json", p.name, "/a~1b/1", "/missing", rc=2))

    def test_vault(self):
        (self.root / "A.md").write_text("[[B#Section|alias]]", "utf8")
        (self.root / "B.md").write_text("~~~\n[[ignored]]\n~~~\n[[A]]", "utf8")
        index = self.root / "SPANFLOW_INDEX.md"
        self.assertEqual(json.loads(self.call("vault-check", "."))["issues"], 0)
        self.assertFalse(index.exists())
        self.call("vault-check", ".", "--write-index")
        self.assertIn("[[B]]", index.read_text("utf8"))
        (self.root / "A.md").write_text("[[missing]]", "utf8")
        self.assertEqual(json.loads(self.call("vault-check", ".", rc=1))["issues"], 1)
        index.write_text("keep", "utf8")
        self.call("vault-check", ".", "--write-index", rc=2)
        self.assertEqual(index.read_text("utf8"), "keep")

    def test_custom_vault(self):
        args = ["vault-check", ".", "--trusted-scripts", str(self.root)]
        first = self.root / "update_index.py"
        first.write_text("raise SystemExit(7)", "utf8")
        (self.root / "lint_vault.py").write_text("print('lint ran')", "utf8")
        self.call(*args, rc=2)
        self.assertEqual(self.call(*args, "--write-index", rc=7), "")
        first.write_text("print('updated')", "utf8")
        self.assertEqual(self.call(*args, "--write-index"), "updated\nlint ran\n")

    def test_missing_tools(self):
        (self.root / "ok.py").touch()
        self.call("check", "ok.py", path="", rc=2)
        self.call("media", "audio.wav", path="", rc=2)

    def test_ruff(self):
        if not FULL and not shutil.which("ruff"):
            self.skipTest("install Ruff for this check")
        p = self.root / "broken.py"
        p.write_text("import sys\n\n\ndef f():\n    unused_val = 1\n    return missing\n", "utf8")
        before = p.read_bytes()
        data = json.loads(self.call("check", "--isolated", p.name, p.name, rc=1))
        raw = json.loads(Path(data["raw"]).read_bytes())
        self.assertEqual(data["issues"], len(raw))
        self.assertEqual(data["rules"]["F821"]["n"], 1)
        self.assertGreaterEqual(data["fixes"]["safe"], 1)
        self.assertGreaterEqual(data["fixes"]["unsafe"], 1)
        self.assertEqual(p.read_bytes(), before)
        p.write_text("print(42)\n", "utf8")
        self.assertNotIn("raw", json.loads(self.call("check", "--isolated", p.name)))
        self.assertIn("raw", json.loads(self.call("check", "--isolated", "--keep", p.name)))
        (self.root / "ruff.toml").write_text("[lint]\nselect = [", "utf8")
        bad = json.loads(self.call("check", p.name, rc=2))
        self.assertTrue(Path(bad["raw"]).with_name("stderr.txt").is_file())

    def test_media(self):
        if not FULL:
            if not shutil.which("ffprobe"):
                self.skipTest("install ffprobe with fd support for this check")
            protocols = subprocess.run(["ffprobe", "-v", "error", "-protocols"],
                                       capture_output=True, check=True, timeout=15)
            if b"fd" not in protocols.stdout.split():
                self.skipTest("ffprobe lacks the fd protocol")
        p = self.root / "音乐 & audio.wav"
        with wave.open(str(p), "wb") as w:
            w.setparams((1, 2, 8000, 8000, "NONE", ""))
            w.writeframes(bytes(16000))
        data = json.loads(self.call("media", p.name, "missing.wav", p.name, rc=1))
        self.assertEqual([r["i"] for r in data], [1, 2, 3])
        self.assertEqual([data[0]["ms"], data[2]["hz"]], [1000, 8000])
        self.assertIn("error", data[1])


if __name__ == "__main__":
    unittest.main(argv=sys.argv[:1], verbosity=2)

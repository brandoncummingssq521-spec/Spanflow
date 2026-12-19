"""Build local archives from a reviewed Git tree and a tested native binary."""
import argparse
import hashlib
import os
import re
import subprocess
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def command(*args):
    return subprocess.run(args, cwd=ROOT, capture_output=True, check=True).stdout


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("platform", help="e.g. windows-amd64")
    parser.add_argument("--output", type=Path, default=ROOT / "dist")
    args = parser.parse_args()
    exe = args.binary.resolve(strict=True)
    version = command(str(exe), "version").decode("ascii").strip()
    if not re.fullmatch(r"\d+\.\d+\.\d+", version) or not re.fullmatch(
            r"[a-z0-9]+-[a-z0-9]+", args.platform):
        parser.error("invalid version or platform")
    if command("git", "status", "--porcelain", "--untracked-files=no"):
        parser.error("commit reviewed changes before packaging")
    files = command("git", "ls-files", "-z").decode("utf8").strip("\0").split("\0")
    if not {"LICENSE", "main.go", "go.mod", "README.md"} <= set(files):
        parser.error("required files missing")
    for name in files:
        path = ROOT / name
        if (path.is_symlink() or not path.resolve().is_relative_to(ROOT)
                or any(p.lower().startswith(".env") for p in path.parts)
                or path.suffix.lower() in {".exe", ".pem", ".key", ".pfx", ".log", ".db"}):
            parser.error("unexpected tracked file")
    goroot = Path(os.environ.get("GOROOT") or command("go", "env", "GOROOT").decode().strip())
    prefix = f"spanflow-{version}"
    args.output.mkdir(parents=True, exist_ok=False)
    sums = []
    for platform in ("source", args.platform):
        dest = args.output / f"{prefix}-{platform}.zip"
        with zipfile.ZipFile(dest, "x", compression=zipfile.ZIP_DEFLATED) as archive:
            for name in files:
                archive.write(ROOT / name, f"{prefix}/{name}")
            if platform != "source":
                binary = "spanflow.exe" if platform.startswith("windows-") else "spanflow"
                archive.write(exe, f"{prefix}/bin/{binary}")
                for notice in ("LICENSE", "PATENTS"):
                    archive.write(goroot / notice, f"{prefix}/notices/Go-{notice}.txt")
        sums.append(f"{hashlib.sha256(dest.read_bytes()).hexdigest()}  {dest.name}")
    (args.output / "SHA256SUMS").write_text("\n".join(sums) + "\n", encoding="ascii", newline="\n")
    print("\n".join(sums))


if __name__ == "__main__":
    main()

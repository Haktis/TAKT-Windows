"""Build the portable Windows x64 archive from a clean staging directory."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess as sp
import tarfile
import tempfile
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parents[1]
META = ROOT / "windows"
SOURCES = json.loads((META / "dependencies.json").read_text())
TARGET = dict(os.environ, GOARCH="amd64", GOOS="windows", CGO_ENABLED="0")


def run(*args, **kwargs):
    sp.run([str(x) for x in args], check=True, **kwargs)


def sha(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def acquire(cache):
    cache.mkdir(parents=True, exist_ok=True)
    for name, spec in SOURCES.items():
        path = cache / name
        if not path.is_file():
            tmp = path.with_suffix(".part")
            with urllib.request.urlopen(spec["url"], timeout=180) as src, tmp.open("wb") as dst:
                shutil.copyfileobj(src, dst)
            if sha(tmp) != spec["sha256"]:
                raise ValueError(f"Bad download: {name}")
            tmp.replace(path)
        if sha(path) != spec["sha256"]:
            raise ValueError(f"Unexpected digest: {name}")


def build(stage):
    icon = ROOT / "takt_windows_amd64.syso"
    if icon.exists():
        raise FileExistsError(icon)
    try:
        run("rsrc", "-arch", "amd64", "-ico", META / "takt.ico", "-o", icon)
        run("go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w -H windowsgui",
            "-o", stage / "TAKT.exe", ".", env=TARGET)
    finally:
        icon.unlink(missing_ok=True)


def notices(folder):
    folder.mkdir()
    mods = sp.check_output(["go", "list", "-deps", "-f",
        "{{if .Module}}{{.Module.Path}}|{{.Module.Dir}}{{end}}", "."], env=TARGET, text=True)
    for line in sorted(set(mods.splitlines())):
        if "|" not in line:
            continue
        name, where = line.split("|")
        if name == "takt":
            continue
        for pattern in ["LICENSE*", "LICENCE*", "COPYING*", "NOTICE*"]:
            for f in Path(where).glob(pattern):
                if f.is_file():
                    shutil.copy(f, folder / (name.replace("/", "-") + "-" + f.name))
    shutil.copy(Path(sp.check_output(["go","env","GOROOT"], text=True).strip()) / "LICENSE", folder / "Go.txt")
    for pattern in ["*-LICENSE.txt", "fonts/*-LICENSE.txt"]:
        for f in (ROOT / "web/static").glob(pattern):
            shutil.copy(f, folder)
    for name in ["svelte", "@sveltejs/kit", "esm-env", "clsx", "devalue"]:
        for f in (ROOT / "web/node_modules" / name).glob("LICENSE*"):
            if f.is_file():
                shutil.copy(f, folder / (name.replace("/", "-") + ".txt"))
    shutil.copy(META / "dependencies.json", folder)


def bundle(cache, stage):
    runtime = stage / "runtime"
    licenses = stage / "licenses"
    media = runtime / "media"
    sampler = runtime / "sampler"
    media.mkdir(parents=True)
    sampler.mkdir()
    notices(licenses)
    shutil.copy(META / "takt.ico", runtime)
    manual = META / "README.md"
    shutil.copy(manual if manual.is_file() else ROOT / "README.md", stage)
    shutil.copy(ROOT / "CHANGELOG.md", stage)
    shutil.copy(cache / "TorrServer-windows-amd64.exe", runtime / "TorrServer.exe")
    shutil.copy(cache / "libtorrent-license.txt", licenses)
    shutil.copy(ROOT / "scripts/peer-sampler", sampler)
    for name in SOURCES:
        path = cache / name
        if name.startswith("mpv-") and name.endswith(".7z"):
            run("bsdtar", "-xf", path, "-C", media, "mpv.exe", "d3dcompiler_43.dll")
        elif name.endswith((".zip", ".whl")):
            with zipfile.ZipFile(path) as src:
                if name.startswith(("Jackett.", "python-", "libtorrent-")):
                    src.extractall(runtime if name.startswith("Jackett.") else sampler)
                elif name.startswith("VulkanRT-"):
                    # mpv imports the loader even on the Direct3D path.
                    prefix = path.stem + "/"
                    (media / "vulkan-1.dll").write_bytes(src.read(prefix + "x64/vulkan-1.dll"))
                    (licenses / "VulkanRT.txt").write_bytes(src.read(prefix + "VulkanRT-License.txt"))
                elif name.startswith("msvc_"):
                    for entry in src.namelist():
                        if entry.endswith(".data/data/msvcp140.dll"):
                            (sampler / "msvcp140.dll").write_bytes(src.read(entry))
                        if entry.endswith("/licenses/LICENSE"):
                            (licenses / "msvc.txt").write_bytes(src.read(entry))
                elif name == "ffmpeg-win64.zip":
                    for entry in src.namelist():
                        if "/bin/" in entry and entry.endswith((".exe", ".dll")) and not entry.endswith("ffplay.exe"):
                            (media / Path(entry).name).write_bytes(src.read(entry))
                        if entry.endswith("/LICENSE.txt"):
                            (licenses / "ffmpeg.txt").write_bytes(src.read(entry))
        elif name.endswith("-src.tar.gz"):
            with tarfile.open(path) as src:
                for entry in src:
                    if entry.name.partition("/")[2] in ("LICENSE", "Copyright", "LICENSE.GPL", "LICENSE.LGPL"):
                        (licenses / (name.split("-")[0]+"-"+Path(entry.name).name)).write_bytes(src.extractfile(entry).read())
    for name in ["Jackett/JackettConsole.exe","media/mpv.exe","media/ffmpeg.exe","media/ffprobe.exe",
                 "sampler/msvcp140.dll","sampler/python.exe","media/vulkan-1.dll"]:
        if not (runtime / name).is_file():
            raise FileNotFoundError(name)


def archive(files, out, level):
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED, compresslevel=level) as z:
        for path, name in files:
            z.write(path, name)
    checksum=sha(out)+"  "+out.name
    print(checksum,flush=True)
    out.with_suffix(".zip.sha256").write_text(checksum+"\n", encoding="ascii")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--out",type=Path, default=ROOT / "dist")
    parser.add_argument("--cache",type=Path, default=ROOT / "artifacts")
    parser.add_argument("--built-web",action="store_true")
    parser.add_argument("--sign-key", type=Path, help="Local Ed25519 release key")
    args = parser.parse_args()
    cache,out=args.cache.resolve(),args.out.resolve()
    out.mkdir(parents=True,exist_ok=True)
    key = args.sign_key.resolve() if args.sign_key else None
    os.chdir(ROOT)
    if key:
        public = sp.check_output(["openssl", "pkey", "-in", key, "-pubout"])
        if public.strip() != (META / "update.pub").read_bytes().strip():
            raise ValueError("Update key does not match the pinned public key")
    if not args.built_web:
        for cmd in [["ci","--no-audit","--no-fund"],["run","check"],["run","build"]]:
            run("npm", *cmd, cwd="web")
    acquire(cache)
    with tempfile.TemporaryDirectory(dir=out) as temp:
        stage = Path(temp) / "TAKT"
        stage.mkdir()
        build(stage)
        bundle(cache,stage)
        files=[(f,f.relative_to(temp).as_posix()) for f in sorted(stage.rglob("*")) if f.is_file()]
        archive(files, out/"TAKT-Windows-x64.zip", 5)
        package = out / "TAKT-Windows-x64.zip"
        signature = package.with_suffix(".zip.sig")
        signature.unlink(missing_ok=True)
        if key:
            tag = (META / "version.txt").read_text().strip()
            message = Path(temp) / "manifest"
            message.write_bytes(f"{package.name}\n{tag}\n{sha(package)}\n".encode("ascii"))
            run("openssl", "pkeyutl", "-sign", "-rawin", "-inkey", key,
                "-in", message, "-out", signature)
    sources=[(cache/name, name) for name in SOURCES if name.endswith(".tar.gz")]
    sources.append((META/"dependencies.json","dependencies.json"))
    archive(sources, out/"Third-party-sources.zip", 0)


if __name__=="__main__":
    main()

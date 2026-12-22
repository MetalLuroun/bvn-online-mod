"""Build the Windows plugin ZIP and an offline-source, single-file Linux installer.

Source inputs are explicit. No directory walk can pick up a local game,
server.txt, private keys, a runtime, a debug client or the user's save.
"""
import argparse
from datetime import datetime, timezone
import hashlib
import os
from pathlib import Path
import subprocess
import zipfile
import zlib
from check_release import check, public_bytes, swf_code

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "out"
VERSION = "0.5.0"
RELEASE_DATE = datetime(2026, 12, 22, tzinfo=timezone.utc)
CLIENT = "BVN-Online-3.8.8.zip"
INSTALLER = "BVN-Server-Setup.sh"
SERVER_INPUTS = (
    "index.mjs", "rooms.mjs", "health.mjs", "package-lock.json",
    "turnserver.conf.in", "systemd/bvn-turn.service", "systemd/bvn-signal.service",
)
WINDOWS = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0", WINE_COMPAT="1",
               BVN_RELEASE_DATE=RELEASE_DATE.date().isoformat())
HOME = "https://github.com/MetalLuroun/bvn-online-mod"


def installer():
    # A readable text bundle, including the exact dependency lock. Extraction is
    # local and only runs on install, never during a check or help request.
    template = (ROOT / "server/setup.sh").read_text(encoding="utf-8")
    template = template.replace("sudo bash setup.sh", "sudo bash " + INSTALLER)
    inputs = {name: (ROOT / "server" / name).read_text(encoding="utf-8") for name in SERVER_INPUTS}
    source_id = hashlib.sha256("".join(inputs.values()).encode()).hexdigest()[:16]
    lines = [
        '  here=/var/cache/bvn-online/source-' + source_id,
        '  install -d -m 0700 /var/cache/bvn-online "$here" "$here/systemd"',
    ]
    for name, text in inputs.items():
        stop = "BVN_SOURCE_END_" + source_id
        if stop in text or not text.endswith("\n"):
            raise ValueError("Invalid embedded server file " + name)
        lines.extend(['  cat >"$here/' + name + '" <<\'' + stop + "'", text[:-1], stop])
    mark = "  # RELEASE_FILES"
    if template.count(mark) != 1:
        raise ValueError("Missing installer marker")
    attribution = f"# BVN Online Mod v{VERSION}, GPL-3.0-or-later\n# {HOME}/tree/v{VERSION}\n"
    template = template.replace("set -Eeuo pipefail", attribution + "set -Eeuo pipefail", 1)
    return template.replace(mark, "\n".join(lines)).encode()


def notices():
    def go(*args):
        return subprocess.check_output(["go", *args], cwd=ROOT / "bridge", env=WINDOWS, text=True).strip()
    go_root = Path(go("env", "GOROOT"))
    go_license = next(p for p in (go_root / "LICENSE", go_root.parent / "LICENSE") if p.is_file())
    contents = [go("version"), go_license.read_text(encoding="utf-8")]
    lines = go("list", "-deps", "-f", "{{with .Module}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}", ".")
    for item in sorted(set(lines.splitlines())):
        if not item:
            continue
        name, version, folder = item.split("|")
        if name == "dvn.local/bridge":
            continue
        licenses = sorted(p for p in Path(folder).iterdir() if p.is_file() and
                          p.name.lower().startswith(("license", "copying", "notice")))
        if not version or not licenses:
            raise ValueError("Check third-party notices for " + name)
        contents.append(name + " " + version)
        contents.extend(p.read_text(encoding="utf-8") for p in licenses)
    return "\n\n".join(contents).encode()


def put(z, name, data, executable=False):
    if name.endswith(".swf"):
        body = swf_code(data, int(RELEASE_DATE.timestamp()) * 1000)
        data = b"CWS" + data[3:8] + zlib.compress(body, level=9)
    member = zipfile.ZipInfo(name, RELEASE_DATE.timetuple()[:6])
    member.create_system = 3
    member.external_attr = (0o100755 if executable else 0o100644) << 16
    z.writestr(member, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)


def client(dest):
    # No user-configurable wildcard paths. In particular, a personal invite
    # cannot accidentally be included in a new public release.
    sources = {
        "assets/plugin/BvnOnline.swf": OUT / "BvnOnline.swf",
        "BVN-Online/MenuAddon.swf": OUT / "MenuAddon.swf",
        "BVN-Online/dvn-net.exe": OUT / "dvn-net.exe",
        "BVN-Online/Start-CrossOver.command": ROOT / "crossover/Start-CrossOver.command",
        "BVN-Online/crossover/application.xml": ROOT / "crossover/application.xml",
        "BVN-Online/crossover/CrossOverHost.swf": OUT / "CrossOverHost.swf",
        "BVN-Online/LICENSE.txt": ROOT / "LICENSE",
    }
    with zipfile.ZipFile(dest, "w") as z:
        for name, src in sources.items():
            if src.is_symlink() or not src.is_file():
                raise ValueError("Missing regular file " + name)
            put(z, name, src.read_bytes(), name.endswith((".command", ".exe")))
        info = (ROOT / "tools/quickstart.txt").read_text(encoding="utf-8")
        put(z, "BVN-Online/README.txt", info.replace("\n", "\r\n").encode("utf-8-sig"))
        put(z, "BVN-Online/THIRD-PARTY.txt", notices())


def main():
    args = argparse.ArgumentParser()
    args.add_argument("--server-only", action="store_true")
    args.add_argument("--dest", type=Path, default=OUT / "release")
    options = args.parse_args()
    dest = options.dest.resolve()
    dest.mkdir(parents=True, exist_ok=True)
    files = [dest / INSTALLER]
    bundle = installer()
    public_bytes(INSTALLER, bundle)
    files[0].write_bytes(bundle)
    files[0].chmod(0o755)
    subprocess.run(["bash", "-n", files[0]], check=True)
    if options.server_only:
        print(files[0])
        return
    subprocess.run(["sh", "build.sh"], cwd=ROOT, env=WINDOWS, check=True)
    files.append(dest / CLIENT)
    client(files[-1])
    check(files[-1])
    sums = "".join(f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in files)
    (dest / "SHA256SUMS.txt").write_text(sums, encoding="ascii")
    print(sums, end="")


if __name__ == "__main__":
    main()

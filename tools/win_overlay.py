"""Go 1.26 build overlay. Leave GOROOT untouched on the developer's machine."""
import json
import pathlib
import re
import subprocess

out = pathlib.Path(__file__).resolve().parents[1] / "out"
out.mkdir(exist_ok=True)
root = pathlib.Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
source = root / "src/net/fd_windows.go"
target = out / "fd_windows.go"

# Some Wine versions lack one of the optional ICMP reporting controls.
# Keep Winsock defaults only on WSAEOPNOTSUPP. Preserve every other error.
text = source.read_text(encoding="utf-8")
pattern = r"(syscall\.WSAIoctl\(fd\.pfd\.Sysfd, (?:syscall\.SIO_UDP_CONNRESET|windows\.SIO_UDP_NETRESET), [^\n]+\n\s*if err != nil)( \{)"
updated, count = re.subn(pattern, r"\1 && err != syscall.Errno(10045)\2", text)
if count != 2:
    raise SystemExit("Unexpected net/fd_windows.go. Use the Go 1.26 SDK or build without the optional Wine overlay.")
target.write_text("// BVN Online Mod: tolerate unsupported UDP reporting options on Wine.\n" + updated, encoding="utf-8")
(out / "wine.json").write_text(json.dumps({"Replace": {str(source): str(target)}}), encoding="utf-8")

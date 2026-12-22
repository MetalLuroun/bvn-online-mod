"""Fail closed on extra ZIP members, embedded game media, invites or local paths."""
import re
import struct
import sys
import zipfile
import zlib
from pathlib import Path


MEMBERS = {
    "assets/plugin/BvnOnline.swf",
    "BVN-Online/MenuAddon.swf",
    "BVN-Online/dvn-net.exe",
    "BVN-Online/Start-CrossOver.command",
    "BVN-Online/crossover/application.xml",
    "BVN-Online/crossover/CrossOverHost.swf",
    "BVN-Online/README.txt",
    "BVN-Online/LICENSE.txt",
    "BVN-Online/THIRD-PARTY.txt",
}
# End, ShowFrame, background colour, product metadata, frame label, script
# limits, file attributes, SymbolClass, metadata and DoABC bytecode only.
CODE_TAGS = {0, 1, 9, 41, 43, 65, 69, 76, 77, 82}
BEARER = re.compile(rb"(?i)https?://[^/\s\x00]{1,254}/[a-f0-9]{36}/|-----BEGIN [A-Z ]*PRIVATE KEY-----")


def swf_code(data, release_ms=None):
    if len(data) < 10 or data[:3] not in (b"FWS", b"CWS"):
        raise ValueError("Unknown SWF format")
    body = data[8:]
    if data[:3] == b"CWS":
        stream = zlib.decompressobj()
        body = stream.decompress(body, 2 << 20)
        if not stream.eof or stream.unused_data:
            raise ValueError("Invalid or oversized compressed SWF")
    if len(body) + 8 != struct.unpack_from("<I", data, 4)[0]:
        raise ValueError("Invalid SWF length")
    pos = (5 + 4 * (body[0] >> 3) + 7) // 8 + 4
    script = False
    while pos + 2 <= len(body):
        record, = struct.unpack_from("<H", body, pos)
        pos += 2
        tag, size = record >> 6, record & 63
        if size == 63:
            size, = struct.unpack_from("<I", body, pos)
            pos += 4
        if tag not in CODE_TAGS:
            raise ValueError("Unexpected resource tag %d in code-only SWF" % tag)
        if tag == 41 and release_ms is not None:
            # ProductInfo ends with a UI64 compile timestamp. Leave all
            # metadata preceding the time, tag lengths and bytecode intact.
            if size != 26:
                raise ValueError("Unknown Flex ProductInfo format")
            body = body[:pos+18] + struct.pack("<Q", release_ms) + body[pos+26:]
        pos += size
        script |= tag == 82
        if tag == 0:
            if script and not size and pos == len(body):
                return body
            break
    raise ValueError("Malformed or empty SWF")


def public_bytes(name, data):
    if name.endswith(".swf"):
        data = swf_code(data)
    repo = str(Path(__file__).resolve().parents[1]).encode() + b"/"
    if BEARER.search(data) or b"/Users/" in data or repo in data:
        raise ValueError("Check for an embedded credential or build path in " + name)


def check(path):
    with zipfile.ZipFile(path) as z:
        names = z.namelist()
        if len(names) != len(MEMBERS) or set(names) != MEMBERS:
            raise ValueError("Unexpected package contents. Never publish a configured client.")
        for entry in z.infolist():
            if entry.external_attr >> 28 != 8:
                raise ValueError("Expected regular file " + entry.filename)
            contents = z.read(entry)
            if entry.filename.endswith(".exe") and contents[:2] != b"MZ":
                raise ValueError("Expected a Windows executable")
            public_bytes(entry.filename, contents)


if __name__ == "__main__":
    check(sys.argv[1])
    print("Public plugin ZIP verified.")

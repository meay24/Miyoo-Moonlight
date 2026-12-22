#!/usr/bin/env python3
# Two jobs for the button-layer build:
#
#   package.py check FILE...        refuse anything that is not a 32-bit ARM hard-float ELF
#   package.py release --version V --out DIR
#                                   zip the app (moonlight/) as an SD-card overlay:
#                                   unzip, copy App/ onto /mnt/SDCARD
#
# Standard library only.  SPDX-License-Identifier: GPL-3.0-or-later
import argparse
import os
import shutil
import struct
import sys
import zipfile

LAYERS = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REPO = os.path.dirname(LAYERS)
FIXED_TIME = (2026, 12, 17, 0, 0, 0)   # same zip bytes for the same inputs
APPS = ["moonlight"]
SKIP_NAMES = {"__pycache__", ".git", ".DS_Store"}

# what the two files we build must be: path -> ELF type (2 = executable, 3 = shared object)
BUILT = {
    "moonlight/lib/libmlayers.so": 3,
    "moonlight/bin/moonlight-ui": 2,
}


def check_arm_elf(path, want_type=None):
    """Exits unless the file is a 32-bit little-endian ARM EABI5 ELF
    (of the given type, if one is given)."""
    with open(path, "rb") as f:
        h = f.read(52)
    if len(h) < 52 or h[:4] != b"\x7fELF":
        sys.exit(f"{path}: not an ELF file")
    if h[4] != 1 or h[5] != 1:
        sys.exit(f"{path}: not 32-bit little-endian")
    e_type, e_machine = struct.unpack_from("<HH", h, 16)
    e_flags = struct.unpack_from("<I", h, 36)[0]
    if e_machine != 40:
        sys.exit(f"{path}: not ARM (e_machine={e_machine})")
    if want_type is not None and e_type != want_type:
        sys.exit(f"{path}: wrong ELF type {e_type}, wanted {want_type}")
    if (e_flags >> 24) != 5:
        sys.exit(f"{path}: not EABI5")


def release(version, out):
    for rel, typ in BUILT.items():
        p = os.path.join(REPO, rel)
        if not os.path.exists(p):
            sys.exit(f"missing {rel}; run `make install-binaries` first")
        check_arm_elf(p, typ)

    name = f"moonlight-app-miyoo-{version}"
    os.makedirs(out, exist_ok=True)
    zpath = os.path.join(os.path.abspath(out), name + ".zip")
    if os.path.exists(zpath):
        os.remove(zpath)

    entries = []   # (archive name, file)
    for app in APPS:
        for base, dirs, files in os.walk(os.path.join(REPO, app)):
            dirs[:] = sorted(d for d in dirs if d not in SKIP_NAMES)
            for f in sorted(files):
                if f in SKIP_NAMES:
                    continue
                full = os.path.join(base, f)
                entries.append((os.path.join(name, "App", os.path.relpath(full, REPO)), full))
    for f, src in (("README.md", os.path.join(REPO, "README.md")), ("LICENSE", os.path.join(LAYERS, "LICENSE"))):
        entries.append((os.path.join(name, f), src))
    for base, dirs, files in os.walk(os.path.join(LAYERS, "docs")):
        dirs.sort()
        for f in sorted(files):
            full = os.path.join(base, f)
            entries.append((os.path.join(name, "docs", os.path.relpath(full, os.path.join(LAYERS, "docs"))), full))

    with zipfile.ZipFile(zpath, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for arc, full in entries:
            info = zipfile.ZipInfo(arc.replace(os.sep, "/"), FIXED_TIME)
            is_exec = arc.endswith(".sh") or f"{os.sep}bin{os.sep}" in arc
            info.external_attr = (0o100755 if is_exec else 0o100644) << 16
            with open(full, "rb") as fh:
                z.writestr(info, fh.read(), zipfile.ZIP_DEFLATED, 9)
    print(zpath, os.path.getsize(zpath), "bytes")


def main():
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="cmd", required=True)
    c = sub.add_parser("check")
    c.add_argument("files", nargs="+")
    r = sub.add_parser("release")
    r.add_argument("--version", required=True)
    r.add_argument("--out", required=True)
    a = ap.parse_args()
    if a.cmd == "check":
        for f in a.files:
            check_arm_elf(f)
            print("ok", f)
    else:
        release(a.version, a.out)


if __name__ == "__main__":
    main()

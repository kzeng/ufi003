#!/usr/bin/env python3
"""List, verify or obtain one reviewed third-party input. Never flash a device."""
import argparse
import csv
import hashlib
import os
from pathlib import Path, PurePosixPath
import sys
import tempfile
import urllib.parse
import urllib.request

BASE = Path(__file__).resolve().parent
HOSTS = {"github.com", "raw.githubusercontent.com", "api.github.com",
         "codeload.github.com", "dl.google.com"}


def link(url):
    parsed = urllib.parse.urlsplit(url)
    if parsed.scheme != "https" or parsed.netloc not in HOSTS:
        raise ValueError("Unrecognized source")
    if parsed.netloc == "github.com" and "/blob/" in parsed.path:
        return "https://raw.githubusercontent.com" + parsed.path.replace("/blob/", "/", 1)
    return url


def destination(row):
    path = PurePosixPath(row["file"])
    dest = (BASE / path).resolve()
    if BASE not in dest.parents or path.parts[0] not in {"Windows", "Docs", "Debian-13.1-14", "Firehose"}:
        raise ValueError("Invalid material path")
    return dest


def verify(path, row):
    if path.stat().st_size != int(row["bytes"]):
        raise ValueError("Unexpected size: " + row["file"])
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    if h.hexdigest() != row["sha256"]:
        raise ValueError("Unexpected SHA256: " + row["file"])


def get(row):
    path = destination(row)
    if path.exists():
        verify(path, row)
        return
    path.parent.mkdir(parents=True, exist_ok=True)
    req = urllib.request.Request(link(row["upstream"]), headers={"User-Agent": "UFI003-materials/1"})
    with tempfile.TemporaryDirectory(dir=path.parent) as tmp:
        partial = Path(tmp) / "download"
        with urllib.request.urlopen(req, timeout=45) as response, partial.open("xb") as f:
            if urllib.parse.urlsplit(response.geturl()).scheme != "https":
                raise ValueError("HTTPS required")
            remaining = int(row["bytes"])
            for chunk in iter(lambda: response.read(1024 * 1024), b""):
                remaining -= len(chunk)
                if remaining < 0:
                    raise ValueError("Remote size changed")
                f.write(chunk)
        verify(partial, row)
        # Hard link creation fails if a file appeared while downloading.
        os.link(partial, path)


def main():
    with (BASE / "SOURCES.tsv").open(encoding="utf-8-sig", newline="") as f:
        rows = list(csv.DictReader(f, delimiter="\t"))
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--check", action="store_true", help="Check all listed files locally")
    group.add_argument("--get", metavar="FILE", help="Obtain just this exact manifest path and check its SHA-256")
    group.add_argument("--list", action="store_true", help="List files without downloading")
    args = parser.parse_args()
    if args.get:
        entries = [row for row in rows if row["file"] == args.get]
        if len(entries) != 1:
            parser.error("Choose one exact path from --list")
        get(entries[0])
        print("Verified", args.get)
        return 0
    failures = 0
    for row in rows:
        path = destination(row)
        if not args.check:
            print(row["file"], row["bytes"], link(row["upstream"]))
            continue
        try:
            verify(path, row)
            print("OK", row["file"])
        except (OSError, ValueError) as e:
            failures += 1
            print("CHECK", row["file"], e, file=sys.stderr)
    return int(failures > 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError) as e:
        print(e, file=sys.stderr)
        sys.exit(1)

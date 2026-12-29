#!/usr/bin/env python3
"""Local deployment client. Everything except a compiler is in the offline kit."""
import argparse
import hashlib
import io
import os
from pathlib import Path
import subprocess
import sys
import tarfile

HERE = Path(__file__).resolve().parent
ACTIONS = ("install", "status", "password", "led-test", "pause", "resume", "remove")
TARGET = "user@192.168.5.1"
FILES = ("ufi003-portal", "ufi003-portal.service", "manage.sh")


def bundle():
    # Use a fixed member set. Do not send local keys, config or unrelated files.
    raw = io.BytesIO()
    with tarfile.open(fileobj=raw, mode="w") as tar:
        checks = ""
        for name in FILES:
            src = HERE / name
            if name == "ufi003-portal" and not src.is_file():
                src = HERE / "dist" / name
            data = src.read_bytes()
            if name == "ufi003-portal":
                if data[:6] != b"\x7fELF\x02\x01" or data[18:20] != b"\xb7\x00":
                    raise ValueError("Binary is not Linux ARM64.")
            elif b"\r" in data:
                raise ValueError("Use LF line endings for " + name)
            checks += hashlib.sha256(data).hexdigest() + "  " + name + "\n"
            entry = tarfile.TarInfo(name)
            entry.mode = 0o600
            entry.size = len(data)
            tar.addfile(entry, io.BytesIO(data))
        entry = tarfile.TarInfo("SHA256SUMS")
        entry.size = len(checks)
        tar.addfile(entry, io.BytesIO(checks.encode("ascii")))
    return raw.getvalue()


def main():
    parser = argparse.ArgumentParser(description="UFI003 · 安装与维护手机配网服务")
    parser.add_argument("action", choices=ACTIONS + ("check",))
    args = parser.parse_args()
    root = HERE if (HERE / "known_hosts").is_file() else HERE.parent / "UFI003-WiFi"
    if args.action in ("install", "check"):
        data = bundle()
        print("ARM64 安装内容已打包，字节数", len(data), flush=True)
        if args.action == "check":
            return 0
    if not (root / "known_hosts").is_file():
        parser.error("缺少已核对的 known_hosts。请先按手册完成 USB 主机绑定。")
    if args.action in ("install", "remove"):
        print("此操作会切换板子的 wlan0 网络并影响当前热点。请保持 USB 数据连接。")
        if input("继续请输入 YES  ") != "YES":
            return 1
    null = "NUL" if os.name == "nt" else "/dev/null"
    flags = ["ssh", "-F", null, "-oUserKnownHostsFile=./known_hosts",
             "-oGlobalKnownHostsFile=" + null, "-oHostKeyAlgorithms=ssh-ed25519",
             "-oStrictHostKeyChecking=yes", "-oUpdateHostKeys=no", "-oIdentityAgent=none",
             "-oPreferredAuthentications=password", "-oClearAllForwardings=yes",
             "-oConnectTimeout=8", "-oNumberOfPasswordPrompts=2"]
    print("SSH 提示时输入板上 Debian 的 user 登录密码。", flush=True)
    if args.action == "install":
        # Stream binary data over stdin. The SSH client reads the login from the console.
        script = """sudo -n /bin/bash -c 'set -euo pipefail
umask 077
work=$(mktemp -d /run/ufi-install.XXXXXXXX)
cd "$work"
cleanup() { rm -f ufi003-portal ufi003-portal.service SHA256SUMS manage.sh
cd /run
rmdir "$work" || true
}
trap cleanup EXIT
tar -xf -
sha256sum -c SHA256SUMS
bash -n manage.sh
bash manage.sh install'"""
        return subprocess.run(flags + ["-T", TARGET, script], cwd=root, input=data).returncode
    return subprocess.run(flags + ["-tt", TARGET,
        "sudo -n /usr/local/sbin/ufi003-manage " + args.action], cwd=root).returncode


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyboardInterrupt, EOFError) as error:
        print("未完成操作。", error, file=sys.stderr)
        sys.exit(1)

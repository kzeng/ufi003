#!/usr/bin/env python3
"""Ubuntu terminal launcher for the UFI003 Debian board (standard library only)."""
import argparse
import base64
import hashlib
import json
from pathlib import Path
import shlex
import shutil
import socket
import subprocess
import sys

BASE = Path(__file__).resolve().parent
HOST = "192.168.5.1"
LOGIN = "user@" + HOST
KEY = BASE / "known_hosts"
WIFI = BASE / "wifi.sh"

INFO = """set -e
hostname
uname -srmo
free -h
df -h / /boot
ip -br -4 addr
ip -4 route show default
nmcli -f DEVICE,TYPE,STATE,CONNECTION device status
systemctl --failed --no-pager
"""


def check_key(path):
    rows = [s.split() for s in path.read_text(encoding="ascii").splitlines()
            if s.strip() and not s.lstrip().startswith("#")]
    if len(rows) != 1 or len(rows[0]) < 3 or rows[0][:2] != [HOST, "ssh-ed25519"]:
        raise ValueError("known_hosts 应只包含本板 USB 地址的 ED25519 主机公钥。")
    blob = base64.b64decode(rows[0][2], validate=True)
    if len(blob) != 51 or not blob.startswith(b"\0\0\0\x0bssh-ed25519\0\0\0\x20"):
        raise ValueError("ED25519 公钥格式错误。")
    digest = hashlib.sha256(blob).digest()
    return "SHA256:" + base64.b64encode(digest).decode().rstrip("=")


def ssh_args(pair=False):
    opts = [
        "ConnectTimeout=8", "ConnectionAttempts=1", "NumberOfPasswordPrompts=2",
        "UserKnownHostsFile=./known_hosts", "GlobalKnownHostsFile=/dev/null",
        "HostKeyAlgorithms=ssh-ed25519", "HashKnownHosts=no", "UpdateHostKeys=no",
        "StrictHostKeyChecking=" + ("ask" if pair else "yes"),
        "ForwardAgent=no", "ClearAllForwardings=yes", "IdentityAgent=none",
        "PreferredAuthentications=password", "PermitLocalCommand=no",
    ]
    return ["ssh", "-F", "/dev/null", "-tt", *["-o" + arg for arg in opts], LOGIN]


def remote_wifi(payload):
    # Only the public script travels in the command. Keep stdin attached to the PTY.
    data = base64.b64encode(payload).decode("ascii")
    command = ("set -eo pipefail\n"
               "code=$(printf %s " + data + " | base64 -d)\n"
               'bash -n -c "$code"\n'
               'exec /bin/bash -c "$code"')
    return "sudo -n /bin/bash -c " + shlex.quote(command)


def local_check():
    for name, package in (("ssh", "openssh-client"), ("bash", "bash"), ("ip", "iproute2")):
        if not shutil.which(name):
            raise ValueError(f"缺少 {name}，请安装 {package}。")
    payload = WIFI.read_bytes()
    if not payload or b"\0" in payload or b"\r" in payload:
        raise ValueError("wifi.sh 内容异常，请使用原版 LF 换行的文件。")
    payload.decode("utf-8")
    subprocess.run(["bash", "-n", str(WIFI)], check=True)
    subprocess.run(["ssh", "-G", *ssh_args()[1:]], cwd=BASE,
                   stdout=subprocess.DEVNULL, check=True)
    if KEY.exists():
        print("已绑定主机指纹", check_key(KEY))
    else:
        print("尚未绑定。请从可信的原工具目录复制 known_hosts，或用 --pair 核对指纹。")
    print("本机依赖、Bash 语法和 SSH 选项检查通过。")
    return payload


def usb_route(rows):
    if not rows:
        raise ValueError("未找到路由，请检查 USB 连接。")
    route = rows[0]
    source = route.get("prefsrc", "")
    dev = route.get("dev", "")
    if (not dev or dev == "lo" or route.get("gateway") or source == HOST
            or not source.startswith("192.168.5.")):
        raise ValueError("没有到板子的直连路由，请检查 USB 有线网络、DHCP 和网段冲突。")
    return dev, source


def diagnose():
    result = subprocess.run(["ip", "-j", "-4", "route", "get", HOST],
                            text=True, capture_output=True)
    if result.returncode:
        raise ValueError("找不到 192.168.5.1 的路由。请正常插入板子并等待 USB 网卡获取 IPv4。")
    dev, address = usb_route(json.loads(result.stdout))
    print(f"直连接口 {dev}    本机 {address}    目标 {HOST}")
    device = (Path("/sys/class/net") / dev / "device").resolve()
    for parent in (device, *device.parents):
        if (parent / "idVendor").is_file() and (parent / "idProduct").is_file():
            ids = ":".join((parent / key).read_text().strip() for key in ("idVendor", "idProduct"))
            print("USB 设备", ids)
            if ids.lower() != "1d6b:0104":
                print("提示：设备标识与原板记录不同，请核对 USB 网卡。")
            break
    else:
        print("未确认 USB 总线归属，请核对接口是否为板子的 USB 网卡。")
    with socket.create_connection((HOST, 22), timeout=5):
        print("TCP 22 可达。此检查不会登录或更改网络。")


def run(action):
    payload = local_check()
    if action == "check":
        return 0
    if action == "usb":
        diagnose()
        return 0
    if not sys.stdin.isatty():
        raise ValueError("请在交互式终端中启动工具。")
    if action == "pair":
        if KEY.exists():
            raise ValueError("已有绑定，拒绝覆盖。使用 --check 查看本机保存的指纹。")
        diagnose()
        print("只在 SSH 显示的指纹与可信记录一致时输入 yes。不确定时请退出。")
    elif not KEY.exists():
        raise ValueError("缺少主机公钥，已停止连接。")
    args = ssh_args(pair=action == "pair")
    if action == "wifi":
        args.append(remote_wifi(payload))
    elif action == "info":
        args.append("/bin/bash -c " + shlex.quote(INFO))
    elif action == "pair":
        args.append("hostname")
    print("请在 SSH 提示处输入 Debian 的 user 密码。", flush=True)
    result = subprocess.run(args, cwd=BASE)
    if result.returncode == 255:
        print("SSH 未成功。请检查 USB、密码和主机密钥。可运行 --usb 诊断。", file=sys.stderr)
    elif result.returncode:
        print("板端命令未正常结束，请查看上方提示。", file=sys.stderr)
    if action == "pair" and result.returncode == 0:
        print("本机已保存主机指纹", check_key(KEY))
    return result.returncode


def main():
    parser = argparse.ArgumentParser(description="UFI003 工具箱 · Ubuntu 22.04 · 默认打开 WiFi 菜单")
    group = parser.add_mutually_exclusive_group()
    for name, help_text in [
        ("wifi", "家庭 WiFi、联网检查和热点恢复"),
        ("usb", "检查 USB 路由及 SSH 端口，不登录"),
        ("info", "查看板子的内核、内存、磁盘和网络"),
        ("ssh", "进入板子的 SSH 终端"),
        ("check", "离线检查工具和本机保存的公钥"),
        ("pair", "仅首次使用，人工核对并保存主机公钥"),
    ]:
        group.add_argument("--" + name, dest="mode", action="store_const", const=name, help=help_text)
    try:
        return run(parser.parse_args().mode or "wifi")
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        print("操作停止。", exc, file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        print("\n操作已中断。若热点未恢复，请通过 USB 重新运行并选 3。", file=sys.stderr)
        return 130


if __name__ == "__main__":
    sys.exit(main())

"""Open the local-only panel, bound to a pinned board over SSH."""
import os
from pathlib import Path
import subprocess
import sys

here = Path(__file__).resolve().parent
root = here if (here / "known_hosts").is_file() else here.parent / "UFI003-WiFi"
if not (root / "known_hosts").is_file():
    sys.exit("请先用 UFI003-WiFi 工具核对 SSH 主机公钥。")
null = "NUL" if os.name == "nt" else "/dev/null"
cmd = ["ssh", "-F", null, "-oUserKnownHostsFile=./known_hosts",
       "-oGlobalKnownHostsFile=" + null, "-oHostKeyAlgorithms=ssh-ed25519",
       "-oStrictHostKeyChecking=yes", "-oUpdateHostKeys=no", "-oIdentityAgent=none",
       "-oPreferredAuthentications=password", "-oExitOnForwardFailure=yes",
       "-oConnectTimeout=8", "-L", "127.0.0.1:18081:127.0.0.1:18081",
       "-tt", "user@192.168.5.1",
       "systemctl is-active --quiet ufi003-panel || exit 1; "
       "echo 'http://localhost:18081/   Ctrl+C to stop'; "
       "echo 'Private panel key (do not share):'; "
       "sudo -n cat /etc/ufi003-panel/admin.key && exec sleep infinity"]
print("输入板子 user 的 SSH 密码后，打开 http://localhost:18081/ 。")
print("下方将显示管理密钥，请勿共享屏幕或截图。使用期间保持此窗口打开。",flush=True)
try:
    sys.exit(subprocess.run(cmd,cwd=root).returncode)
except KeyboardInterrupt:
    pass

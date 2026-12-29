"""Offline tests. No real login, network request or privilege change."""
import base64
from contextlib import redirect_stdout
import io
from pathlib import Path
import shlex
import tempfile
import unittest
from unittest.mock import patch

import ufi003 as u


class ToolboxTests(unittest.TestCase):
    def test_payload_round_trip(self):
        script = u.WIFI.read_bytes()
        self.assertNotIn(b"\r", script)
        args = shlex.split(u.remote_wifi(script))
        self.assertEqual(args[:4], ["sudo", "-n", "/bin/bash", "-c"])
        self.assertEqual(len(args), 5)
        data = args[4].split("printf %s ")[1].split(" |")[0]
        self.assertEqual(base64.b64decode(data, validate=True), script)
        self.assertIn('bash -n -c "$code"', args[4])

    def test_direct_usb(self):
        self.assertEqual(u.usb_route([{"dev": "enx123", "prefsrc": "192.168.5.21"}]),
                         ("enx123", "192.168.5.21"))

    def test_indirect_and_local_routes(self):
        for rows in ([], [{"dev": "lo", "prefsrc": u.HOST}],
                     [{"dev": "en1", "prefsrc": "192.168.5.42", "gateway": "192.168.5.2"}],
                     [{"dev": "wlan0", "prefsrc": "192.168.1.9"}]):
            with self.assertRaises(ValueError):
                u.usb_route(rows)

    def test_reject_other_host_or_duplicate(self):
        with tempfile.TemporaryDirectory() as tmp:
            key = Path(tmp) / "known_hosts"
            blob = base64.b64encode(b"\0\0\0\x0bssh-ed25519\0\0\0\x20" + bytes(range(32))).decode()
            row = f"{u.HOST} ssh-ed25519 {blob}\n"
            key.write_text(row)
            self.assertTrue(u.check_key(key).startswith("SHA256:"))
            for bad in ("", row + row, row.replace(u.HOST, "192.168.5.2"), row[:-4]):
                key.write_text(bad)
                with self.assertRaises(ValueError):
                    u.check_key(key)

    def test_only_explicit_pair_can_prompt(self):
        self.assertIn("-oStrictHostKeyChecking=yes", u.ssh_args())
        self.assertIn("-oStrictHostKeyChecking=ask", u.ssh_args(pair=True))
        self.assertIn("-oUserKnownHostsFile=./known_hosts", u.ssh_args())

    def test_launch_modes(self):
        with patch.object(u, "local_check", return_value=b"true"), \
             patch.object(u, "KEY") as key, patch.object(u.sys.stdin, "isatty", return_value=True), \
             patch.object(u.subprocess, "run") as call, redirect_stdout(io.StringIO()):
            key.exists.return_value = True
            call.return_value.returncode = 0
            self.assertEqual(u.run("check"), 0)
            call.assert_not_called()
            with self.assertRaises(ValueError):
                u.run("pair")
            call.assert_not_called()
            for name in ("info", "wifi", "ssh"):
                self.assertEqual(u.run(name), 0)
                cmd = call.call_args.args[0]
                self.assertEqual(cmd[:len(u.ssh_args())], u.ssh_args())
                if name == "ssh":
                    self.assertEqual(cmd[-1], u.LOGIN)
                if name == "wifi":
                    self.assertEqual(cmd[-1], u.remote_wifi(b"true"))
                if name == "info":
                    self.assertIn("free -h", cmd[-1])
                    self.assertNotIn("sudo", cmd[-1])
            key.exists.return_value = False
            call.reset_mock()
            with self.assertRaises(ValueError):
                u.run("wifi")
            call.assert_not_called()


if __name__ == "__main__":
    unittest.main()

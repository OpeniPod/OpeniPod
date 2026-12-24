#!/usr/bin/env python3
"""Exercise the dedicated session in a temporary home without a live user bus."""
import importlib.util
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location("profile", Path(__file__).with_name("phosh-player.py"))
profile = importlib.util.module_from_spec(spec)
spec.loader.exec_module(profile)


class DedicatedSession(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.home = Path(tmp.name)
        self.root = self.home / ".local/share/openipod-panel"
        self.units = self.home / ".config/systemd/user"
        self.service = self.units / "openipod-panel.service"
        self.dropin = self.units / "mobi.phosh.Shell.service.d/90-openipod-panel.conf"
        self.values = {"mobi.phosh.shell.plugins quick-settings": "['custom']"}
        self.original = self.values.copy()
        self.lock = "true"
        self.custom = ""
        self.fail_key = None
        self.builds = 0
        self.commands = []
        for mock in (patch.object(profile, "run", self.run_command),
                     patch.object(profile, "build", self.build),
                     patch.object(os, "access", return_value=True)):
            mock.start()
            self.addCleanup(mock.stop)

    def build(self, stage):
        self.builds += 1
        (stage / "shade").mkdir()
        for name in [profile.MODULE, *profile.SHADE]:
            (stage / name).write_text("fixture")

    def run_command(self, cmd, *args):
        self.commands.append((cmd, *args))
        if cmd == "systemctl":
            self.assertEqual(args[0], "--user")
            self.assertIn(args[1], ("cat", "daemon-reload"))
            return self.custom
        if cmd == "gsettings":
            key = " ".join(args[1:3])
            if args[0] == "writable":
                return "true"
            if key not in profile.SETTINGS:
                return self.lock
            if args[0] == "set":
                if self.fail_key == key:
                    raise RuntimeError("write rejected")
                self.values[key] = args[3]
            return self.values.get(key, "false" if "percentage" in key else "['initial']")
        self.assertEqual(cmd, "dconf")
        key = next(k for k in profile.SETTINGS if profile.key_path(k) == args[1])
        if args[0] == "write":
            self.values[key] = args[2]
        if args[0] == "reset":
            self.values.pop(key, None)
        return self.values.get(key, "")

    def configure(self, action):
        return profile.configure(self.home, action)

    def test_ownership_and_round_trip(self):
        self.configure("check")
        self.assertFalse(self.root.exists())
        self.assertFalse(self.units.exists())
        self.assertEqual(self.values, self.original)
        self.configure("install")
        self.configure("install")
        self.assertEqual(self.builds, 2)
        self.assertEqual(self.values, profile.SETTINGS)
        self.assertIn("Wants=openipod-panel.service", self.dropin.read_text())
        self.assertIn("GTK3_MODULES=%h/", self.dropin.read_text())
        self.assertIn("G_RESOURCE_OVERLAYS=/mobi/phosh/ui=", self.dropin.read_text())
        self.assertIn("Restart=always", self.service.read_text())
        self.assertIn("openipod-phosh-launch.sh", self.service.read_text())
        self.configure("remove")
        self.configure("remove")
        self.assertEqual(self.values, self.original)
        self.assertFalse(self.service.exists() or self.dropin.exists() or self.root.exists())

    def test_remove_profile_from_before_audio_override(self):
        self.configure("install")
        manifest = self.root / "install.json"
        saved = json.loads(manifest.read_text())
        audio = "shade/audio-settings.ui"
        del saved["hashes"][audio]
        manifest.write_text(json.dumps(saved))
        with self.assertRaisesRegex(RuntimeError, "unexpected files"):
            self.configure("remove")
        (self.root / audio).unlink()
        self.configure("remove")
        self.assertFalse(self.root.exists())

    def test_preserve_manual_edits(self):
        self.configure("install")
        self.service.write_text("custom unit")
        with self.assertRaises(RuntimeError):
            self.configure("remove")
        self.assertEqual(self.service.read_text(), "custom unit")
        self.service.write_text(profile.UNITS[profile.PLAYER])
        key = "mobi.phosh.shell.plugins quick-settings"
        self.values[key] = "['later']"
        self.configure("remove")
        self.assertEqual(self.values, {key: "['later']"})

    def test_conflicts_and_symlinks(self):
        self.custom = "Environment=LD_PRELOAD=/old-profile.so"
        with self.assertRaises(RuntimeError):
            self.configure("install")
        self.custom = ""
        self.lock = "false"
        with self.assertRaises(RuntimeError):
            self.configure("install")
        self.lock = "true"
        path = self.home / ".config/autostart/other.desktop"
        path.parent.mkdir(parents=True)
        path.write_text("Exec=/usr/bin/openipod")
        with self.assertRaises(RuntimeError):
            self.configure("install")
        path.unlink()
        self.units.mkdir(parents=True)
        self.service.symlink_to(self.home / "missing")
        with self.assertRaises(RuntimeError):
            self.configure("install")
        self.assertTrue(self.service.is_symlink())
        self.assertEqual(self.values, self.original)
        self.assertFalse(self.root.exists())

    def test_failed_install_restores_previous_values_and_defaults(self):
        self.fail_key = "mobi.phosh.shell.plugins status-icons"
        with self.assertRaisesRegex(RuntimeError, "write rejected"):
            self.configure("install")
        self.assertEqual(self.values, self.original)
        self.assertFalse(self.service.exists() or self.dropin.exists() or self.root.exists())

    def test_system_session_keeps_authentication(self):
        unit = (Path(__file__).resolve().parents[1] /
                "deploy/nura/openipod-system-phosh.conf").read_text()
        self.assertIn("ExecStart=\nExecStart=/usr/bin/phosh-session\n", unit)
        self.assertNotIn("--unlocked", unit)
        self.assertNotIn("--no-lockscreen", unit)


if __name__ == "__main__":
    unittest.main(verbosity=2)

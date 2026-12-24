#!/usr/bin/env python3
"""Install or remove the dedicated OpeniPod user session on Nura Phosh."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
SHELL = "mobi.phosh.Shell.service"
PLAYER = "openipod-panel.service"
MODULE = "openipod-phosh-panel.so"
SHADE = ["shade/" + f + ".ui" for f in ("quick-settings", "power-menu", "settings", "top-panel", "audio-settings")]
# Values use the normal form printed by gsettings get.
SETTINGS = {
    "org.gnome.desktop.interface show-battery-percentage": "true",
    "org.gnome.desktop.wm.keybindings panel-run-dialog": "@as []",
    "mobi.phosh.shell.plugins quick-settings": "@as []",
    "mobi.phosh.shell.plugins lock-screen": "@as []",
    "mobi.phosh.shell.plugins status-icons": "@as []",
}

UNITS = {
    PLAYER: """[Unit]
Description=OpeniPod in the dedicated Phosh session
PartOf=mobi.phosh.Shell.service
After=mobi.phosh.Shell.service
StartLimitIntervalSec=30
StartLimitBurst=5

[Service]
ExecStart=/usr/libexec/openipod/openipod-phosh-launch.sh
Restart=always
RestartSec=2
""",
    SHELL + ".d/90-openipod-panel.conf": """[Unit]
Wants=openipod-panel.service

[Service]
Environment=GTK3_MODULES=%h/.local/share/openipod-panel/openipod-phosh-panel.so
Environment=G_RESOURCE_OVERLAYS=/mobi/phosh/ui=%h/.local/share/openipod-panel/shade
""",
}


def run(*args):
    return subprocess.check_output(args, text=True).strip()


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def key_path(key):
    return "/" + key.replace(".", "/").replace(" ", "/")


def build(stage):
    require(run("phosh-session", "--version") == "0.59.0",
            "tested with Phosh 0.59.0 only, refusing a different shell version")
    source = HERE / "phosh-panel.c"
    if not source.is_file():
        source = HERE.parent / "deploy/nura/phosh-panel.c"
    flags = shlex.split(run("pkg-config", "--cflags", "--libs", "gio-2.0", "gmodule-2.0"))
    run("cc", "-std=c11", "-O2", "-fPIC", "-shared", source, "-o", stage / MODULE, *flags)
    run(sys.executable, HERE / "build-phosh-shade.py", "--library",
        "/usr/lib/libphosh-0.45.so.0", "--output", stage / "shade")


def check_paths(home, paths):
    for path in paths:
        while path != home:
            require(home in path.parents, f"path outside the home directory: {path}")
            require(not path.is_symlink(), f"refusing symlink: {path}")
            path = path.parent


def preflight(home):
    for path in ("/usr/bin/openipod", "/usr/libexec/openipod/openipod-phosh-launch.sh"):
        require(os.access(path, os.X_OK), f"install the OpeniPod package first: {path}")
    for directory in (home / ".config/autostart", Path("/etc/xdg/autostart")):
        for entry in directory.glob("*.desktop"):
            if "openipod" in entry.name.lower() or "openipod" in entry.read_text().lower():
                raise RuntimeError(f"resolve existing autostart first: {entry}")
    unit = run("systemctl", "--user", "cat", SHELL)
    require(not any(k in unit for k in ("G_RESOURCE_OVERLAYS=", "GTK3_MODULES=",
                "LD_PRELOAD=", "--unlocked", PLAYER)), "existing Phosh customization detected")
    for schema, key in (("mobi.phosh.shell.lockscreen", "require-unlock"),
                        ("org.gnome.desktop.screensaver", "lock-enabled")):
        require(run("gsettings", "get", schema, key) == "true", f"enable {schema} {key} first")
    previous = {}
    for key in SETTINGS:
        require(run("gsettings", "writable", *key.split()) == "true", f"locked setting: {key}")
        previous[key] = run("dconf", "read", key_path(key))
    return previous


def restore(previous):
    for key, value in previous.items():
        # Leave later user edits alone. An empty dconf read means inherited.
        if run("gsettings", "get", *key.split()) != SETTINGS[key]:
            continue
        if value:
            run("dconf", "write", key_path(key), value)
        else:
            run("dconf", "reset", key_path(key))


def configure(home, action):
    target = home / ".local/share/openipod-panel"
    units = {home / ".config/systemd/user" / name: body for name, body in UNITS.items()}
    files = [MODULE, *SHADE]
    manifest = target / "install.json"
    check_paths(home, [manifest, *units, *(target / f for f in files)])
    if manifest.is_file():
        saved = json.loads(manifest.read_text())
        require(set(saved["previous"]) == set(SETTINGS) and saved["version"] == 1,
                "unrecognized backup, inspect before continuing")
        # Older profiles left the audio menu entirely to Phosh.
        if set(saved["hashes"]) == set(files) - {"shade/audio-settings.ui"}:
            files.remove("shade/audio-settings.ui")
        for path, body in units.items():
            require((not path.exists() and action == "remove") or path.read_text() == body,
                    f"unit changed: {path}")
        for name in files:
            require(digest(target / name) == saved["hashes"][name], f"installed file changed: {name}")
        require(set(target.rglob("*")) == {manifest, target / "shade", *(target / f for f in files)},
                f"unexpected files in {target}")
        if action == "remove":
            restore(saved["previous"])
            for path in reversed(units):
                path.unlink(missing_ok=True)
            run("systemctl", "--user", "daemon-reload")
            for name in files:
                (target / name).unlink()
            (target / "shade").rmdir()
            manifest.unlink()
            target.rmdir()
            return "Removed. Reboot to restore the previous Phosh session."
        return "Already installed. Remove before rebuilding the Phosh profile."

    for path in [target, *units]:
        require(not path.exists(), f"refusing existing path: {path}")
    if action == "remove":
        return "Already removed."
    previous = preflight(home)
    target.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=target.parent) as temp:
        stage = Path(temp)
        build(stage)
        backup = {"version": 1, "previous": previous,
                  "hashes": {name: digest(stage / name) for name in files}}
        (stage / manifest.name).write_text(json.dumps(backup))
        if action == "check":
            return "Ready. No changes applied to Phosh."
        stage.rename(target)
    created = []
    changed = {}
    try:
        for path, body in units.items():
            path.parent.mkdir(parents=True, exist_ok=True)
            with path.open("x") as stream:
                created.append(path)
                stream.write(body)
        for key, value in SETTINGS.items():
            if run("gsettings", "get", *key.split()) != value:
                changed[key] = previous[key]
                run("gsettings", "set", *key.split(), value)
                require(run("gsettings", "get", *key.split()) == value, f"setting failed: {key}")
        run("systemctl", "--user", "daemon-reload")
    except (Exception, KeyboardInterrupt):
        for path in reversed(created):
            path.unlink(missing_ok=True)
        restore(changed)
        run("systemctl", "--user", "daemon-reload")
        shutil.rmtree(target)
        raise
    return "Installed for the next Phosh session. Check recovery access before rebooting."


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("check", "install", "remove"))
    action = parser.parse_args().action
    home = Path.home()
    require(os.geteuid() != 0 and home.is_absolute() and home != Path("/"),
            "run as the regular Phosh user")
    require(Path(os.environ.get("XDG_CONFIG_HOME") or home / ".config") == home / ".config",
            "this profile requires the default ~/.config location")
    require(not any(c in str(home) for c in ":=\n"), "unsupported home directory for GLib overlays")
    print(configure(home, action))


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, ValueError, OSError, KeyError, subprocess.CalledProcessError) as exc:
        sys.exit(f"phosh-player: {exc}")

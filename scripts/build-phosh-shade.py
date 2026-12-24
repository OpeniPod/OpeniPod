#!/usr/bin/env python3
"""Build a restricted Phosh shade from the installed GTK resources."""

from __future__ import annotations

import argparse
import subprocess
import sys
import xml.etree.ElementTree as ET
from pathlib import Path
from typing import Iterable


RESOURCE_ROOT = "/mobi/phosh/ui/"
RESOURCE_NAMES = ("top-panel.ui", "settings.ui", "audio-settings.ui", "quick-settings.ui", "power-menu.ui")
QUICK_SETTING_NAMES = {
    "wwaninfo",
    "wifiinfo",
    "btinfo",
    "batteryinfo",
    "rotateinfo",
    "feedbackinfo",
    "torchinfo",
    "dockedinfo",
    "vpninfo",
}
POWER_MENU_BUTTONS = {
    "btn_poweroff": "power-menu.poweroff",
    "btn_suspend": "power-menu.suspend",
    "btn_lock": "power-menu.screen-lock",
    "btn_screenshot": "power-menu.screenshot",
    "btn_emergency_call": "power-menu.emergency-call",
}


class ResourceError(Exception):
    """An input resource is missing or does not match the supported layout."""


def _fail(resource: str, message: str) -> ResourceError:
    return ResourceError(f"{resource}: {message}")


def _parse(resource: str, contents: bytes) -> ET.Element:
    try:
        root = ET.fromstring(contents)
    except ET.ParseError as exc:
        raise _fail(resource, f"invalid XML: {exc}") from exc
    if root.tag != "interface":
        raise _fail(resource, "expected a GTK <interface> root")
    return root


def _template(root: ET.Element, resource: str, class_name: str) -> ET.Element:
    templates = [node for node in root.findall("template") if node.get("class") == class_name]
    if len(templates) != 1 or len(root.findall("template")) != 1:
        raise _fail(resource, f"expected one {class_name} template")
    return templates[0]


def _objects_by_id(root: ET.Element, resource: str) -> dict[str, ET.Element]:
    found: dict[str, ET.Element] = {}
    for node in root.iter("object"):
        object_id = node.get("id")
        if object_id is None:
            continue
        if object_id in found:
            raise _fail(resource, f"duplicate object id {object_id!r}")
        found[object_id] = node
    return found


def _required_object(
    objects: dict[str, ET.Element], resource: str, object_id: str, class_name: str
) -> ET.Element:
    node = objects.get(object_id)
    if node is None or node.get("class") != class_name:
        raise _fail(resource, f"expected object {object_id!r} of class {class_name}")
    return node


def _properties(obj: ET.Element) -> dict[str, ET.Element]:
    return {prop.get("name", ""): prop for prop in obj.findall("property")}


def _property(obj: ET.Element, resource: str, name: str) -> ET.Element:
    matches = [prop for prop in obj.findall("property") if prop.get("name") == name]
    if len(matches) != 1:
        raise _fail(resource, f"expected one {name!r} property on {obj.get('id')!r}")
    return matches[0]


def _set_literal_property(obj: ET.Element, resource: str, name: str, value: str) -> None:
    prop = _property(obj, resource, name)
    if any(key.startswith("bind-") for key in prop.attrib):
        raise _fail(resource, f"unexpected binding on {name!r} property")
    prop.attrib.clear()
    prop.set("name", name)
    prop.text = value


def _remove_object(root: ET.Element, resource: str, object_id: str) -> None:
    """Remove the GTK child wrapper that owns an object, including its packing."""
    parents = {child: parent for parent in root.iter() for child in parent}
    node = _objects_by_id(root, resource).get(object_id)
    if node is None:
        raise _fail(resource, f"missing object {object_id!r}")
    current = node
    while current in parents and current.tag != "child":
        current = parents[current]
    if current.tag != "child" or current not in parents:
        raise _fail(resource, f"object {object_id!r} is not inside a GTK child")
    parents[current].remove(current)


def _direct_objects(parent: ET.Element) -> list[ET.Element]:
    return [child.find("object") for child in parent.findall("child") if child.find("object") is not None]


def _prop_text(obj: ET.Element, name: str) -> str | None:
    prop = _properties(obj).get(name)
    return prop.text.strip() if prop is not None and prop.text else None


def transform_top_panel(root: ET.Element) -> None:
    resource = "top-panel.ui"
    _template(root, resource, "PhoshTopPanel")
    objects = _objects_by_id(root, resource)
    network = _required_object(objects, resource, "box_network", "GtkBox")
    language = _required_object(objects, resource, "lbl_lang", "GtkLabel")
    menu = _required_object(objects, resource, "menu_system", "GtkPopoverMenu")
    settings_gear = _required_object(objects, resource, "launch_settings_revealer", "GtkRevealer")

    menu_box = menu.find("./child/object")
    if menu_box is None or menu_box.get("class") != "GtkBox":
        raise _fail(resource, "menu_system must contain a GtkBox")
    menu_children = menu_box.findall("child")
    actions: list[str] = []
    for child in menu_children:
        button = child.find("object")
        if button is None or button.get("class") != "GtkButton":
            raise _fail(resource, "system menu entries must be GtkButtons")
        action = _prop_text(button, "action-name")
        if action is None:
            raise _fail(resource, "system menu button is missing action-name")
        actions.append(action)
    expected_actions = {"panel.poweroff", "panel.restart", "panel.suspend", "panel.logout"}
    if len(actions) != len(expected_actions) or set(actions) != expected_actions:
        raise _fail(resource, "unsupported system menu actions")
    for child, action in zip(menu_children, actions):
        if action != "panel.poweroff":
            menu_box.remove(child)

    gear_children = settings_gear.findall("child")
    if len(gear_children) != 1:
        raise _fail(resource, "launch_settings_revealer must contain one settings button")
    gear = gear_children[0].find("object")
    if (
        gear is None
        or gear.get("class") != "GtkButton"
        or _prop_text(gear, "name") != "settings-gear"
        or _prop_text(gear, "action-name") != "panel.launch-mobile-panel"
    ):
        raise _fail(resource, "unsupported settings gear")
    settings_gear.remove(gear_children[0])

    _set_literal_property(network, resource, "visible", "0")
    _set_literal_property(language, resource, "visible", "0")


def transform_settings(root: ET.Element) -> None:
    resource = "settings.ui"
    _template(root, resource, "PhoshSettings")
    bottom = _required_object(_objects_by_id(root, resource), resource, "box_bottom_half", "GtkBox")
    visible = _property(bottom, resource, "visible")
    expected_binding = {
        "bind-source": "PhoshSettings",
        "bind-property": "on-lockscreen",
        "bind-flags": "sync-create|invert-boolean",
    }
    if visible.attrib != {"name": "visible", **expected_binding}:
        raise _fail(resource, "box_bottom_half has an unsupported visibility binding")
    visible.attrib.clear()
    visible.set("name", "visible")
    visible.text = "0"


def transform_audio_settings(root: ET.Element) -> None:
    resource = "audio-settings.ui"
    template = _template(root, resource, "PhoshAudioSettings")
    details = template.find(".//object[@class='GtkRevealer']/child/object[@class='GtkBox']")
    if details is None:
        raise _fail(resource, "missing audio details")
    children = details.findall("child")
    widgets = _direct_objects(details)
    if len(children) != 4 or len(widgets) != 4:
        raise _fail(resource, "unsupported audio details layout")
    outputs, inputs, separator, button = widgets
    if (
        outputs.get("id") != "box_audio_output_devices"
        or inputs.get("id") != "box_audio_input_devices"
        or separator.get("class") != "GtkSeparator"
        or button.get("class") != "GtkButton"
        or _prop_text(button, "action-name") != "panel.launch-mobile-panel"
        or _prop_text(button, "action-target") != '("sound", [<"">])'
    ):
        raise _fail(resource, "unsupported sound settings shortcut")
    for child in children[2:]:
        details.remove(child)


def _require_exact_direct_content(
    obj: ET.Element,
    resource: str,
    properties: set[str],
    signals: set[str],
) -> None:
    actual_properties = {prop.get("name", "") for prop in obj.findall("property")}
    actual_signals = {signal.get("name", "") for signal in obj.findall("signal")}
    if actual_properties != properties or actual_signals != signals:
        raise _fail(resource, f"unsupported PhoshQuickSetting { _prop_text(obj, 'status-icon')!r}")
    if len(obj) != len(properties) + len(signals):
        raise _fail(resource, "unexpected child in PhoshQuickSetting")


def _remove_properties(obj: ET.Element, names: Iterable[str]) -> None:
    removed = set(names)
    for prop in list(obj.findall("property")):
        if prop.get("name") in removed:
            obj.remove(prop)


def transform_quick_settings(root: ET.Element) -> None:
    resource = "quick-settings.ui"
    _template(root, resource, "PhoshQuickSettings")
    objects = _objects_by_id(root, resource)
    box = _required_object(objects, resource, "box", "PhoshQuickSettingsBox")
    settings = [
        child.find("object")
        for child in box.findall("child")
        if child.find("object") is not None
    ]
    if any(setting.get("class") != "PhoshQuickSetting" for setting in settings):
        raise _fail(resource, "quick settings box contains an unsupported child")
    names = [_prop_text(setting, "status-icon") for setting in settings]
    if len(names) != len(QUICK_SETTING_NAMES) or set(names) != QUICK_SETTING_NAMES:
        raise _fail(resource, "unsupported quick setting set")

    allowed = {
        "wifiinfo": ({"visible", "sensitive", "status-icon", "long-press-action-name", "long-press-action-target"}, {"clicked"}),
        "batteryinfo": ({"visible", "sensitive", "status-icon", "long-press-action-name", "long-press-action-target"}, {"clicked"}),
        "rotateinfo": ({"visible", "sensitive", "status-icon"}, {"clicked", "long-pressed"}),
        "torchinfo": ({"visible", "status-icon", "long-press-action-name", "long-press-action-target"}, {"clicked"}),
    }
    for setting, name in zip(settings, names):
        assert name is not None
        if name not in allowed:
            box.remove(next(child for child in box.findall("child") if child.find("object") is setting))
            continue
        prop_names, signal_names = allowed[name]
        if name == "wifiinfo":
            # The stock details page links to unrestricted system settings.
            _remove_properties(setting, {"status-page"})
        _require_exact_direct_content(setting, resource, prop_names, signal_names)
        if name in {"wifiinfo", "batteryinfo", "torchinfo"}:
            _remove_properties(setting, {"long-press-action-name", "long-press-action-target"})
        if name == "batteryinfo":
            for signal in list(setting.findall("signal")):
                setting.remove(signal)


def transform_power_menu(root: ET.Element) -> None:
    resource = "power-menu.ui"
    _template(root, resource, "PhoshPowerMenu")
    objects = _objects_by_id(root, resource)
    for object_id, action in POWER_MENU_BUTTONS.items():
        button = _required_object(objects, resource, object_id, "GtkButton")
        if _prop_text(button, "action-name") != action:
            raise _fail(resource, f"unexpected action for {object_id}")
    for object_id in ("btn_suspend", "btn_screenshot", "btn_emergency_call"):
        _remove_object(root, resource, object_id)


TRANSFORMERS = {
    "top-panel.ui": transform_top_panel,
    "settings.ui": transform_settings,
    "audio-settings.ui": transform_audio_settings,
    "quick-settings.ui": transform_quick_settings,
    "power-menu.ui": transform_power_menu,
}


def build_overrides(resources: dict[str, bytes]) -> dict[str, bytes]:
    """Transform supported GTK resource documents in memory."""
    outputs: dict[str, bytes] = {}
    for name in RESOURCE_NAMES:
        if name not in resources:
            raise _fail(name, "resource was not extracted")
        root = _parse(name, resources[name])
        TRANSFORMERS[name](root)
        ET.indent(root, space="  ")
        outputs[name] = ET.tostring(root, encoding="utf-8", xml_declaration=True)
    return outputs


def extract_resources(library: Path) -> dict[str, bytes]:
    if not library.is_file():
        raise ResourceError(f"library does not exist or is not a regular file: {library}")
    extracted: dict[str, bytes] = {}
    for name in RESOURCE_NAMES:
        resource = f"{RESOURCE_ROOT}{name}"
        try:
            result = subprocess.run(
                ["gresource", "extract", str(library), resource],
                check=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
            )
        except FileNotFoundError as exc:
            raise ResourceError("gresource was not found; install GLib tools") from exc
        except subprocess.CalledProcessError as exc:
            detail = exc.stderr.decode("utf-8", "replace").strip()
            raise ResourceError(f"cannot extract {resource}: {detail or 'gresource failed'}") from exc
        extracted[name] = result.stdout
    return extracted


def check_output_directory(output: Path) -> None:
    if output.is_symlink():
        raise ResourceError(f"refusing symlink output directory: {output}")
    if output.exists():
        if not output.is_dir():
            raise ResourceError(f"output path is not a directory: {output}")
        if any(output.iterdir()):
            raise ResourceError(f"output directory is not empty: {output}")


def write_overrides(output: Path, documents: dict[str, bytes]) -> None:
    check_output_directory(output)
    output.mkdir(parents=True, exist_ok=True)
    for name in RESOURCE_NAMES:
        try:
            with (output / name).open("xb") as stream:
                stream.write(documents[name])
        except FileExistsError as exc:
            raise ResourceError(f"output file already exists: {output / name}") from exc


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--library", type=Path, required=True, help="installed libphosh shared library")
    parser.add_argument("--output", type=Path, required=True, help="new or empty directory for the generated .ui files")
    args = parser.parse_args(argv)
    try:
        check_output_directory(args.output)
        documents = build_overrides(extract_resources(args.library))
        write_overrides(args.output, documents)
    except (OSError, ResourceError) as exc:
        print(f"build-phosh-shade.py: {exc}", file=sys.stderr)
        return 1
    print(f"Wrote {len(RESOURCE_NAMES)} Phosh shade resources to {args.output}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

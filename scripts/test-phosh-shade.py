#!/usr/bin/env python3
"""Focused tests for build-phosh-shade.py; uses only Python's stdlib."""

from __future__ import annotations

import contextlib
import importlib.util
import io
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path
from unittest import mock


SCRIPT = Path(__file__).with_name("build-phosh-shade.py")
sys.dont_write_bytecode = True
SPEC = importlib.util.spec_from_file_location("build_phosh_shade", SCRIPT)
assert SPEC is not None and SPEC.loader is not None
builder = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(builder)


def _quick_setting(name: str, properties: str = "", signals: str = "") -> str:
    return (
        '<child><object class="PhoshQuickSetting">'
        f'<property name="status-icon">{name}</property>{properties}{signals}'
        "</object></child>"
    )


SOURCES = {
    "top-panel.ui": b"""<interface>
      <object class="GtkPopoverMenu" id="menu_system"><child><object class="GtkBox">
        <child><object class="GtkButton"><property name="action-name">panel.poweroff</property></object></child>
        <child><object class="GtkButton"><property name="action-name">panel.restart</property></object></child>
        <child><object class="GtkButton"><property name="action-name">panel.suspend</property></object></child>
        <child><object class="GtkButton"><property name="action-name">panel.logout</property></object></child>
      </object></child></object>
      <template class="PhoshTopPanel" parent="PhoshDragSurface">
        <child><object class="GtkBox" id="box_network"><property name="visible">1</property></object></child>
        <child><object class="GtkLabel" id="lbl_lang"><property name="visible">1</property></object></child>
        <child><object class="GtkButton" id="btn_lock"><property name="visible" bind-source="PhoshTopPanel" bind-property="on-lockscreen" bind-flags="sync-create|invert-boolean"/><property name="action-name">panel.lockscreen</property></object></child>
        <child><object class="GtkRevealer" id="launch_settings_revealer"><child><object class="GtkButton"><property name="name">settings-gear</property><property name="action-name">panel.launch-mobile-panel</property></object></child></object></child>
      </template></interface>""",
    "settings.ui": b"""<interface><template class="PhoshSettings" parent="GtkBin">
      <child><object class="GtkBox" id="box_sliders">
        <child><object class="PhoshBrightnessSettings" id="brightness_settings"/></child>
        <child><object class="PhoshAudioSettings" id="audio_settings"><property name="visible">1</property></object></child>
      </object></child>
      <child><object class="GtkBox" id="box_bottom_half">
        <property name="visible" bind-source="PhoshSettings" bind-property="on-lockscreen" bind-flags="sync-create|invert-boolean"/>
      </object></child>
    </template></interface>""",
    "audio-settings.ui": b"""<interface><template class="PhoshAudioSettings" parent="GtkBin">
      <child><object class="GtkBox">
        <child><object class="PhoshChannelBar" id="output_vol_bar"/></child>
        <child><object class="GtkToggleButton" id="toggle_audio_details"/></child>
        <child><object class="GtkRevealer">
          <property name="reveal-child" bind-source="toggle_audio_details" bind-property="active"/>
          <child><object class="GtkBox">
            <child><object class="GtkBox" id="box_audio_output_devices">
              <child><object class="GtkListBox" id="listbox_audio_output_devices">
                <signal name="row-activated" handler="on_audio_output_device_row_activated"/>
              </object></child>
            </object></child>
            <child><object class="GtkBox" id="box_audio_input_devices"/></child>
            <child><object class="GtkSeparator"/></child>
            <child><object class="GtkButton">
              <property name="action-name">panel.launch-mobile-panel</property>
              <property name="action-target">("sound", [&lt;""&gt;])</property>
            </object></child>
          </object></child>
        </object></child>
      </object></child>
    </template></interface>""",
    "quick-settings.ui": (
        '<interface><template class="PhoshQuickSettings" parent="GtkBin">'
        '<child><object class="PhoshQuickSettingsBox" id="box">'
        + _quick_setting(
            "wwaninfo",
            '<property name="visible">1</property>',
        )
        + _quick_setting(
            "wifiinfo",
            '<property name="visible" bind-source="wifiinfo" bind-property="present" bind-flags="sync-create"/>'
            '<property name="status-page">wifi_status_page</property>'
            '<property name="sensitive" bind-source="wifiinfo" bind-property="present" bind-flags="sync-create"/>'
            '<property name="long-press-action-name">panel.launch-panel</property>'
            '<property name="long-press-action-target">("wifi", [&lt;""&gt;])</property>',
            '<signal name="clicked" handler="on_wifi_clicked"/>',
        )
        + _quick_setting("btinfo")
        + _quick_setting(
            "batteryinfo",
            '<property name="visible">1</property><property name="sensitive" bind-source="batteryinfo" bind-property="present" bind-flags="sync-create"/>'
            '<property name="long-press-action-name">panel.launch-panel</property><property name="long-press-action-target">("power", [&lt;""&gt;])</property>',
            '<signal name="clicked" handler="on_battery_clicked"/>',
        )
        + _quick_setting(
            "rotateinfo",
            '<property name="visible">1</property><property name="sensitive" bind-source="rotateinfo" bind-property="present" bind-flags="sync-create"/>',
            '<signal name="clicked" handler="on_rotate_clicked"/><signal name="long-pressed" handler="on_rotate_long_pressed"/>',
        )
        + _quick_setting(
            "feedbackinfo",
            '<property name="visible" bind-source="feedbackinfo" bind-property="present" bind-flags="sync-create"/>',
        )
        + _quick_setting(
            "torchinfo",
            '<property name="visible" bind-source="torchinfo" bind-property="present" bind-flags="sync-create"/>'
            '<property name="long-press-action-name">panel.launch-panel</property><property name="long-press-action-target">("power", [&lt;""&gt;])</property>',
            '<signal name="clicked" handler="on_torch_clicked"/>',
        )
        + _quick_setting("dockedinfo")
        + _quick_setting("vpninfo")
        + "</object></child></template></interface>"
    ).encode(),
    "power-menu.ui": b"""<interface><template class="PhoshPowerMenu" parent="PhoshSystemModalDialog">
      <child><object class="GtkGrid">
        <child><object class="GtkStack" id="stack">
          <child><object class="GtkButton" id="btn_poweroff"><property name="action-name">power-menu.poweroff</property></object><packing><property name="name">poweroff</property></packing></child>
          <child><object class="GtkButton" id="btn_suspend"><property name="action-name">power-menu.suspend</property></object><packing><property name="name">suspend</property></packing></child>
        </object></child>
        <child><object class="GtkButton" id="btn_lock"><property name="action-name">power-menu.screen-lock</property></object></child>
        <child><object class="GtkButton" id="btn_screenshot"><property name="action-name">power-menu.screenshot</property></object></child>
        <child><object class="GtkButton" id="btn_emergency_call"><property name="action-name">power-menu.emergency-call</property></object></child>
      </object></child>
    </template></interface>""",
}


class PhoshShadeTests(unittest.TestCase):
    def test_cli_generates_resources_without_phosh_install(self) -> None:
        with tempfile.TemporaryDirectory() as temp_dir:
            base = Path(temp_dir)
            library = base / "placeholder.so"
            library.touch()
            output = base / "generated"
            stdout = io.StringIO()
            with mock.patch.object(builder, "extract_resources", return_value=SOURCES), contextlib.redirect_stdout(stdout):
                result = builder.main(["--library", str(library), "--output", str(output)])
            self.assertEqual(result, 0)
            self.assertIn("Wrote 5", stdout.getvalue())
            self.assertEqual(
                {path.name for path in output.iterdir()},
                set(builder.RESOURCE_NAMES),
            )
            self._assert_restricted_semantics(output)

    def test_unexpected_audio_action_is_rejected(self) -> None:
        audio = SOURCES["audio-settings.ui"]
        for token in (b"sound", b"panel.launch-mobile-panel", b"GtkSeparator"):
            with self.subTest(token=token), self.assertRaises(builder.ResourceError):
                builder.build_overrides({**SOURCES, "audio-settings.ui": audio.replace(token, b"other")})

    def test_missing_library_fails_without_creating_output(self) -> None:
        with tempfile.TemporaryDirectory() as temp_dir:
            base = Path(temp_dir)
            output = base / "generated"
            stderr = io.StringIO()
            with contextlib.redirect_stderr(stderr):
                result = builder.main(
                    ["--library", str(base / "missing.so"), "--output", str(output)]
                )
            self.assertEqual(result, 1)
            self.assertIn("does not exist", stderr.getvalue())
            self.assertFalse(output.exists())

    def test_unsupported_template_fails(self) -> None:
        resources = dict(SOURCES)
        resources["settings.ui"] = b'<interface><template class="OtherSettings"/></interface>'
        with self.assertRaises(builder.ResourceError):
            builder.build_overrides(resources)

    def test_output_must_be_empty_and_not_a_symlink(self) -> None:
        with tempfile.TemporaryDirectory() as temp_dir:
            base = Path(temp_dir)
            nonempty = base / "nonempty"
            nonempty.mkdir()
            (nonempty / "keep").touch()
            with self.assertRaises(builder.ResourceError):
                builder.check_output_directory(nonempty)
            target = base / "target"
            target.mkdir()
            link = base / "link"
            link.symlink_to(target, target_is_directory=True)
            with self.assertRaises(builder.ResourceError):
                builder.check_output_directory(link)

    def _assert_restricted_semantics(self, output: Path) -> None:
        def read(name: str) -> ET.Element:
            return ET.parse(output / name).getroot()

        top = read("top-panel.ui")
        ids = {obj.get("id"): obj for obj in top.iter("object") if obj.get("id")}
        actions = [
            prop.text.strip()
            for button in ids["menu_system"].iter("object")
            if button.get("class") == "GtkButton"
            for prop in button.findall("property")
            if prop.get("name") == "action-name"
        ]
        self.assertEqual(actions, ["panel.poweroff"])
        self.assertEqual(ids["box_network"].find("property").text, "0")
        self.assertEqual(ids["lbl_lang"].find("property").text, "0")
        self.assertEqual(ids["launch_settings_revealer"].findall("child"), [])
        lock_button = ids["btn_lock"]
        lock_visibility = next(
            prop for prop in lock_button.findall("property") if prop.get("name") == "visible"
        )
        self.assertEqual(lock_visibility.get("bind-property"), "on-lockscreen")
        self.assertEqual(
            next(prop.text for prop in lock_button.findall("property") if prop.get("name") == "action-name"),
            "panel.lockscreen",
        )

        settings = read("settings.ui")
        bottom = next(obj for obj in settings.iter("object") if obj.get("id") == "box_bottom_half")
        self.assertEqual(bottom.find("property").text, "0")
        self.assertFalse(bottom.find("property").attrib.get("bind-source"))
        setting_ids = {obj.get("id") for obj in settings.iter("object")}
        self.assertTrue({"brightness_settings", "audio_settings"}.issubset(setting_ids))

        audio = read("audio-settings.ui")
        self.assertIsNone(audio.find(".//object[@class='GtkSeparator']"))
        self.assertIsNone(audio.find(".//property[@name='action-name']"))
        self.assertIsNotNone(audio.find(".//object[@id='output_vol_bar']"))
        self.assertIsNotNone(audio.find(".//object[@id='toggle_audio_details']"))
        self.assertIsNotNone(audio.find(".//property[@bind-source='toggle_audio_details']"))
        self.assertIsNotNone(audio.find(".//object[@id='box_audio_input_devices']"))
        output_list = audio.find(".//object[@id='listbox_audio_output_devices']")
        self.assertEqual(output_list.find("signal[@name='row-activated']").get("handler"),
                         "on_audio_output_device_row_activated")

        quick = read("quick-settings.ui")
        box = next(obj for obj in quick.iter("object") if obj.get("id") == "box")
        controls = [child.find("object") for child in box.findall("child")]
        names = [
            next(prop.text.strip() for prop in obj.findall("property") if prop.get("name") == "status-icon")
            for obj in controls
        ]
        self.assertEqual(names, ["wifiinfo", "batteryinfo", "rotateinfo", "torchinfo"])
        wifi = controls[0]
        self.assertEqual(
            [(signal.get("name"), signal.get("handler")) for signal in wifi.findall("signal")],
            [("clicked", "on_wifi_clicked")],
        )
        self.assertEqual(
            {prop.get("name") for prop in wifi.findall("property")},
            {"visible", "sensitive", "status-icon"},
        )
        self.assertEqual(
            [signal.get("name") for signal in controls[1].findall("signal")], []
        )
        self.assertEqual(
            {signal.get("name") for signal in controls[2].findall("signal")},
            {"clicked", "long-pressed"},
        )
        self.assertEqual(
            [signal.get("name") for signal in controls[3].findall("signal")], ["clicked"]
        )
        for control in controls:
            self.assertNotIn(
                "long-press-action-name",
                {prop.get("name") for prop in control.findall("property")},
            )

        power = read("power-menu.ui")
        power_ids = {obj.get("id") for obj in power.iter("object")}
        self.assertTrue({"btn_poweroff", "btn_lock"}.issubset(power_ids))
        self.assertTrue(
            {"btn_suspend", "btn_screenshot", "btn_emergency_call"}.isdisjoint(power_ids)
        )


if __name__ == "__main__":
    unittest.main(verbosity=2)

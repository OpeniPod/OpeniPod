#!/usr/bin/env python3
"""A Wi-Fi picker for the restricted Phosh session. Phosh prompts for secrets."""
import gi

gi.require_version("Gtk", "4.0")
gi.require_version("NM", "1.0")
from gi.repository import GLib, Gtk, NM


def activate(app):
    if app.get_active_window():
        app.get_active_window().present()
        return

    window = Gtk.ApplicationWindow(application=app, title="Wi-Fi")
    box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
    window.set_child(box)
    back = Gtk.Button(label="Back to OpeniPod")
    back.connect("clicked", lambda *_: window.close())
    box.append(back)
    status = Gtk.Label(wrap=True)
    box.append(status)
    networks = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    box.append(Gtk.ScrolledWindow(child=networks, vexpand=True))
    window.maximize()
    window.present()

    client = NM.Client.new(None)
    device = next((d for d in client.get_devices() if isinstance(d, NM.DeviceWifi)), None)
    if not device:
        status.set_text("Wi-Fi adapter unavailable")
        return

    def refresh(*_):
        while child := networks.get_first_child():
            networks.remove(child)
        if not client.wireless_get_enabled():
            status.set_text("Turn on Wi-Fi in the top panel")
            return
        current = device.get_active_access_point()
        status.set_text("Choose a network")
        seen = set()
        for ap in sorted(device.get_access_points(), key=lambda a: (a != current, -a.get_strength())):
            ssid = ap.get_ssid()
            if not ssid or ssid.get_data() in seen:
                continue
            seen.add(ssid.get_data())
            name = NM.utils_ssid_to_utf8(ssid.get_data())
            if not name:
                continue
            if ap == current:
                name += " · Connected" if device.get_state() == NM.DeviceState.ACTIVATED else " · Connecting"
            elif not ap.get_flags() & getattr(NM, "80211ApFlags").PRIVACY:
                name += " · Open"
            button = Gtk.Button(child=Gtk.Label(label=name, wrap=True), sensitive=ap != current)
            button.connect("clicked", connect, ap)
            networks.append(button)
        if not seen:
            status.set_text("Looking for networks…")

    def connect(button, ap):
        # NetworkManager fills in the new profile and asks the session's
        # secret agent for credentials. Reuse an existing profile on reconnect.
        saved = next((c for c in device.get_available_connections() if ap.connection_valid(c)), None)
        status.set_text("Connecting…")
        if saved:
            client.activate_connection_async(saved, device, ap.get_path(), None, done, client.activate_connection_finish)
        else:
            client.add_and_activate_connection_async(None, device, ap.get_path(), None, done, client.add_and_activate_connection_finish)

    def done(client, result, finish):
        try:
            finish(result)
        except GLib.Error:
            status.set_text("Could not connect. Try again.")

    device.connect("notify::state", refresh)
    device.connect("notify::last-scan", refresh)
    client.connect("notify::wireless-enabled", refresh)
    refresh()
    if client.wireless_get_enabled():
        device.request_scan_async(None, None)


app = Gtk.Application(application_id="org.openipod.Wifi")
app.connect("activate", activate)
app.run()

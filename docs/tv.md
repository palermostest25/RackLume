# Putting RackLume on a TV

Any TV or kiosk browser that can open a web page works. RackLume scales its layout to the screen: 720p, 1080p and 4K all show the same grid. The fonts are readable from about 3 m away on a 50″ TV.

## Pairing (all devices)

1. Open `http://<racklume-host>:8080` on the TV.
2. The TV shows a 6-character code, valid for 15 minutes. The TV needs no keyboard input.
3. On a phone or laptop, go to **Administration → Displays** and enter the code (or tap **Approve** next to it). Then choose a name and a board.

The display keeps a session cookie for 400 days, and the cookie renews while the display is in use. No token ever appears in the URL, so you can bookmark `http://<host>:8080/` safely. To revoke a display, use **Unpair**. It goes straight back to the pairing screen.

On a trusted, isolated LAN you can skip pairing altogether by enabling **Settings → Public read-only view**.

## Remote control

| Key | Action |
|---|---|
| ← → ↑ ↓ | Move the highlight. At the left/right edge: previous/next page, then the previous/next board. |
| OK / Enter | Open the device's detail view. |
| Back / Return / Esc | Close the detail view. |
| Play/Pause | Pause or resume auto-rotation. |
| Channel ± / Page Up/Down | Previous/next page. |

The first arrow press only shows the highlight; it doesn't move it. Auto-rotation pauses for 30 seconds after any key press and while the detail view is open.

From **Administration → Displays** you can also, remotely:

- **identify** a display (it shows its name full-screen),
- go to the previous or next page,
- **reload** it.

If the display is offline, it applies the command when it reconnects.

## Fully Kiosk Browser (recommended for Android TV boxes)

1. Set the **Start URL** to `http://<racklume-host>:8080/`.
2. Enable **Keep screen on**, plus **Autostart on boot** (Device Management).
3. *(Optional)* Turn on **Remote Administration**, set a password, and note the device's IP.
4. In RackLume, go to **Displays → Settings** and enter `http://<tv-ip>:2323` and that password.

The Fully integration only uses allow-listed commands:

- screen on/off,
- bring to front,
- load start URL,
- screenshot.

RackLume confirms each result by reading `deviceInfo` back from the device; it doesn't assume a command worked.

## Other TV browsers

| Platform | Notes |
|---|---|
| Samsung Tizen / LG webOS | The built-in browser works. The D-pad and Back key are supported. Disable the TV's screensaver or "eco" sleep. |
| Google TV / Android TV | Use Fully Kiosk or "TV Bro". The stock Chrome on Android TV is limited. |
| Chromecast (casting a tab) | Works, but it is not interactive. Use a board with auto-rotation. |
| Raspberry Pi / mini PC | Run `chromium --kiosk --noerrdialogs --disable-session-crashed-bubble http://<host>:8080/`. |

## Reliability

- If the live connection drops, the display shows a **"Connection to RackLume lost — showing data from HH:MM"** banner and dims the tiles. It never presents old data as current.
- It reconnects automatically, including after the TV wakes from standby.
- Each device carries its own "updated Ns ago" age. Tiles turn **Stale** after 3 missed polls and **Offline** after 10 minutes. Both thresholds are configurable under *Settings*.

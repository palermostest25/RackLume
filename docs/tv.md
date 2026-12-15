# Putting RackLume on a TV

Any TV or kiosk browser that can open a web page works. RackLume scales its layout to the screen: 720p, 1080p and 4K all show the same grid. The fonts are readable from about 3 m away on a 50″ TV.

## Google TV / Android TV app (recommended)

RackLume ships a small native app for Google TV and Android TV (`android/` in this repo, about 50 KB). It is a full-screen shell around the wall that:

- finds the RackLume server on the TV's network by itself, or takes a typed address;
- lets the TV dim and sleep on its own schedule, and comes back by itself when the TV is woken with the remote or restarts (or keeps the screen on, if you prefer);
- hides the system bars;
- sends **Back** to the page first (close details, drop the highlight); Back on the bare wall opens a menu: reload, change server, come back on wake, keep the screen on, check for updates;
- recovers from network loss and WebView crashes without anyone touching it;
- offers new versions published on your server, and doubles as an optional screensaver.

### Install

1. On the TV, install **Downloader** (by AFTVnews) from the Play Store. Allow it to install unknown apps (Settings → Apps → Security & restrictions).
2. In Downloader, open `http://<racklume-host>:<port>/tv` and install the APK. The page also shows these steps.
3. Open **RackLume** from the Apps row and pick the server. Approve the pairing code under **Administration → Displays**.
4. When asked, allow **Display over other apps**. Android only lets an app come to the front by itself (after boot or wake) with that permission. Some Google TV builds hide the screen; then grant it once over ADB: `adb shell appops set app.racklume.tv SYSTEM_ALERT_WINDOW allow`.

The TV sleeps as its energy settings say (**Settings → System → Energy**). Wake it with the remote (power, or OK on remotes that wake the TV) and the wall is back within a few seconds. For an always-on wall, choose **Keep the screen on** in the app menu instead.

### Build and publish

`android/build.sh` needs only a JDK and the Android SDK (one platform and build-tools; no Gradle). It writes `android/out/racklume-tv.apk` and `release.json`. Copy both into `<data dir>/tv/` (for the compose setup, `./data/racklume/tv/`). The server then serves the APK at `/tv` and the app finds updates at `/api/tv/latest`.

The first build creates a signing key in `~/.config/racklume/` (override with `KEYSTORE`/`KEYSTORE_PASS`). **Back it up:** Android refuses an update signed with a different key, so losing it means uninstalling and reinstalling on every TV. CI builds the APK too and signs it with the `TV_KEYSTORE_B64` / `TV_KEYSTORE_PASS` secrets when they are set.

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
| 1–9 | Jump to board 1–9. |

The first arrow press only shows the highlight; it doesn't move it. Auto-rotation pauses for 30 seconds after any key press and while the detail view is open.

From **Administration → Displays** you can also, remotely:

- **identify** a display (it shows its name full-screen),
- go to the previous or next page,
- **reload** it.

If the display is offline, it applies the command when it reconnects.

## Fully Kiosk Browser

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
| Google TV / Android TV | Use the RackLume app above. Fully Kiosk also works. |
| Chromecast (casting a tab) | Works, but it is not interactive. Use a board with auto-rotation. |
| Raspberry Pi / mini PC | Run `chromium --kiosk --noerrdialogs --disable-session-crashed-bubble http://<host>:8080/`. |

## Reliability

- If the live connection drops, the display shows a **"Connection to RackLume lost — showing data from HH:MM"** banner and dims the tiles. It never presents old data as current.
- It reconnects automatically, including after the TV wakes from standby.
- Each device carries its own "updated Ns ago" age. Tiles turn **Stale** after 3 missed polls and **Offline** after 10 minutes. Both thresholds are configurable under *Settings*.

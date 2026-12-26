# Home Assistant

The RackLume integration shows the combined health of your rack in Home Assistant. It only reads: it cannot change anything in RackLume or switch the cooler.

You need RackLume 0.7.0 or later, Home Assistant 2026.3 or later, and [HACS](https://hacs.xyz).

## Install

1. [Open RackLume in HACS](https://my.home-assistant.io/redirect/hacs_repository/?owner=palermostest25&repository=RackLume&category=integration) and choose **Download**. If the link doesn't work, open HACS → ⋮ → **Custom repositories**, and add `https://github.com/palermostest25/RackLume` as an **Integration**.
2. Restart Home Assistant.
3. Go to **Settings → Devices & services → Add integration → RackLume**, and enter the address you open RackLume at, such as `http://192.168.1.10:8080`.
4. Home Assistant shows a 6-character code. In RackLume, signed in as the administrator, open **Administration → Displays** and choose **Approve** next to that code. Setup then finishes by itself.

If RackLume's public view is on, there is no code to approve.

Without HACS, copy `custom_components/racklume` from this repository into the `custom_components` folder of your Home Assistant configuration, then continue from step 2.

## What you get

One device, named after your RackLume site, with these sensors. They update every 30 seconds.

| Sensor | Value | Attributes |
|---|---|---|
| **Status** | The worst status of any device. A failing source makes it at least `warning`. | Number of devices in each status |
| **Problems** | How many devices have a problem | `problems`: device, status and text of each |
| **Hottest processor** | Highest CPU or GPU temperature | Device and sensor |
| **Air temperature** | Ambient temperature, chosen as on your default board | Device and sensor |
| **Failing sources** | How many RackLume sources don't answer | `failing`: their names |
| **One per device** | That device's status | `reasons`, `kind` |

A status is `ok`, `warning`, `critical`, `stale`, `offline` or `unknown`. Every visible device is included, whatever the boards show. Devices you hide in RackLume are left out.

An old temperature is shown as unknown, not as the current one. If RackLume can't be reached, its sensors become unavailable.

The cooler, UPS details, and CPU, memory and disk use are left out on purpose. Home Assistant gets those better from RackPilot, NUT, Proxmox and TrueNAS directly.

## Good to know

- **Remove access:** delete the integration in Home Assistant, or unpair it in RackLume under **Administration → Displays → Settings**. After unpairing, Home Assistant asks you to pair again.
- **How long pairing lasts:** it renews itself while in use, and ends after 400 days without use.
- **RackLume moved:** use **Reconfigure** on the integration to change the address. The pairing is kept.
- **A device is gone from RackLume:** its sensor becomes unavailable. Reload the integration, then delete the entity.
- **Reporting a problem:** use **Download diagnostics** on the integration. The file leaves out the address and access token, but contains your device names.

## API

The integration reads `GET /api/status`, which any paired display or administrator session can use. The answer has `"schema": "racklume.status/v1"`. Fields may be added to it, but breaking changes get a new schema number.

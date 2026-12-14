# Checkmk alongside RackLume (optional)

RackLume does **not** need Checkmk. RackLume is the wall display: Pulse plus
its own NUT, SNMP, Redfish and HTTP adapters. Checkmk is a full monitoring
system with thousands of checks (systemd units, filesystems, memory, network
interfaces, SNMP devices), alert rules, notifications and history graphs.
They work well side by side: Checkmk to find and alert on problems, RackLume
to show the rack at a glance.

The stack in `deploy/checkmk/compose.yaml` runs the free **Checkmk Community**
edition (formerly "Raw") in its own container, independent of RackLume.

## Start it

```sh
cd deploy/checkmk
docker compose up -d
docker compose logs checkmk | grep -i "password"   # first-run cmkadmin password
```

Open `http://<host>:7657/cmk/` and sign in as `cmkadmin`. The first-run
password stays in the container log, so change it straight away:

```sh
umask 077; openssl rand -base64 21 > cmkadmin-password      # keep this file root-only
docker exec -i -u cmk checkmk cmk-passwd -i cmkadmin < cmkadmin-password
```

## Add a Linux host (Proxmox, Debian, the Docker host)

1. **Install the agent** on the host. The site serves the package that
   matches its version:
   ```sh
   curl -fLo /tmp/cmk-agent.deb http://<checkmk-host>:7657/cmk/check_mk/agents/check-mk-agent_<version>-1_all.deb
   apt install /tmp/cmk-agent.deb && rm /tmp/cmk-agent.deb
   ```
2. **Add the host** in Checkmk: *Setup → Hosts → Add host*, with the host name
   and IP address. Then *Activate changes*.
3. **Register the agent** so it only answers this site, over TLS. Until it is
   registered, the agent serves plain-text data on port 6556 to anyone who
   asks.
   ```sh
   cmk-agent-ctl register --server <checkmk-host>:7658 --site cmk \
     --hostname <name-as-in-checkmk> --user cmkadmin --trust-cert
   ```
   It prompts for the password. `--trust-cert` trusts the site certificate on
   first use, which is fine on a LAN you control. Check the fingerprint it
   prints if you want to be strict.
4. **Discover services:** *Setup → Hosts → (host) → Run service discovery →
   Accept all*, then *Activate changes*.
   From the CLI: `docker exec -u cmk checkmk cmk -II <host> && docker exec -u cmk checkmk cmk -O`.

The Community edition uses **pull mode**: the Checkmk container connects to
each agent on TCP 6556, so that port must be reachable from the Docker host.

## Other devices

- **Switches, PDUs, printers:** add the host with *Monitoring agents →
  Checkmk agent / API integrations: No API integrations, no Checkmk agent*
  and *SNMP: SNMP v2c or v3*, then enter the credentials. Use the same
  read-only SNMP user you gave RackLume.
- **Proxmox VE API** (VMs, backups, replication): *Setup → Agents → VM, cloud,
  container → Proxmox VE*. Use a read-only PVE user, like the one in the
  README, not root.
- **Ping-only devices:** add the host with no agent and no SNMP; Checkmk will
  still check that it is up.

## Upgrade and back up

- **Upgrade:** set `CHECKMK_VERSION` (keep it pinned), then run
  `docker compose pull && docker compose up -d`. The container updates the
  site automatically. Upgrade the agents on the hosts afterwards: the site
  serves the new `.deb`.
- **Back up:** the `sites` volume holds the whole site (config, history,
  certificates).
- **Remove:** run `docker compose down`, then remove the agents from the hosts
  with `apt purge check-mk-agent`.

## Ports

| Port | Purpose |
|---|---|
| 7657 → 5000 | Web UI and REST API (`/cmk/check_mk/api/1.0/`) |
| 7658 → 8000 | Agent receiver, used only when registering agents |
| 6556 (on each host) | Agent; the Checkmk container connects to it |

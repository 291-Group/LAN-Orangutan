# 🦧 LAN Orangutan

**Self-hosted network discovery for homelabbers, with Tailscale support.**

Scan your networks, discover devices, label and track them, all from a clean web UI or CLI. One binary, almost no configuration, running in seconds.

**16 languages built in:** English, Français, Español, Português, Deutsch, Italiano, Polski, Українська, Русский, العربية, हिन्दी, עברית, বাংলা, 中文, 日本語, 한국어

By [291 Group](https://291group.com) · [GitHub](https://github.com/291-Group/LAN-Orangutan) · MIT licensed

<p align="center">
  <img src="https://raw.githubusercontent.com/291-Group/LAN-Orangutan/main/docs/LO1.png" width="48%" />
  <img src="https://raw.githubusercontent.com/291-Group/LAN-Orangutan/main/docs/LO2.png" width="48%" />
</p>

---

## ⚠️ Linux only

This image needs **host networking**, which means it only works on Linux.

Docker Desktop on macOS and Windows runs Linux inside a virtual machine. `network_mode: host` attaches to that VM, not your computer: the dashboard is unreachable, and the VM's gateway answers probes for addresses that do not exist, so a scan *looks* successful while reporting devices that were never there. No setting fixes this.

On macOS and Windows, [download the binary](https://github.com/291-Group/LAN-Orangutan/releases) and run it directly instead. It is a single file and takes one command.

LAN Orangutan detects this situation itself and warns at startup and on the dashboard, so results are never silently wrong.

| How you run it | Finds devices | MAC + manufacturer |
|---|---|---|
| **Docker on Linux, host networking** | **Yes** | **Yes** |
| Docker on Linux, bridge networking | No | No |
| Docker on macOS or Windows | No | No |

---

## Quick start

```bash
docker run -d \
  --name lan-orangutan \
  --network host \
  --cap-add NET_RAW --cap-add NET_ADMIN --cap-add NET_BIND_SERVICE \
  -v $(pwd)/data:/var/lib/lan-orangutan \
  --restart unless-stopped \
  291group/lan-orangutan:latest
```

Then open `http://<that-machine>:291` and create a password. Nothing is reachable until you do. There is no default password and none is generated for you.

### docker compose

```bash
curl -O https://raw.githubusercontent.com/291-Group/LAN-Orangutan/main/docker-compose.yml
docker compose up -d
```

The published compose file pulls from GHCR. To use Docker Hub instead, change the `image:` line to `291group/lan-orangutan:latest`.

```yaml
services:
  lan-orangutan:
    image: 291group/lan-orangutan:latest
    container_name: lan-orangutan
    restart: unless-stopped
    network_mode: host
    cap_add:
      - NET_RAW
      - NET_ADMIN
      - NET_BIND_SERVICE
    environment:
      - ORANGUTAN_PORT=291
      - TZ=UTC
    volumes:
      - ./data:/var/lib/lan-orangutan
```

---

## Tags & architectures

| Tag | Meaning |
|---|---|
| `latest` | Most recent release |
| `4.1.0`, `4.0.2`, … | A specific release |

Built for **linux/amd64** and **linux/arm64** (multi-arch manifest, so Raspberry Pi 4/5 and other arm64 boards pull the right image automatically).

Also published to GHCR as `ghcr.io/291-group/lan-orangutan`. Identical images; pull from whichever you prefer.

---

## Configuration

Every setting can be supplied through the environment, which overrides the config file at `/etc/lan-orangutan/config.ini`.

| Variable | Purpose |
|---|---|
| `ORANGUTAN_PORT` | Port to listen on (default `291`) |
| `ORANGUTAN_BIND_ADDRESS` | Address to bind to |
| `ORANGUTAN_PASSWORD` | Set the password up front instead of on first open |
| `ORANGUTAN_PASSWORD_FILE` | Read the password from a file, e.g. a Docker secret (wins over the above) |
| `ORANGUTAN_SESSION_HOURS` | How long a login lasts (default one week) |
| `ORANGUTAN_ALLOW_INSECURE` | Skip password protection entirely |
| `ORANGUTAN_TRUSTED_PROXIES` | Reverse proxy addresses whose forwarding headers are trusted (comma separated) |
| `ORANGUTAN_DATA_DIR` | Where devices and settings are stored (preset to `/var/lib/lan-orangutan`) |
| `ORANGUTAN_SCAN_INTERVAL` | Auto-scan interval in seconds |
| `ORANGUTAN_NETWORKS` | Extra networks to scan, comma separated |
| `ORANGUTAN_EXCLUDE_NETWORKS` | Detected networks never to scan, comma separated |
| `ORANGUTAN_ONLY_CONFIGURED_NETWORKS` | `true` to scan only the networks you list, ignoring detection |
| `ORANGUTAN_CONTINUOUS_SCAN` | `false` to scan only when asked, instead of on the interval |
| `ORANGUTAN_ENABLE_SERVICE_DETECTION` | `true` to check a few well-known ports, for more precise device types |
| `ORANGUTAN_NMAP_MAX_RTT_TIMEOUT` | Probe timeout on networks reached through a router or tunnel, e.g. `200ms`. Set automatically if left out |
| `ORANGUTAN_NMAP_MAX_RETRIES` | Retries on those networks, e.g. `1`. Set automatically if left out |
| `ORANGUTAN_THEME` | `light`, `dark` or `auto` |
| `TZ` | Container timezone |

**Volume:** `/var/lib/lan-orangutan`: your device list, labels, notes and password hash. Without it, everything is lost when the container is recreated.

**Port:** `291` (under host networking this is taken directly from the host).

**Scanning networks that aren't detected.** LAN Orangutan finds networks by reading the machine's own interfaces, so a routed subnet or VLAN is never offered automatically. List them explicitly with `ORANGUTAN_NETWORKS=192.168.10.0/24,10.0.5.0/24`. Networks larger than a `/16` are too big to check address by address, so a scan covers the devices already known there and the 256 addresses around the host's own; list the smaller ranges you use to cover more. Results for a routed network have no MAC addresses or manufacturer names, since those come from ARP and only work on the same segment. They are scanned with tighter timing automatically, which makes them much faster, and the two `ORANGUTAN_NMAP_*` variables above tune it for your own link.

---

## Features

- Auto-discovers devices with **nmap** (bundled in the image), plus devices already in the host's ARP table that don't answer a scan
- IPv4 and IPv6, with a device seen on both shown once
- Password protected, you set the password the first time you open it
- Label, group, locate and add notes to devices, with your own group names and locations
- Labels and notes follow a device by its MAC address when it gets a new IP, even when devices swap addresses
- Rename a device, or set its vendor or type yourself, and scans keep your choice
- Give your networks your own names, like "Home Network" or "Garage VLAN"
- See which devices use a private (randomized) MAC address, so you know which labels may not stick
- Mark the devices you expect, and get told when something new appears or something goes missing
- See when each device came online and went offline, for the last 30 days or as long as you choose
- Mark the devices whose IP address is reserved in your router
- Wake a sleeping computer (Wake-on-LAN), and see when it is back
- **Notifications** by webhook to Telegram, Discord, Slack, ntfy, Gotify, Apprise, Home Assistant or anything that takes JSON, with messages in any of the 16 languages
- Snapshots to compare your network over time, backup and restore, and a shareable HTML report
- Multi-network support, with faster scans of networks reached through a router or VPN, tuned automatically
- **Tailscale integration**: connect, disconnect, and discover tailnet peers from inside the app
- Live scan progress you can cancel, with a time estimate
- Modern web dashboard with light/dark mode, table columns you can resize or hide, and keyboard shortcuts
- Full CLI with JSON output, and a REST API with tokens
- Export to CSV/JSON
- Prometheus metrics at `/metrics`, for Grafana and other monitoring tools
- MAC addresses written the way your equipment wants them, with colons, hyphens or dots
- Optional update check, off unless you turn it on
- Available in 16 languages, including Arabic and Hebrew right to left

### Tailscale

If Tailscale is connected, its online peers are added to your device list alongside the machines on your local networks. Peers are read from Tailscale directly rather than scanned, because Tailscale gives every node its own single-address network, so there is no range to sweep. Peers show their Tailscale hostname and OS; they have no MAC address, so no vendor is looked up. Controlling Tailscale from the dashboard requires the Tailscale CLI on the host.

---

## Security

- **First run** presents a "create a password" screen. Until you finish it, every page and every API endpoint is refused. The password is stored as a bcrypt hash in a file readable only by its owner, separately from your config.
- **Sign-in** lasts a week by default. Five wrong guesses lock that address out for fifteen minutes.
- **Set the password in advance** with `ORANGUTAN_PASSWORD`, or keep it out of the environment with `ORANGUTAN_PASSWORD_FILE=/run/secrets/orangutan`.
- **Turn auth off** with `ORANGUTAN_ALLOW_INSECURE=true` only when access control genuinely lives elsewhere, such as a reverse proxy that handles login. This also overrides a password created earlier through the setup page, which is stored in the data volume.
- **No built-in HTTPS.** Put LAN Orangutan behind a reverse proxy, or reach it over Tailscale, if you need the connection encrypted.

Full details, known limitations, and how to report a vulnerability: [SECURITY.md](https://github.com/291-Group/LAN-Orangutan/blob/main/SECURITY.md).

### Why the container runs as root

nmap needs raw sockets to read the ARP table, which is what supplies MAC addresses and manufacturer names, and port 291 is privileged. Capabilities granted with `cap_add` land in the permitted set but never become effective for a process that starts as a non-root user, so running unprivileged meant the container could neither bind its port nor identify a single device. This is the same choice the systemd service makes. The container itself remains the isolation boundary.

---

## Image details

- Base: `alpine:3.24`, statically linked Go binary (`CGO_ENABLED=0`)
- Includes `nmap`, `nmap-scripts`, `ca-certificates`, `tzdata`
- Built-in `HEALTHCHECK` polling a public static asset over `127.0.0.1`, so it reports "is the server up" rather than "is it unlocked"
- Entrypoint `orangutan`, default command `serve`

Run any CLI command by overriding the command:

```bash
docker exec lan-orangutan orangutan list --format json
docker exec lan-orangutan orangutan status
docker exec lan-orangutan orangutan networks
```

---

## Philosophy

LAN Orangutan isn't trying to be the most powerful scanner out there, and that's the point. There are already excellent, deeply capable tools in this space, and they're the right choice when you need everything they offer. LAN Orangutan is for the other times, when you just want to scan a network now, without the setup and complexity heavier tools bring.

## Feedback

Bugs, problems and ideas: [open an issue](https://github.com/291-Group/LAN-Orangutan/issues).

---

Built with ❤️ by [291 Group](https://291group.com)

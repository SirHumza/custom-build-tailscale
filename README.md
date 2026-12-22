# OrbisTunnel — custom build (`custom-build-tailscale`)

> **Custom build.** This repository is a personal fork of
> [SirHumza/OrbisTunnel](https://github.com/SirHumza/OrbisTunnel) with
> LAN game networking added, for running PC games on the PS4 (Wine /
> OrbisDesk) against a friend's PC on the same tailnet. It is **not** the
> upstream release. Build it with
> `VERSION=0.1.0-lan27015 GOROOT=<patched-go> PS4_PAYLOAD_SDK=<sdk> ./build.sh`.
>
> **What's different in this custom build**
>
> - **LAN game peer (joining):** set a peer device and one game port
>   (default `27015`, configurable) and that port is forwarded from
>   `127.0.0.1` on the PS4 to the peer over **both TCP and UDP** — new
>   `lanGamePeer` config field, a "LAN game peer" panel on the status page
>   (`POST /api/langame`), and port-conflict checks against Sunshine hosts
>   and user forwards.
> - **LAN game hosting:** `27015` joins the default inbound UDP ports for
>   new configs (Remote Play's `9295, 9296, 9297, 9302` stay), and inbound
>   TCP — already forwarded automatically — now also tries the console's
>   LAN address for services bound to it instead of loopback (some Wine
>   games bind that way).
> - Everything else is upstream OrbisTunnel unchanged: Remote Play, FTP,
>   payload loader, Taildrop, web UI, login, lock file, tuning.

## Get this on your PS4 (custom build quickstart)

You need: a jailbroken PS4 with GoldHEN and an ELF loader on port `9021`,
a Tailscale account (a reusable auth key makes login headless), and a
computer on the same LAN as the PS4. Find the PS4's LAN IP
(e.g. `192.168.1.50`) under Settings → Network on the console.

### 1. Build the two files

The built files are not in this repo, so build them on your computer
(patched Go 1.27.1 + ps4-payload-sdk needed — see
[docs/BUILDING.md](docs/BUILDING.md)):

```bash
git clone https://github.com/SirHumza/custom-build-tailscale.git
cd custom-build-tailscale
VERSION=0.1.0-lan27015 GOROOT=<patched-go-tree> PS4_PAYLOAD_SDK=<ps4-payload-sdk> ./build.sh
```

That leaves you two files in `dist/`: `orbistunnel.elf` (small launcher)
and `orbistunnel.go` (the big Go image). They go to two different places
on the PS4 — keep the names exactly.

### 2. Copy the files to the PS4

First create the folder `/data/tailscale/` on the PS4 (e.g. in your FTP
client). Then, from your computer (GoldHEN FTP listens on port `2121`):

```bash
curl -T dist/orbistunnel.elf --user anonymous: ftp://<ps4-lan-ip>:2121/data/payloads/orbistunnel.elf
curl -T dist/orbistunnel.go  --user anonymous: ftp://<ps4-lan-ip>:2121/data/tailscale/orbistunnel.go
```

Yes, really two folders: the launcher lives with your other payloads, and
the Go image is always loaded from `/data/tailscale/orbistunnel.go`. If
nothing seems to happen later, this is the step that went wrong.

### 3. Make the config file

Create `/data/tailscale/config.json` (keep it private — it holds your auth
key). Joining a friend's game looks like this:

```json
{
  "hostname": "ps4",
  "webAddr": ":8888",
  "authKey": "tskey-auth-REPLACE_ME",
  "udpPorts": [9295, 9296, 9297, 9302, 27015],
  "lanGamePeer": { "host": "friend-pc", "port": 27015 },
  "acceptRoutes": false,
  "priority": "low",
  "checkUpdates": false
}
```

`host` is the friend PC's name on your tailnet (or its `100.x` address);
`port` is the game's port — use `27015` unless your game uses another.
Leave the whole `lanGamePeer` line out (or set `"host": ""`) if you want
to *host* games on the PS4 instead; then `27015` in `udpPorts` is what
lets your friend reach it. No auth key? Leave it out and log in from the
status page in step 5 instead.

### 4. Start the payload

Tell the ELF loader to load the launcher:

```bash
python3 - <<'EOF'
import socket
s = socket.create_connection(("<ps4-lan-ip>", 9021), 5)
s.sendall(b"file:/data/payloads/orbistunnel.elf\n")
s.shutdown(socket.SHUT_WR)
s.close()
EOF
```

### 5. Check it's on the tailnet

Open `http://<ps4-lan-ip>:8888/` on your computer. It should come up and,
once logged in (auth key, browser login, or approving the PS4 in the
[Tailscale admin console](https://login.tailscale.com/admin/machines) if it
asks), show a `100.x` tailnet address. Quick check from the other PC:
`curl http://<ps4-tailnet-ip>:8888/api/ping` should print the version.

### 6. Play

- **Joining your friend's game:** in the status page's *LAN game peer*
  panel, enter the friend's device and port `27015`, click **Save**, and
  only then start the game. In the game on the PS4, connect to
  `127.0.0.1` port `27015` — not to the friend's tailnet address; the
  tunnel does that part. Your friend hosts as usual (their firewall must
  allow TCP+UDP `27015`).
- **Hosting on the PS4:** clear the LAN game peer (empty device → Save),
  make sure `27015` is listed in Settings → UDP ports, start the game,
  and your friend connects to this PS4's tailnet name/address on `27015`.

Joining and hosting can't run at once on the same port — one direction at
a time, set up before you start the game. Details and limits:
[LAN games](#lan-games-custom-build) below.

If it doesn't start: check `/data/tailscale/` exists and both files are
in place with the exact names, then read `launcher.log` and
`tailscale.log` in `/data/tailscale/` over FTP. To update later, replace
both files and load the payload again — your config and login are kept.

Tailscale on a jailbroken PS4.

I built this so my PS4 can join my tailnet without a VPN router or a tun/tap
driver. OrbisTunnel runs Tailscale entirely in userspace (`tsnet` + netstack),
sits in the background at low priority, and forwards TCP connections plus the
UDP ports Remote Play needs to `127.0.0.1` on the console.

> **Beta. Works on all jailbroken firmware** — it's an ELF payload with no
> version-specific code, so anywhere GoldHEN and an ELF loader on port `9021`
> run, it runs. I've verified **9.00** and **14.02**. It runs homebrew with full
> privileges on a jailbroken console — use it at your own risk.
>
> Not affiliated with or endorsed by Tailscale Inc. or Sony. I took
> inspiration from [holdmysocks/ps5-tailscale](https://github.com/holdmysocks/ps5-tailscale)
> (userspace Tailscale payload + status page), but this is a separate PS4
> project, not a fork.

**Download:** [OrbisTunnel v0.1.0-beta](https://github.com/SirHumza/OrbisTunnel/releases/tag/v0.1.0-beta)
— grab both `orbistunnel.elf` and `orbistunnel.go`.

## What it does

- **Puts the PS4 on your tailnet.** Real Tailscale userspace networking
  (`tailscale.com/tsnet`), with a stable `100.x` address and a MagicDNS name.
- **Forwards TCP ports.** Every TCP port listening on the console is reachable
  at the PS4's tailnet address / MagicDNS name.
- **Forwards UDP ports for Remote Play.** Listens on the tailnet address and
  relays to `127.0.0.1` (default: `9295, 9296, 9297, 9302`).
- **LAN game support (custom build).** Port `27015` (configurable) is in the
  default inbound UDP list, and a "LAN game peer" can be forwarded to
  `127.0.0.1` over TCP+UDP so a PS4 game can join a peer's game. See
  [LAN games](#lan-games-custom-build).
- **Extra outbound forwards.** Relay a localhost TCP/UDP port on the console
  to a tailnet host, for apps that can't deal with tailnet addresses.
- **Web status page and JSON API** on port `8888`: login, settings, config,
  diagnostics, logs, and a graceful stop endpoint.
- **Headless login.** Put an auth key in `/data/tailscale/config.json` and it
  just logs in. No browser step needed. Login state persists in
  `/data/tailscale/`.
- **Safe restart.** A lock file stops duplicate daemons; starting the payload
  again stops the old one and keeps your settings and login.
- **PS4-friendly tuning.** `GOMAXPROCS=4`, `GOGC=50`, `GOMEMLIMIT=128MiB`,
  lowest scheduling priority by default, no busy-spin threads.
- **Taildrop receive**, an optional outbound HTTP proxy, and optional update
  checks (off by default).

## What this is not

- **Not a system-wide VPN for the console.** Games, PSN traffic and the PS4
  browser do not go through Tailscale. Tailscale runs inside one process;
  nothing on the console changes its IP or its routing table.
- **Not available in rest mode.** Nothing runs while the console sleeps, so
  the PS4 drops off the tailnet then. It rejoins on its own once the console
  is awake again.
- **Not a replacement for wake-on-LAN.** You still need the console powered on
  (or woken by something else) before you can reach it.
- **Firmware coverage.** Works on all jailbroken firmware; there is no
  version-specific code in it. I've personally run it on 9.00 and 14.02, and
  other jailbreaks and console models are untested.

## Requirements

- Jailbroken PS4 with GoldHEN and an ELF loader — any firmware (verified on
  **9.00** and **14.02**).
- An ELF loader that accepts `file:/path` on TCP port `9021` (GoldHEN / elfldr
  as used on my console).
- A Tailscale account and either a reusable auth key or a browser to log in.
- Optional: GoldHEN FTP (`2121`) to copy files and read logs.

## Install

You need **both** release files. Keep their names. They go in two different
places — the launcher is an ordinary payload, the Go image is read from a fixed
path:

- `orbistunnel.elf` — small launcher loaded by the ELF loader. Lives wherever
  your payloads live, e.g. `/data/payloads/orbistunnel.elf`.
- `orbistunnel.go` — the multi-megabyte Go PIE image the launcher loads from
  `/data/tailscale/orbistunnel.go` at runtime. That path is compiled in, so it
  has to be exactly there. (It's a compiled image, not source code you build on
  the PS4.)

1. Copy the two files to their locations (GoldHEN FTP on port `2121`, USB, or
   your payload manager):

   ```bash
   curl -T orbistunnel.elf --user anonymous: ftp://<ps4-lan-ip>:2121/data/payloads/orbistunnel.elf
   curl -T orbistunnel.go  --user anonymous: ftp://<ps4-lan-ip>:2121/data/tailscale/orbistunnel.go
   ```

   If `/data/tailscale/` doesn't exist yet, create it first — the launcher
   doesn't create it for you, and a missing folder just means the Go image
   never loads.

2. Create `/data/tailscale/config.json`. Only `authKey` is required for
   headless login; everything else has defaults:

   ```json
   {
     "hostname": "ps4",
     "webAddr": ":8888",
     "authKey": "tskey-auth-REPLACE_ME",
     "udpPorts": [9295, 9296, 9297, 9302, 27015],
     "acceptRoutes": false,
     "priority": "low",
     "checkUpdates": false
   }
   ```

   Keep this file private (`chmod 600`). It holds your auth key. If you leave
   out `authKey`, open the status page and log in there instead.

3. Start the payload by telling the ELF loader on port `9021` to load the
   launcher:

   ```bash
   python3 - <<'EOF'
   import socket
   s = socket.create_connection(("<ps4-lan-ip>", 9021), 5)
   s.sendall(b"file:/data/payloads/orbistunnel.elf\n")
   s.shutdown(socket.SHUT_WR)
   s.close()
   EOF
   ```

4. Open `http://<ps4-lan-ip>:8888/` on your LAN, or
   `http://<ps4-tailnet-ip>:8888/` from another tailnet device. If your tailnet
   requires device approval, approve the PS4 in the Tailscale admin console.

5. Optional autostart: point GoldHEN AutoRun or your payload manager at
   `/data/payloads/orbistunnel.elf`. The launcher always reads
   `/data/tailscale/orbistunnel.go`, so that file has to stay where it is.

### Updating

Updates are manual right now. Replace both files, in their two locations, with
the new release files, then start `orbistunnel.elf` again:

- `/data/payloads/orbistunnel.elf`
- `/data/tailscale/orbistunnel.go`

Your config and login state live in `/data/tailscale/` and are preserved. I
haven't wired up in-page self-update for the two-file layout yet.

## Remote Play (PXPlay / Chiaki)

![PXPlay Remote Play streaming the PS4 home screen on an iPhone through Tailscale](docs/assets/pxplay-remote-play.jpg)

*PXPlay: Remote Play on my iPhone, connected to my PS4 through Tailscale. The
home screen is streaming over the tailnet; the buttons are PXPlay's touch
controls.*

The setup I use and tested is **PXPlay: Remote Play** on iPhone. I also got
**Chiaki-ng** working on macOS through a small `tsnet` relay (the normal
Tailscale client on my Mac wasn't reaching the console ports directly in my
setup), but PXPlay on the phone connected straight over Tailscale — no relay.

### PXPlay setup (iPhone / iPad)

App Store link: [PXPlay: Remote Play](https://apps.apple.com/us/app/pxplay-remote-play/id1638586503).
It's a free download with a paid unlock for the full features.

1. **On the PS4:** turn on Remote Play under
   **Settings → Remote Play Connection Settings** and make sure the console is
   signed in to PSN.
2. **Get a pairing code on the PS4:** go to
   **Settings → Remote Play Connection Settings → Add Device**. It shows an
   8-digit registration number. Keep that screen open; the code expires.
3. **On the iPhone:** connect to the **same home Wi-Fi** as the PS4 and turn
   **Tailscale off** for this first pairing step (turn off any other VPN too).
4. Open PXPlay and go to **Register PS4**. In **Advanced settings**, tick
   **Register PS4 manually**, then fill it in:
   - **Which firmware:** pick **8.0+** (or your PS4's firmware).
   - **PS4 IP:** your PS4's **LAN IP** (something like `192.168.1.50`). Use
     your console's actual LAN IP — not `255.255.255.255`, and not the tailnet
     IP yet.
   - **Registration number:** the **8-digit code** from the PS4. If it expires,
     open **Add Device** again for a fresh one.
   - **PSN Account ID:** your **numeric** PSN Account ID. Chiaki's Base64
     Account ID (looks like `/abc...=`) is the wrong format for PXPlay — if you
     paste that, you'll get *"Please provide your PSN account credentials"*.
     Either sign in to PSN when PXPlay asks, or convert the 8 Base64-decoded
     bytes to a decimal (little-endian unsigned 64-bit) number.
5. Tap **Register PS4**. Once it says it's registered, turn **Tailscale back
   on** on the iPhone.
6. Connect to the console using its **tailnet IP** (`100.x.x.x`) or MagicDNS
   name (`ps4.<your-tailnet>.ts.net`) instead of the LAN IP. PXPlay may find
   the registered console; if not, edit/manual-connect to the tailnet address.

If pairing fails, double-check Tailscale/VPN is off during step 4, both
devices are on the same Wi-Fi, the code hasn't expired, and the Account ID is
the numeric one. If it pairs but won't connect over Tailscale, check that
`udpPorts` still includes `9295, 9296, 9297, 9302` (plus `27015` on this
custom build), that `allowFrom` and your
tailnet ACLs let the iPhone reach the PS4, and that the iPhone's Tailscale is
actually connected.

### Chiaki-ng

Register the console on the same LAN first, then point Chiaki at the PS4's
tailnet IP or MagicDNS name instead of its LAN IP. OrbisTunnel already
forwards TCP `9295` plus UDP `9295, 9296, 9297, 9302` (and, on this custom
build, the LAN game port `27015`) by default.

## LAN games (custom build)

For a PC game running on the PS4 through Wine/OrbisDesk, playing LAN
multiplayer with a PC on the same tailnet — for example Dark Souls II with
a LAN co-op mod, on the usual game port `27015` (TCP and UDP). Tailscale
runs inside this payload, not in the console's network stack, so the game
itself can never dial a tailnet address directly. OrbisTunnel bridges the
gap in whichever direction the session needs; pick one per session.

**Joining a game hosted on the other PC.** Set the peer on the status page
(**LAN game peer** panel: device name, port `27015`) or in `config.json`:

```json
{
  "lanGamePeer": { "host": "friend-pc", "port": 27015 }
}
```

The port is then forwarded from `127.0.0.1` on the PS4 to `friend-pc`,
over TCP and UDP alike. In the game on the PS4, connect/join using
`127.0.0.1` (and port `27015`, or your configured port) instead of the
peer's tailnet address. Set this up before starting the game.

**Hosting a game on the PS4.** Leave the LAN game peer off, and make sure
the game port is in `udpPorts` (it is, by default, in new configs of this
build; on an older config add `27015` under Settings → UDP ports). Inbound
TCP is forwarded automatically. The other PC then connects to this PS4's
tailnet address or MagicDNS name (`ps4.<your-tailnet>.ts.net`) on the game
port — exactly as if the PS4 were a PC on the tailnet. The game should
listen on all interfaces (`0.0.0.0`); inbound TCP also tries the console's
LAN address for games bound specifically to it.

Notes and limits:

- Joining and hosting use the same local port, so they cannot run at the
  same time: with a peer set, the port is forwarded *out* and is not
  exposed inbound. Clear the peer (empty host) to host.
- The peer field takes one device at a time. Change it when you play with
  someone else.
- The other PC needs the game listening on that port and its firewall must
  allow TCP+UDP `27015` from the tailnet; your tailnet ACLs must allow the
  two devices to talk on that port.
- Existing configs keep their own `udpPorts` list; upgrading this build
  does not rewrite it. Add `27015` once (Settings or `config.json`) if it
  is missing.
- This bridges the *connection*; anything a game does with LAN broadcast
  discovery on the physical network still stays on the physical network.

## Configuration

Settings live in `/data/tailscale/config.json` and can be edited on the status
page. Fields are optional unless noted.

| Field | Default | Meaning |
| --- | --- | --- |
| `hostname` | `"ps4"` | Node name on the tailnet and MagicDNS label. |
| `authKey` | empty | Reusable Tailscale auth key for headless login. Keep it secret. |
| `webAddr` | `":8888"` | Status page listen address. |
| `passwordHash` | empty | Hashed status-page password; set from the page. |
| `httpProxyAddr` | empty | Optional local outbound HTTP proxy listen address; disabled when empty. |
| `controlURL` | empty | Alternate coordination server. |
| `listenPort` | `0` | Fixed WireGuard UDP port; `0` picks one at start. |
| `staticEndpoints` | empty | Extra public `ip:port` endpoints for direct connections behind NAT. |
| `acceptRoutes` | `false` | Use subnet routes advertised by other tailnet devices. |
| `sunshineHosts` | empty | Sunshine hosts (Tailscale addresses) to relay from localhost. |
| `forwards` | empty | Extra localhost → tailnet TCP/UDP forwards. |
| `udpPorts` | `[9295, 9296, 9297, 9302, 27015]` | Console UDP ports reachable from the tailnet; `[]` disables inbound UDP. `27015` is the LAN game port (custom build). |
| `lanGamePeer` | empty | Custom build: `{"host": "<peer>", "port": 27015}` forwards that port over TCP+UDP from `127.0.0.1` to the peer, so a game on the PS4 joins the peer's game at `127.0.0.1`. Empty host/off to host a game instead. Port defaults to `27015`. |
| `blockedPorts` | empty | Local TCP ports never exposed to the tailnet. |
| `allowFrom` | `"all"` | `"own"` restricts access to devices owned by the same user. |
| `receiveDir` | `"/data/tailscale/received"` | Taildrop receive folder. |
| `priority` | `"low"` | `"low"` or `"high"` scheduling class; applied at start. |
| `checkUpdates` | `false` | Periodically check GitHub for a newer release. |
| `verbose` | `false` | Include Tailscale's verbose log in the main log. |

Runtime files under `/data/tailscale/`:

| Path | Purpose |
| --- | --- |
| `config.json` | Settings and auth key. |
| `state/` | Tailscale login and tsnet state. |
| `tailscale.log` | Main daemon log. |
| `tailscale-debug.log` | Tailscale debug log. |
| `launcher.log` | Launcher/PID/lock messages and early runtime errors. |
| `tailscale.pid` | PID file, held under an exclusive `flock` for the process lifetime. |
| `received/` | Files received via Taildrop. |

## Status page and API

The web UI is at `http://<console>:8888/`.

- `GET /api/ping` — liveness and version, no auth.
- `GET /api/status` — state, addresses, peers, forwards, ports, uptime.
- `GET /api/config` / `POST /api/config` — read/save settings.
- `POST /api/quit` — graceful shutdown (also used by restart/dedupe).
- `GET /api/diagnostics`, `/api/logs`, `/api/files` — diagnostics and files.

State-changing requests need the header `X-OrbisTunnel: 1`. If a password is
set, requests from other hosts need a valid session cookie. Don't paste your
`config.json` or auth key into a public issue/report.

## Security notes

- By default the status page has **no password**; anyone who can reach port
  `8888` on the LAN or tailnet can open it. Set a password under Settings.
- Every TCP port listening on the console becomes reachable from the tailnet,
  including the ELF loader (`9021`) and FTP (`2121`). Use `blockedPorts` and
  Tailscale ACLs, or set `allowFrom: "own"`.
- The web UI is plain HTTP on the LAN; the password isn't encrypted there.
  Over Tailscale, traffic is encrypted by WireGuard.
- The auth key and login state are stored in `/data/tailscale/`; protect that
  folder and never commit it.

## Verification

Tested on **PS4 firmware 9.00 and 14.02 with GoldHEN** on 2026-12-19. Nothing in
it is firmware-specific, so it runs on all jailbroken firmware:

- Payload launch (`elfldr:9021`), headless login, stable tailnet `100.x`
  address, and MagicDNS name.
- Tailnet HTTP status/API (`8888`), FTP (`2121`), Remote Play TCP (`9295`),
  and a TCP forward to a temporary localhost listener (`9090`).
- Tailnet UDP round-trips for `9295`, `9296`, `9297`, and `9302` to a
  temporary localhost echo listener.
- Real Remote Play session: PXPlay on iPhone over Tailscale streamed the live
  PS4 home screen; Chiaki-ng on macOS also streamed it through a `tsnet` relay
  on the tailnet (video/audio decoded).
- Config save/restore and `/api/quit` graceful shutdown over the tailnet,
  followed by relaunch; lock-file restart/dedupe tested.
- Process monitor: 9 threads, ~60–65 MB RSS, sleeping state, no pending
  signals; `GOMAXPROCS=4`, `GOGC=50`, `GOMEMLIMIT=128MiB`.

Not tested: other jailbreaks or console models,
the Android version of PXPlay, other Remote Play clients, Taildrop, Sunshine,
subnet routes, or exit-node behavior.

Custom build additions (this repo): host `go test ./...` passes, including
tests for the LAN game peer's rules, its status-page endpoint and port
conflicts, the default UDP list, and dialing a service bound to the LAN
address. The LAN game path itself (Wine game ↔ tailnet peer) still needs
on-console testing.

## Building

See [docs/BUILDING.md](docs/BUILDING.md). The Go toolchain patch is in
[patches/go1.27.1-orbistunnel.patch](patches/go1.27.1-orbistunnel.patch).
Architecture notes are in [docs/TECHNICAL.md](docs/TECHNICAL.md).

## Credits

- [Tailscale](https://github.com/tailscale/tailscale) — `tsnet` and the
  Tailscale client code.
- John Törnblom's [ps4-payload-sdk](https://github.com/ps4-payload-dev/sdk)
  and [elfldr](https://github.com/ps4-payload-dev/elfldr).
- [holdmysocks/ps5-tailscale](https://github.com/holdmysocks/ps5-tailscale)
  — inspiration for running Tailscale as a userspace payload and the
  status-page design. This is a separate PS4 project, not a fork.

## License

GNU General Public License v3.0 or later — see [LICENSE](LICENSE).
OrbisTunnel links GPL-licensed ps4-payload-sdk startup code. Tailscale is
BSD-3-Clause; its dependencies keep their own licenses.
"Tailscale" is a trademark of Tailscale Inc. "PlayStation" and "PS4" are
trademarks of Sony Interactive Entertainment Inc.

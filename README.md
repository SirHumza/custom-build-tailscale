# OrbisTunnel — Custom Build: LAN Games

**Play LAN games between your PS4 and a PC, over Tailscale.**

This is a custom version of [OrbisTunnel](https://github.com/SirHumza/OrbisTunnel)
(Tailscale on a jailbroken PS4), made for one job: running PC games on the
PS4 through OrbisDesk/Wine — like Dark Souls II with a LAN co-op mod —
against a friend's PC on the same Tailscale network.

> **The short version**
>
> - Normal OrbisTunnel is only good for Remote Play and reaching the PS4's
>   services (FTP, web page) from the internet. Default game port `27015`
>   is **not** forwarded by it.
> - This custom build opens that port: **`27015` (or any port you pick),
>   TCP + UDP**, in both directions — friend's PC → your PS4 game, and your
>   PS4 game → friend's PC.
> - Remote Play and everything else in normal OrbisTunnel still work
>   exactly as before.
>
> **Don't want to build it yourself?** Download `orbistunnel.elf` and
> `orbistunnel.go` from the
> [latest release](https://github.com/SirHumza/custom-build-tailscale/releases/latest)
> and skip Step 1.

---

## First, an honest warning about what this is NOT

Games on the PS4 still **cannot see Tailscale addresses directly**. This
build does not turn your PS4's whole internet connection into a VPN, and
your games' menus/network settings will not change.

Instead, think of it as a bridge with two doors, and you pick one per
session:

| Your situation | What you do |
| --- | --- |
| **Your friend hosts** the game on their PC, you join from the PS4 | Set the **LAN game peer** (Step 6A). In your game, connect to `127.0.0.1:27015`. The tunnel carries it to your friend. |
| **You host** the game on the PS4, your friend joins | Leave the peer **off** (Step 6B). Your friend connects to your PS4's Tailscale name/address on port `27015`, like any PC. |

One catch for joining: if your game/mod asks *where* to connect (an IP
address setting), put **`127.0.0.1`** there — not your friend's Tailscale
address. The console itself has no route to Tailscale addresses; that's
exactly the gap this build bridges.

---

## What you need

- A jailbroken PS4 with GoldHEN and an ELF loader (port `9021`).
- A Tailscale account, and ideally a reusable auth key
  (create one at <https://login.tailscale.com/admin/settings/keys>).
- A computer on the same home network as the PS4, to copy files with.
- Your PS4's home-network IP (Settings → Network on the PS4, e.g.
  `192.168.1.50`). Below it's written as `<ps4-lan-ip>`.

---

## Step 1 — Get the files

**Easiest:** download `orbistunnel.elf` and `orbistunnel.go` from the
[latest release](https://github.com/SirHumza/custom-build-tailscale/releases/latest),
then jump to Step 2.

**Or build them yourself** on your computer. You need the patched Go
toolchain and ps4-payload-sdk — full instructions in
[docs/BUILDING.md](docs/BUILDING.md). Then:

```bash
git clone https://github.com/SirHumza/custom-build-tailscale.git
cd custom-build-tailscale
VERSION=0.1.0-lan27015 GOROOT=<patched-go-tree> PS4_PAYLOAD_SDK=<ps4-payload-sdk> ./build.sh
```

You get two files in `dist/`. **Both matter, and they go to two different
places** (this trips everyone up):

| File | Goes to |
| --- | --- |
| `orbistunnel.elf` (small launcher) | `/data/payloads/orbistunnel.elf` |
| `orbistunnel.go` (main program) | `/data/tailscale/orbistunnel.go` |

## Step 2 — Copy them to the PS4

1. Make sure the folder **`/data/tailscale/`** exists on the PS4 first
   (the launcher does not create it). Any FTP client works.
2. Copy both files over GoldHEN FTP (port `2121`), e.g.:

```bash
curl -T dist/orbistunnel.elf --user anonymous: ftp://<ps4-lan-ip>:2121/data/payloads/orbistunnel.elf
curl -T dist/orbistunnel.go  --user anonymous: ftp://<ps4-lan-ip>:2121/data/tailscale/orbistunnel.go
```

## Step 3 — Write the config file

Create **`/data/tailscale/config.json`** on the PS4. Keep it private — it
contains your auth key. To **join your friend's game**:

```json
{
  "hostname": "ps4",
  "webAddr": ":8888",
  "authKey": "tskey-auth-REPLACE_ME",
  "udpPorts": [9295, 9296, 9297, 9302, 27015],
  "lanGamePeer": { "host": "friend-pc", "port": 27015 }
}
```

- `host` = your friend's PC's name on the tailnet (or its `100.x` address,
  taken from the [machines page](https://login.tailscale.com/admin/machines)).
- `port` = the game's port. `27015` for most LAN games. Change it if
  yours is different.
- No auth key? Remove that line and log in through the web page in Step 5.

> **Already had OrbisTunnel installed?** Your old `config.json` is kept
> as-is, and its `udpPorts` list won't gain `27015` by itself. Add
> `27015` to the list (Step 3 above, or Settings on the web page) if you
> want to host games. Settings and login are never wiped by an update.

## Step 4 — Start it

```bash
python3 - <<'EOF'
import socket
s = socket.create_connection(("<ps4-lan-ip>", 9021), 5)
s.sendall(b"file:/data/payloads/orbistunnel.elf\n")
s.shutdown(socket.SHUT_WR)
s.close()
EOF
```

## Step 5 — Check it's alive

Open `http://<ps4-lan-ip>:8888/` in a browser on your computer.

- It should load and show your PS4's Tailscale address (`100.x.x.x`).
- If your tailnet needs approval, approve the PS4 in the
  [admin console](https://login.tailscale.com/admin/machines).
- Sanity check from your friend's PC:
  `curl http://<ps4-tailnet-ip>:8888/api/ping` should print a version line.

## Step 6 — Play

Do this **before** starting the game.

### 6A — You join your friend's game (friend hosts on PC)

1. On the status page, open the **LAN game peer** panel: enter your
   friend's device name and port `27015`, click **Save**.
   (Or set `lanGamePeer` in `config.json` as in Step 3.)
2. Start the game on the PS4 (OrbisDesk/Wine).
3. Wherever the game/mod asks for the other player's address, enter
   **`127.0.0.1`** and port **`27015`**.
4. Your friend hosts as normal. Their firewall must allow TCP+UDP
   `27015` from Tailscale.

### 6B — Your friend joins your game (you host on the PS4)

1. On the status page, **clear** the LAN game peer (empty device → Save).
2. Make sure `27015` is in **Settings → UDP ports** (it is by default in
   this build; see the note in Step 3).
3. Start the game on the PS4 — it should listen on all interfaces
   (`0.0.0.0`), which is the usual default.
4. Your friend connects to your PS4 like any PC: its MagicDNS name
   (`ps4.<your-tailnet>.ts.net`) or its `100.x` address, port `27015`.

You can't join and host on the same port at the same time — the bridge
points one way. Change the setting, save, and start the game again.

---

## If it doesn't work, check these in order

1. **Status page won't load at all** — the payload isn't running. Check
   `/data/tailscale/` exists and both files are in place with the exact
   names above (Step 2 is the usual culprit). Read `launcher.log` and
   `tailscale.log` in `/data/tailscale/` over FTP.
2. **Page loads but the PS4 never gets a `100.x` address** — log in
   (Step 5) or approve the device in the admin console.
3. **"Port already in use" when saving the LAN game peer** — something
   (probably the game) is already listening on that port. Either stop
   the game and save first, or clear the peer and host instead (6B).
4. **Game connects on your home network but not over Tailscale** —
   you're probably using the wrong address. Joining: use `127.0.0.1`
   inside the game (6A). Hosting: your friend must use the PS4's
   *Tailscale* name/address, not its home-network IP (6B).
5. **Nothing arrives at all** — check on the friend's PC that the game is
   actually listening on `27015`, its firewall allows TCP+UDP `27015`,
   and your [Tailscale ACLs](https://login.tailscale.com/admin/acls)
   allow the two devices to talk.

## Remote Play still works

Untouched. Default UDP ports still include Remote Play's
`9295, 9296, 9297, 9302`, and TCP is forwarded automatically — same
setup as normal OrbisTunnel (see its README for PXPlay/Chiaki pairing).

## Safety notes

- The status page has **no password by default** — anyone on your home
  network or tailnet can open it. Set one in Settings.
- By default **every** TCP port listening on the PS4 is reachable from
  the tailnet (including FTP `2121` and the payload loader `9021`). Use
  `blockedPorts` in the config, `allowFrom: "own"`, and/or tailnet ACLs
  if that bothers you.
- This is unofficial homebrew for a jailbroken console. Use at your own
  risk. Not affiliated with Tailscale Inc. or Sony.

---

## Reference (the short version)

Config lives in `/data/tailscale/config.json`. The fields that matter for
this build:

| Field | Default | Meaning |
| --- | --- | --- |
| `lanGamePeer` | off | `{"host": "friend-pc", "port": 27015}` — join this peer's game at `127.0.0.1:<port>`. Empty host = off (hosting). |
| `udpPorts` | `[9295, 9296, 9297, 9302, 27015]` | UDP ports on the PS4 reachable from the tailnet (Remote Play + LAN games). `[]` turns inbound UDP off. |
| `authKey` | — | Tailscale auth key for automatic login. Keep secret. |
| `hostname` | `"ps4"` | Name on the tailnet / MagicDNS. |
| `blockedPorts` | — | TCP ports never exposed to the tailnet. |
| `allowFrom` | all | `"own"` restricts the PS4's services to your own devices. |

Everything else (`webAddr`, `forwards`, `sunshineHosts`, proxy, priority,
Taildrop folder, …) is standard OrbisTunnel — see the
[upstream README](https://github.com/SirHumza/OrbisTunnel#configuration)
and the status page.

Runtime files on the PS4, all in `/data/tailscale/`: `config.json`
(settings), `state/` (login), `tailscale.log` / `launcher.log` (logs),
`orbistunnel.go` (the program — don't rename it).

**Updating:** replace both payload files (Step 2) and load the payload
again (Step 4). Config and login are preserved.

**Building from source:** see [docs/BUILDING.md](docs/BUILDING.md).
Host tests: `cd orbistunnel && go test ./...` (with the patched Go tree).

## Credits and license

Built on [SirHumza/OrbisTunnel](https://github.com/SirHumza/OrbisTunnel),
which uses [Tailscale](https://github.com/tailscale/tailscale) (`tsnet`)
and John Törnblom's [ps4-payload-sdk](https://github.com/ps4-payload-dev/sdk)
with [elfldr](https://github.com/ps4-payload-dev/elfldr).

GNU GPL v3 or later — see [LICENSE](LICENSE). Tailscale is BSD-3-Clause;
its dependencies keep their own licenses. "Tailscale" is a trademark of
Tailscale Inc.; "PlayStation"/"PS4" are trademarks of Sony Interactive
Entertainment Inc.

# Technical notes

## Architecture

OrbisTunnel has two files because the PS4 ELF loader cannot load a ~25 MB
Go binary directly.

1. **Launcher** (`launcher/`, C): a small PIE ELF built with ps4-payload-sdk.
   It:
   - lowers its scheduling class (time-sharing, lowest priority;
     `priority` file set to `high` selects round-robin at default priority),
   - sets `GOMAXPROCS=4`, `GOGC=50`, `GOMEMLIMIT=128MiB`,
   - mmaps `/data/tailscale/orbistunnel.go`, applies
     `R_X86_64_RELATIVE` relocations, makes text executable, builds an
     argv/envp/auxv block, and jumps to the Go entry point on a fresh stack,
   - writes `/data/tailscale/launcher.log` and reports startup failures in a
     PS4 notification.

2. **Daemon** (`orbistunnel/`, Go): a `tsnet` server using
   `tailscale.com/tsnet` and netstack.
   - **Inbound TCP**: tsnet's fallback TCP handler forwards each tailnet
     connection to the same port on `127.0.0.1`, refusing ports with no
     local listener.
   - **Inbound UDP** (`inboundudp.go`): listed `udpPorts` are listened on
     the node's tailnet addresses and relayed to `127.0.0.1`.
   - **Outbound forwards** (`localforward.go`): listen on localhost and
     relay TCP/UDP to tailnet hosts.
   - **Web UI/API** (`web.go`, `settings.go`, `auth.go`): served on
     `webAddr`, with optional password/session protection and the
     `X-OrbisTunnel` header guard on state-changing requests.
   - **Persistence**: config in `/data/tailscale/config.json`, tsnet state
     in `/data/tailscale/state/`, logs and PID/lock file beside them.
   - **Single instance** (`instance_ps4.go`): `flock` on
     `/data/tailscale/tailscale.pid` is held for the process lifetime. A
     new instance stops a running previous instance via `/api/quit`, waits
     for the lock, and then writes its PID inside the lock. Stale PIDs are
     never signalled because the lock is acquirable only when no live
     instance holds it.
   - **Resource caps**: `GOMAXPROCS=4`, `GOGC=50`, `GOMEMLIMIT=128MiB` are
     exported by the launcher, and the daemon runs at lowest scheduling
     priority by default.

## Go runtime patch

The patch `patches/go1.27.1-orbistunnel.patch` contains:

- internal-link PIE support for `freebsd/amd64`;
- PS4 signal `ucontext` padding (`0x30` bytes before `uc_mcontext`);
- `kevent` (363) structure handling and `pipe2` emulation via
  `pipe` + `fcntl`;
- CPU count from `hw.ncpu`;
- FreeBSD 9-era syscall emulation for numbers >= 532
  (`ps5_freebsd_amd64.go`, `asm_unix_amd64.s`, `asm9_unix2_amd64.s`);
- interface address lookup fix for the PS4 `if_data` length;
- `os.Executable` fallback to argv[0];
- runtime thread/signal adjustments for PS4 FreeBSD behavior.

## Observation history (PS4 9.00)

- The process stays at ~60–65 MB RSS with 9 threads while idle.
- UDP listeners become available a few seconds after state reaches
  `Running` (logged as `UDP ports reachable from the tailnet: ...`).
- Restarting via the ELF loader while the daemon is running stops the old
  instance, preserves login/config, and reopens listeners.
- Network reconfiguration is handled by reopening listeners and prompting
  Tailscale to rebind.

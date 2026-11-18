# init-s6: s6-linux-init, s6-rc and mdevd for LinuxKit

Date: 2026-11-18
Status: draft, awaiting approval

## Intent

Ben builds his own LinuxKit AMIs for AWS EC2. He wants the boot and process supervision layer to be s6 (s6-linux-init as PID 1, s6-rc for service ordering, s6-supervise and s6-log for supervision and logging) with mdevd as the device manager. Workloads stay in containers. He regards s6 as the most correct supervision design and wants that robustness: supervised long-running processes, restart on exit, and log pipes that survive restarts.

The work is for his own images. An upstream PR to linuxkit/linuxkit is welcome but optional; upstream rejection is acceptable.

## Goals

1. A new init package, `pkg/init-s6`, usable in a LinuxKit manifest's `init:` list in place of `linuxkit/init`. Existing manifests that use `linuxkit/init` keep working unchanged.
2. PID 1 is `s6-linux-init`. Service ordering and dependencies are `s6-rc`.
3. Every OS service (each entry in the manifest's `services:` list) runs as an s6-rc longrun. Its process is a runc container, not a containerd task.
4. Each `onboot:` container runs as an s6-rc oneshot, in manifest order, before services. Each `onshutdown:` container runs during shutdown, in manifest order.
5. containerd, when the manifest includes it, is an s6-rc longrun. s6 restarts it if it exits. It is there only for runtime workloads (Docker, Kubernetes, `ctr run`).
6. `mdevd` replaces busybox `mdev` (both the kernel hotplug helper and `mdev -s`). `mdevd-coldplug` handles devices present at boot.
7. Stable EBS NVMe names: for each `nvme*n*` block device, create `/dev/disk/by-id/` links named from the EBS volume ID read from `/sys/block/<dev>/device/serial` (e.g. serial `vol0abc…` gives `/dev/disk/by-id/nvme-Amazon_Elastic_Block_Store_vol0abc…` and `/dev/disk/by-id/vol-0abc…`; exact names: builder's call, but they must include the `vol-` form). Partitions get `-partN` suffixed links. Implemented as an execline script run by mdevd from `mdev.conf`, so hot-attached volumes get links too.
8. Logging is s6 logging. Each longrun has its own `s6-log`. memlogd is not used.
9. Root filesystem stays read-only. Writable areas are tmpfs, as today (`/run`, `/tmp`, `/var`).
10. All s6 `run`, `up`, `down` and `finish` scripts, and the NVMe script, are execline (`#!/bin/execlineb -P` or equivalent). No shell scripts on the s6 side. Go code is allowed for the container runner (below).
11. The `s6` command (s6-frontend) is installed and works (`s6 live status`, `s6 process restart <svc>`, `s6 live stop <svc>`, `s6 system poweroff`), alongside the individual `s6-*` tools.

## Non-goals

- Changing `pkg/init` or the default LinuxKit boot path.
- A hybrid that makes s6-managed containers visible in containerd (`ctr`, `nerdctl ps`). Ben uses `s6-rc` and `runc list` directly.
- A combined status command (e.g. `lk-ps`). Not wanted.
- Health checking, watchdogs, or reboot-on-failure. s6's job is to restart longruns. A manifest author adds health checks (e.g. a `goss serve` service) and any watchdog that reboots.
- Restart policies for runtime workloads inside containerd.
- memlogd, logwrite and kmsg-to-memlogd support.
- Ignition support. Separate later project; this work makes `/dev/disk/by-id` exist, which Ignition's disk stage will need.

## Anti-goals (failure even if it technically works)

- The final images contain files that are ignored at runtime, in particular the stock packages' `/etc/init.d` scripts. Not in the final image and not in any layer of it.
- OS services depend on containerd being up.
- Shell scripts in the s6 service definitions.
- A crash in containerd or in a service brings the machine down or kills other services.

## Decisions made with Ben

| Topic | Decision |
|---|---|
| Init and supervision | s6-linux-init + s6-rc + s6-supervise + s6-log |
| Device manager | mdevd (+ mdevd-coldplug) |
| Script language | execline for all s6 scripts and the NVMe link script |
| Package shape | New `pkg/init-s6`. Old manifests keep using `linuxkit/init` |
| Stock packages that ship `/etc/init.d` scripts | s6 variants: `pkg/<name>-s6`. Multi-stage Dockerfile: `FROM linuxkit/<name>:<hash>` as a source stage, copy its filesystem into a staging directory, delete `/etc/init.d` (and `/etc/shutdown.d`), add s6-rc service definitions, then `FROM scratch` + one `COPY` so the published image is one layer that never contained the dropped files |
| containerd crash | s6 restarts it. Running containers survive via their shims. No reboot |
| Reboot on unhealthy | Not init's job. Manifest author's job (e.g. goss + watchdog service) |
| Logging | Drop memlogd. Use s6-log |
| OS services | s6 longruns running runc containers. Not visible in containerd |
| containerd visibility hybrid | No |
| Image publishing | Local builds only for now (linuxkit cache). Later: ghcr.io from GitHub CI/CD and ECR for AWS. So registry/org must be a build parameter, not hard-coded |
| Console getty | Normal login (root password or locked root). Not the passwordless debug shell. A separate debug variant is allowed |
| Services that need containerd (dockerd, kubelet, anything using `ctr`) | A service can declare it needs containerd; s6-rc then starts it only after containerd is ready. Other services never wait for containerd |
| CPU architectures | x86_64 and arm64 (Graviton). Not riscv64 or s390x |
| `/etc/init.d` rule scope | Host root filesystem only. Files inside a container's own root filesystem under `/containers/...` are that container's business |
| Unconverted `/etc/init.d` (or `/etc/shutdown.d`) scripts on the host | `linuxkit build` fails with an error naming the file |
| s6-rc database | Compiled ahead of time, during `linuxkit build`, not at boot. Faster boot, and bad service definitions (cycles, missing dependencies) fail the build instead of the boot |
| util-linux | At least 2.41.2, ideally latest (2.42.4 on kernel.org as of 2026-11-18) |

## Decisions made by me (Claude), open to override

| Topic | Decision | Reason |
|---|---|---|
| Log location | `/var/log/<service>/current` plus rotated files, per s6-log | `/var/log` is already a writable tmpfs (`pkg/init/cmd/rc.init/main.go:175-183`); shippers look there by default; it follows a persistent disk if one is mounted on `/var` |
| Catch-all logger | s6-linux-init's default, `/run/uncaught-logs` | Must start before `/var` is mounted |
| Log line timestamps | s6-log `T` (ISO 8601, UTC) for service logs; s6 default (TAI64N) for the catch-all logger | fluent-bit, Vector and the OTel Collector parse ISO 8601 natively, not TAI64N. Verify exact `T` output format (zone designator) against the s6-log docs |
| Rotation | s6-log `s1000000 n10` per service (1 MB × 10) | Matches `logwrite` defaults; bounds tmpfs use |
| `service` command | Not shipped in `init-s6` (start/stop/restart need the containerd socket). Use `s6-rc` / `s6-svc` | Ben prefers s6 tools directly |
| YAML `namespace:` on a service | Ignored with a warning in the catch-all log | containerd-only concept |
| How build-time work happens | One generic `linuxkit build` feature: an `init:` image can declare a build step (e.g. label `org.mobyproject.build-step=<command>`). After `linuxkit build` has assembled the full root filesystem (all `init:` layers plus the `/containers/onboot`, `/containers/services`, `/containers/onshutdown` bundles), it runs that command inside that image with the assembled tree mounted (e.g. at `/rootfs`), and the step's changes to the tree go into the final image. A non-zero exit fails the build with the step's stderr. `linuxkit/init` declares no step, so old manifests are unaffected. `init-s6`'s step (execline): fail if anything exists under `/rootfs/etc/init.d` or `/rootfs/etc/shutdown.d`; generate s6-rc source definitions for each onboot/onshutdown container and service from `/rootfs/containers/...`; `s6-rc-compile` them with the definitions under `/rootfs/usr/share/s6/sources` into `/rootfs/etc/s6-rc/compiled/current`. Exact label name, mount path and how output is captured are the builder's call | One small, s6-agnostic CLI feature covers both the init.d check and the compile, so the CLI needs no s6 knowledge and the change stays upstreamable. `linuxkit build` already runs containers for its output formats, so running one more is not new. Requires building the `linuxkit` CLI from this branch |
| Kernel module autoload | mdevd `mdev.conf` rule on `MODALIAS` calling `modprobe -b` | Replaces rc.init's modalias handling (`rc.init/main.go:156-161, 252-275`) |
| Failed onboot step | Boot continues, as today: the failure is logged and later onboot steps, containerd and services still start. Onboot oneshots are ordered but a failure must not block dependents (e.g. the `up` script logs and exits 0). Oneshots get no timeout beyond what the container itself does | Keeps a broken `dhcpcd` from leaving an EC2 instance unreachable; matches `runcInit` (`runc.go`) |
| Kernel usermode helper | Keep LinuxKit's `/sbin/usermode-helper` and keep `/sbin/mdev`, `/sbin/modprobe`, `/sbin/poweroff`, `/sbin/reboot` valid paths (the kernel config routes every helper through it, and it only allows those). With mdevd, no hotplug helper is registered, but `/sbin/poweroff` and `/sbin/reboot` must be s6-linux-init's | `pkg/init/usermode-helper.c` |

## Current system (for reference)

- Boot: kernel → `/init` (Go, copies initramfs to tmpfs, `switch_root`) → busybox `/sbin/init` → `inittab` `::sysinit:/bin/rc.init` → mounts, hotplug, clock, loopback, limits, hostname, resolv.conf → each `/etc/init.d/*` in order.
- `/etc/init.d` entries in stock images: `005-volumes` (`linuxkit/init`), `002-logging` (`linuxkit/memlogd`), `010-onboot` and `/etc/shutdown.d/010-onshutdown` (`linuxkit/runc`), `020-containerd` (`linuxkit/containerd`), `001-getty` (`linuxkit/getty`, in `init:` debug use). Each is a symlink to `/usr/bin/service` (multi-call by argv[0]) except getty's and memlogd's shell scripts.
- `service` (Go, `pkg/init/cmd/service`): `runcInit` runs onboot/onshutdown bundles with runc: `prepareFilesystem`, `runc create`, `prepareProcess` (network interfaces, `bindNS`, cgroups), `runc start`, wait, `runc delete`, `cleanup` (`runc.go:34-210`, `prepare.go`). `system-init` starts containerd, waits for its socket, deletes stale containers, then starts every `/containers/services/*` via containerd with the same prepare steps (`system_init.go:131-247`, `cmd.go:152-221`).
- Bundles are pre-unpacked at build time: `/containers/onboot/NNN-name/`, `/containers/services/name/`, `/containers/onshutdown/NNN-name/`, each with `config.json`, `rootfs`, and a runtime config read by `getRuntimeConfig`.
- Shutdown: `inittab` `::shutdown:/bin/rc.shutdown noop` and `::ctrlaltdel:/bin/rc.shutdown reboot`.

## Architecture

### Boot

1. `/init` (unchanged Go program from `pkg/init`, or a copy) does the initramfs copy and `switch_root` to `/sbin/init`.
2. `/sbin/init` is generated by `s6-linux-init-maker` at package build time. It mounts `/run` as tmpfs, starts `s6-svscan` as PID 1 with the catch-all logger, and runs `rc.init` (s6-linux-init's stage 2 hook).
3. Stage 2 (execline) does, in order:
   1. The early system setup `rc.init` does today: `/proc`, read-only remount of `/`, `/tmp`, `/var` (and the standard `/var` subdirectories), `/dev` (devtmpfs) with the standard nodes and symlinks, `/sys`, cgroups, clock, loopback, rlimits, hostname, `resolv.conf`. Builder's call whether this stays Go (reuse `rc.init` code, minus hotplug and init.d) or becomes execline; either way the end state must match today's `doMounts`, `doClock`, `doLoopback`, `doLimits`, `doHostname`, `doResolvConf`.
   2. `s6 system boot` (s6-frontend), which starts the default bundle from the precompiled database at `/etc/s6-rc/compiled/current`. Nothing is compiled at boot.

### s6 stack and s6-frontend

Built from skarnet.org source in a build stage of `pkg/init-s6` (decided with Ben), for amd64 and arm64:

| Package | Minimum version (s6-frontend 0.2.0.0 requirements) |
|---|---|
| skalibs | 2.16.0.0 |
| execline | 2.10.0.0 |
| s6 | 2.15.1.1 |
| s6-rc | 0.8.0.0 |
| s6-linux-init | 1.2.0.2 |
| mdevd | latest compatible with skalibs 2.16 (0.1.8.2 at time of writing) |
| s6-frontend | 0.2.0.0 |

- Pin exact versions and the sha256 of each release tarball in the Dockerfile; verify the checksum before building.
- Alpine's aports carry no patches for these packages, only configure flags (checked 2026-11-18), so upstream tarballs are equivalent. Reuse Alpine's skalibs sysdep flags where relevant (`--with-sysdep-devurandom=yes`, `--with-sysdep-posixspawnearlyreturn=no`, `--with-sysdep-procselfexe=/proc/self/exe`, `--with-sysdep-selectinfinite=yes`).
- Build s6-frontend **with** s6-linux-init support (Alpine builds it with `--disable-s6li`; don't copy that) and with util-linux support (`--enable-util-linux`).
- s6-frontend's only util-linux use is `column -ts/` for formatted output (`src/s6-frontend/s6-frontend.c:79-94`, `main_pretty_exec`). `init-s6` builds util-linux from kernel.org source (latest release, 2.42.4 at time of writing; pinned with sha256) in the same build stage and ships only `column` (static, `--disable-all-programs --enable-column` or equivalent). The rest of LinuxKit keeps the mirror's util-linux 2.41.
- Static vs shared linking is the builder's call; prefer static (`--enable-allstatic`) so the image doesn't need `libskarnet.so`.
- `linuxkit/alpine` is not rebuilt; the existing mirror (Alpine 3.22) provides the build toolchain and musl.

`/etc/s6.conf` (shipped by `init-s6`):

| Key | Value |
|---|---|
| `scandir` | `/run/service` (default) |
| `livedir` | `/run/s6-rc` (default) |
| `bootdb` | `/etc/s6-rc/compiled/current` (default; written at build time, read-only at runtime) |
| `repodir` | `/var/lib/s6-rc/repository` (default, on the `/var` tmpfs; `s6 set` changes last until reboot) |
| `storelist` | `/usr/share/s6/sources` (definitions shipped by `init-s6` and the `-s6` variant packages, plus the ones the build step generates from the manifest) |

### s6-rc service graph

| Name | Type | Depends on | Does |
|---|---|---|---|
| `mdevd` | longrun | (none) | `mdevd` with readiness notification, `-O` rebroadcast if useful |
| `mdevd-coldplug` | oneshot | `mdevd` | `mdevd-coldplug` |
| `volumes` | oneshot | `mdevd-coldplug` | Today's `volumeInitCmd` |
| `onboot-NNN-name` | oneshot, one per onboot container | previous onboot oneshot (first one: `volumes`) | Run that bundle with runc to completion (today's `runcInit` logic for one bundle). Output to a logger (see Logging) |
| `containerd` | longrun, only if the image contains containerd | last onboot oneshot | `containerd` in the foreground. Nothing else |
| `svc-name` | longrun, one per service | last onboot oneshot | The container runner (below) for that bundle |
| `getty` | longrun, only if the getty-s6 package is present | `mdevd-coldplug` | getty with normal login |
| `svc-name` needing containerd | longrun | `containerd` (ready) and last onboot oneshot | As `svc-name`. How a service declares the need (YAML field, image label, runtime config) is the builder's call; prefer a mechanism that needs no `linuxkit` CLI schema change if one exists |
| `default` | bundle | all of the above | |

Onboot oneshots run sequentially in manifest order, matching today. Services start in parallel, matching today. The only service-to-service dependency is on containerd, for services that declare it. containerd's readiness (socket accepting connections) must be signalled to s6 (e.g. `s6-notifyoncheck` with a socket check).

### Container runner for services

A new foreground subcommand of the existing Go `service` binary (or a new small Go binary in `pkg/init-s6`; builder's call), e.g. `service run <name>`:

1. `prepareFilesystem`, `runc create --bundle /containers/services/<name> <name>`, `prepareProcess` with the container PID, `runc start`.
2. Stay in the foreground until the container's init exits; exit with its status.
3. On SIGTERM from s6, `runc kill <name> TERM`, wait (bounded), then `runc kill <name> KILL`.
4. Always `runc delete` and `cleanup` before exiting, and at start (to clear a leftover container with the same name from a previous run).
5. Container stdout/stderr are the runner's own stdout/stderr, so they flow straight into s6's pipe to the service's `s6-log`.

The s6 `run` script is execline and execs the runner. The runner must be a direct child-chain process s6 can signal (subreaper as `runcInit` does today).

### Shutdown

Triggered by `s6-linux-init-shutdown` (or the `poweroff`/`reboot`/`halt` commands s6-linux-init provides), including:

- ACPI power button → `acpid` → `poweroff`. EC2 "Stop" sends this. Must result in a clean shutdown.
- `poweroff -f` (used by `linuxkit/poweroff` and 130 test cases) calls the reboot syscall directly; must keep working (it does not involve PID 1).

Order: bring down all s6-rc services (`s6-rc -da change`), then run each `onshutdown` bundle in order with runc, then s6-linux-init's stage 4 (kill, sync, unmount, power off/reboot). Busybox `poweroff`/`reboot` (which send busybox-specific signals to PID 1) must not be what's on `PATH` in the root filesystem; use s6-linux-init's.

### Logging

- Each longrun has an s6-log consumer: `s6-log -b T s1000000 n10 /var/log/<service>`.
- Onboot and onshutdown oneshots: their output must reach a log too (s6-rc oneshots' output goes to the catch-all logger by default). Builder's call between the catch-all log and per-oneshot directories under `/var/log/onboot/`, but the output must be readable after boot and must also appear on the console when `linuxkit.runc_console=1` is on the kernel command line (today's behaviour, used by the test suite).
- containerd: its own s6-log at `/var/log/containerd/`.

### Variant packages

| Package | Built from | Removes | Adds |
|---|---|---|---|
| `pkg/runc-s6` | `linuxkit/runc` | `/etc/init.d`, `/etc/shutdown.d` | (nothing; onboot/onshutdown handled by init-s6) |
| `pkg/containerd-s6` | `linuxkit/containerd` | `/etc/init.d` | s6-rc longrun definition for containerd, or a marker init-s6 detects |
| `pkg/getty-s6` | `linuxkit/getty` | `/etc/init.d` | s6 longrun with normal login (no `INSECURE=true`); motd updated to point at `s6-rc` and `runc list`/`runc exec` |
| `pkg/sshd-s6` | `linuxkit/sshd` | (none) | motd updated; bind mounts so `runc` and `s6-rc` work inside it |

Each variant: multi-stage; final stage `FROM scratch` with a single `COPY`; `build.yml` repeats any `config:` of the original (the label is not inherited). `scripts/update-component-sha.sh` already rewrites `FROM linuxkit/<image>:<hash>` lines in `*/Dockerfile`, so bumps of the originals flow to the variants.

### Example manifest

`examples/s6.yml` (new): `init:` = `linuxkit/init-s6`, `linuxkit/runc-s6`, `linuxkit/containerd-s6`, `linuxkit/ca-certificates`; `onboot:` = sysctl, dhcpcd; `services:` = getty or sshd, rngd. Plus `examples/platform-aws-s6.yml` equivalent of `examples/platform-aws.yml`.

## Verification

1. Local QEMU boot of `examples/s6.yml`: s6-svscan is PID 1; `s6-rc -a list` shows all services up; `runc list` shows service containers; `/var/log/<service>/current` has output with ISO 8601 timestamps; killing containerd (`kill -9`) results in a new containerd PID within ~1 s and running containers unaffected; killing a service's container init results in s6 restarting it.
2. The existing test suite's relevant cases (onboot ordering, format/mount, metadata, sysctl, poweroff-based pass/fail) run against an `init-s6` variant of their manifests. Builder picks the subset and how to parameterise.
3. `poweroff` from a shell results in onshutdown containers running and a clean power off.
4. The host root filesystem of the final image, and each `-s6` package image, contain no `/etc/init.d` or `/etc/shutdown.d` entries (check with `linuxkit build --format tar` or by inspecting the layers). Container root filesystems under `/containers/` are excluded.
5. EC2: a t3.micro booted from an `init-s6` AMI (Ben's account, ap-southeast-2) with an extra EBS volume attached; `/dev/disk/by-id/vol-…` exists and points at the right NVMe device; attach a second volume at runtime and its link appears; EC2 Stop shuts the instance down cleanly (onshutdown runs, visible in the console log).
6. Same EC2 check on an arm64 Graviton instance (e.g. t4g.micro).
7. `linuxkit build` of a manifest that pairs `init-s6` with the stock `linuxkit/containerd` (which ships `/etc/init.d/020-containerd`) fails with an error naming that file. The same manifest with `linuxkit/init` builds as before.
8. A service definition with a dependency cycle or a missing dependency makes `linuxkit build` fail, not the boot.

## Left to the builder

- Whether stage 2 system setup is Go (reusing `rc.init`) or execline.
- Where the container runner lives (subcommand of `service` vs new binary).
- Exact `/dev/disk/by-id` link names beyond the required `vol-…` form.
- Onboot/onshutdown log destination, within the constraints above.
- How init-s6 discovers containerd (presence of `/usr/bin/containerd` vs a marker file from `containerd-s6`).
- Test-suite subset and parameterisation.
- Order of implementation and PR slicing.
- Exact s6-linux-init mapping for `poweroff`/`halt`/`reboot` signals, and whether the stock `acpid` package needs an s6 variant to trigger a clean shutdown.

## Risks

- s6-linux-init expects to own `/run` early; `/init`'s `switch_root` and LinuxKit's assumptions about `/run` contents (e.g. `/run/config` from the metadata package, `/var/run` symlink) must still hold.
- runc `create`/`start` split with a foreground waiter: the known runc issue noted in `runc.go:206` (hang when waiting in a certain way) must be avoided.

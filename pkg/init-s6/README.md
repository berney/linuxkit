# init-s6

An alternative to `linuxkit/init` that uses the s6 stack instead of the
`/etc/init.d` scripts. It contains:

- skalibs, execline, s6, s6-rc, s6-linux-init, mdevd and s6-frontend, built
  from skarnet.org source and linked statically. The binaries are in `/bin`.
  s6-linux-init's `init`, `halt`, `poweroff`, `reboot`, `shutdown` and
  `telinit` are in `/sbin` and replace busybox's.
- `column` from util-linux, in `/usr/bin`. s6-frontend uses it to format output.
- `alpine-baselayout`, `busybox` and `musl` from `linuxkit/alpine`.
- `/init` and `/sbin/usermode-helper` from `linuxkit/init`.
- `/usr/bin/service` and `/bin/rc.init` (`/bin/rc.setup` links to it), built
  from a patched fork of `pkg/init` (see below).
- `/etc/s6.conf`, mdevd definitions in `/usr/share/s6/sources`, `/etc/mdev.conf`
  and `/lib/mdev/nvme-ebs`.

## Boot and shutdown

The Dockerfile runs `s6-linux-init-maker -1 -t 2 -p /usr/bin:/usr/sbin:/bin:/sbin -f skel`
into `/etc/s6-linux-init/current`; `skel/` holds the execline stage scripts.

- `/init` copies the initramfs to a tmpfs and execs `/sbin/init`, which mounts
  `/run` and runs `s6-svscan` as PID 1 with the catch-all logger
  (`/run/uncaught-logs`, also echoed to the console).
- `rc.init`: `/bin/rc.setup`, then `s6 system boot`, which starts the `default`
  bundle of the s6-rc database compiled at build time
  (`/etc/s6-rc/compiled/current`). `mdevd` and `mdevd-coldplug` are in it;
  `lk-volumes` and so the onboot containers wait for coldplug.
- `poweroff`/`reboot`/`halt` (not `-f`) ask PID 1 to shut down. `rc.shutdown`,
  like `linuxkit/init`, runs the onshutdown containers first, while every
  service (network, containerd, ...) is still up, then stops the services:
  1. `fuser -s -k -KILL /run/s6-rc/lock` kills any s6-rc still holding the
     lock, e.g. a boot transition hung on an onboot container or a service that
     never gets ready; otherwise the next steps would wait for it forever.
     SIGTERM would make it stop half-started services and is ignored while a
     oneshot hangs.
  2. `s6-rc -t 120000 -u change lk-onshutdown`: the generator makes each
     onshutdown container a oneshot `lk-onshutdown-<NNN-name>`, chained in
     manifest order, in the bundle `lk-onshutdown`, which is not in `default`.
     Each always succeeds, so one container failing does not stop the others.
     The step gives up after 120 s; the containers after a hung one are then
     skipped. `timeout -s KILL 125` also bounds the lock wait (not covered by
     `-t`) in the early-boot window where s6-rc takes the lock just after the
     `fuser` kill.
  3. `s6-rc -t 60000 -da change` stops every service, giving up after 60 s.
     It also logs "stopping" for the `lk-onshutdown-*` oneshots, which have no
     `down` script, so that is a no-op.

  s6-linux-init then kills the remaining processes, unmounts and powers off.
- `/lib/mdev/nvme-ebs`: for NVMe disks whose serial is an EBS volume id
  (`vol…`), `/dev/disk/by-id/vol-<id>` and
  `nvme-Amazon_Elastic_Block_Store_vol<id>` (`-part<N>` for partitions), on
  hot-attach too.

## Logs

`rc.setup` mounts `/var` (a tmpfs, with `/var/log`) before `s6 system boot`
starts anything, so every logger below can write there.

| Component | Log directory | Console |
|---|---|---|
| `mdevd` and what it runs for `/etc/mdev.conf` rules (`modprobe`, `/lib/mdev/nvme-ebs`), which inherit its stdout and stderr | `/var/log/mdevd` (longrun `mdevd-log`) | no |
| `mdevd-coldplug` | `/var/log/mdevd-coldplug` | `mdevd-coldplug: <line>` |
| `lk-volumes` (`service` as `volumes`) | `/var/log/volumes` | `volumes: <line>` |
| onboot / onshutdown container `<NNN-name>` | `/var/log/onboot/<NNN-name>`, `/var/log/onshutdown/<NNN-name>` | `<NNN-name>: <line>` |
| service container `<name>` | `/var/log/<name>` (longrun `lk-svc-<name>-log`) | no |
| anything else (s6-rc itself, s6-supervise warnings, other packages' oneshots) | catch-all `/run/uncaught-logs` | yes |

All use `s6-log -b -- T s1000000 n10 <dir>`: ISO 8601 timestamps in `current`,
10 archived files of up to 1 MB.

### Onboot and onshutdown

Each `lk-onboot-<NNN-name>` and `lk-onshutdown-<NNN-name>` oneshot pipes the
stdout and stderr of `service oneshot` (the container's output and its own
messages, such as the `oneshot <NNN-name>: from ...` line) into an `s6-log`
that lives as long as the container: `-b -- T s1000000 n10
/var/log/onboot/<NNN-name> p<NNN-name>: 1` (`/var/log/onshutdown/...` for
onshutdown). The log file `current` gets ISO 8601 timestamps and no prefix;
the copy on `s6-log`'s stdout goes to the console (through the catch-all
logger at boot, through `rc.shutdown` at shutdown) as `<NNN-name>: <line>`.
`linuxkit.runc_console=1` changes nothing for these: `service oneshot` always
writes the container's output to its own stdout/stderr. The up script execs
into `service oneshot` with `s6-log` as its child (`pipeline -w`), so the step
ends when the container does; a process the container leaves behind holding
its stdout keeps only that `s6-log` alive, and the next step may start before
`s6-log` has written the last lines.

`mdevd-coldplug` and `lk-volumes` work the same way, with their own
directory and prefix; `mdevd-coldplug` keeps its exit code, so a failed
coldplug still fails the transition before `lk-volumes`.

## The `service` and `rc.init` fork

`pkg/init` is never edited. `build.yml` `extra-sources` puts all of `pkg/init`
into the build context as `upstream/` (all of it, because the commands build
against its `go.mod` and `vendor/`, and `extra-sources` only takes
directories). The Dockerfile copies `fork/` (new files) over `upstream/cmd/`
and applies `patches/*/*.patch` with `patch -p1 --fuzz=0`; a patch that no
longer applies exactly fails the build. Additions:

- `service run [-stop-timeout 10s] <name>`: runs `/containers/services/<name>`
  in the foreground for an s6 longrun; SIGTERM → `runc kill TERM`, then `KILL`.
- `service oneshot <bundle-dir>`: runs one onboot/onshutdown bundle; always exits 0.
- `rc.setup`: `rc.init`'s mounts (without `/run`), clock, loopback, limits,
  hostname and resolv.conf; no hotplug and no `/etc/init.d`.

Package hash: a committed change under `pkg/init` changes the `init-s6` tag.
An uncommitted change under `pkg/init` does not (no `-dirty` suffix), yet the
build context uses the working tree, so commit `pkg/init` changes before
building `init-s6`.

## Versions

| Package | Version |
|---|---|
| skalibs | 2.16.0.0 |
| execline | 2.10.0.0 |
| s6 | 2.15.1.1 |
| s6-rc | 0.8.0.2 |
| s6-linux-init | 1.2.0.2 |
| mdevd | 0.1.8.2 |
| s6-frontend | 0.2.0.0 |
| util-linux (`column` only) | 2.42.4 |

## Bumping a version

1. Change the version in the `SHA256SUMS` list and in the matching `RUN cd <name>-<version>` line of the `Dockerfile`.
2. Get the new sha256:
   - skarnet.org packages publish it at `https://skarnet.org/software/<name>/<name>-<version>.tar.gz.sha256`.
   - util-linux publishes it in `sha256sums.asc` in the `https://www.kernel.org/pub/linux/utils/util-linux/v<major.minor>/` directory. Also update that directory in the download URL.
3. Check the dependency requirements in the new release's `INSTALL` file, especially s6-frontend's.
4. Update the table above.
5. Run `linuxkit pkg build --platforms linux/amd64,linux/arm64 pkg/init-s6`. The build fails if a checksum does not match.

# init-s6

An alternative to `linuxkit/init` that uses the s6 stack instead of the
`/etc/init.d` scripts. It contains:

- skalibs, execline, s6, s6-rc, s6-linux-init, mdevd and s6-frontend, built
  from skarnet.org source and linked statically. The binaries are in `/bin`.
  s6-linux-init's `halt`, `poweroff`, `reboot` and `shutdown` are in `/sbin`
  and replace busybox's.
- `column` from util-linux, in `/usr/bin`. s6-frontend uses it to format output.
- `alpine-baselayout`, `busybox` and `musl` from `linuxkit/alpine`.
- `/init` and `/sbin/usermode-helper` from `linuxkit/init`.
- `/usr/bin/service` and `/bin/rc.init` (`/bin/rc.setup` links to it), built
  from a patched fork of `pkg/init` (see below).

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

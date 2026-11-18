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

# getty-s6

`linuxkit/getty` for `linuxkit/init-s6`, used in `init:`: a login prompt (normal
login, no autologin) on every `console=<tty>[,<speed>]` of the kernel command line.

- `getty`: an s6-rc longrun that is an s6
  [instanced service](https://skarnet.org/software/s6/instances.html): a nested
  `s6-svscan` running one instance of `template/run` per tty. The Dockerfile
  generates it with `s6-instance-maker -r getty` (taken from `linuxkit/init-s6`)
  into `/usr/share/s6/sources/getty`. Stopping it stops every agetty.
- `template/run`: the instance; its name is the tty. It takes the speed from the
  first `console=<tty>` on `/proc/cmdline` (default 115200) and runs
  `agetty -L <speed> <tty> vt100` for `ttyS*`, `ttyAMA*`, `ttyUSB*` and `ttyMFD*`,
  `agetty 38400 <tty>` for `tty<N>`, else `agetty <speed> <tty> linux`.
- `getty-setup`: a oneshot in the `default` bundle that depends on `getty`. Up:
  bind-mounts `/etc/getty.shadow` (if any) on `/etc/shadow` (`/` is read-only), then
  `s6-instance-create /run/service/getty <tty>` for each `console=`, skipping
  duplicates and ttys whose `/dev/<tty>` is not a character device, and warning when
  the tty is not in `/etc/securetty`. Down: `s6-instance-delete` for every instance.
  It is a oneshot because `s6-instance-create` needs the instanced service already
  supervised and ready, which the dependency on `getty` guarantees.

Manage the instances with the s6 tools, e.g. from `/run/service`:
`s6-instance-list getty`, `s6-instance-status getty ttyS0`,
`s6-instance-control -r getty ttyS0` (restarts that agetty only).

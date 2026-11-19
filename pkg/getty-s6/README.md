# getty-s6

`linuxkit/getty` for `linuxkit/init-s6`, used in `init:`: a login prompt (normal
login, no autologin) on every `console=<tty>[,<speed>]` of the kernel command line.

- `getty`: an s6-rc longrun that is an s6
  [instanced service](https://skarnet.org/software/s6/instances.html): a nested
  `s6-svscan` running one instance of `template/run` per tty. The Dockerfile
  generates it with `s6-instance-maker -t 2 -L /var/log/getty -r getty/getty-log`
  (taken from `linuxkit/init-s6`) into `/usr/share/s6/sources/getty` and
  `getty-log`. Stopping it stops every agetty.
- `getty-log`: the `getty` pipeline's s6-log, in the `default` bundle. The nested
  `s6-svscan` runs with stderr on stdout, which every instance supervisor and
  `agetty` inherit (until agetty takes the tty as its stdio), so their messages,
  e.g. an agetty that cannot open its tty, go to `/var/log/getty/current` (ISO
  8601 timestamps) instead of the console's catch-all logger.
- `template/run`: the instance; its name is the tty. It takes the speed from the
  first `console=<tty>` on `/proc/cmdline` (default 115200) and runs
  `agetty -L <speed> <tty> vt100` for `ttyS*`, `ttyAMA*`, `ttyUSB*` and `ttyMFD*`,
  `agetty 38400 <tty>` for `tty<N>`, else `agetty <speed> <tty> linux`.
- `getty-setup`: a oneshot in the `default` bundle that depends on `getty`. Up:
  copies `/etc/getty.shadow` (if any) to `/run/getty/shadow` (mode 0600, last line
  newline-terminated, as musl requires) and bind-mounts that on `/etc/shadow` (`/` is
  read-only; a re-run does not bind twice), then
  `s6-instance-create -t 10000 /run/service/getty <tty>` for each `console=`, skipping
  duplicates and ttys whose `/dev/<tty>` is not a character device, and warning when
  the tty is not in `/etc/securetty`. `s6-instance-create` waits for the instance's
  supervisor (not for agetty), at most 10 s; on timeout it reports and the next
  tty is tried, and `getty-setup` still succeeds. Down: `s6-instance-delete` for
  every instance. Its own messages go to the catch-all logger (the console).
  It is a oneshot because `s6-instance-create` needs the instanced service already
  supervised and ready, which the dependency on `getty` guarantees.

Manage the instances with the s6 tools, e.g. from `/run/service`:
`s6-instance-list getty`, `s6-instance-status getty ttyS0`,
`s6-instance-control -r getty ttyS0` (restarts that agetty only).

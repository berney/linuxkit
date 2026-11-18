# containerd-s6

`linuxkit/containerd` for use with `linuxkit/init-s6`. It is the upstream
image without `/etc/init.d` and `/etc/shutdown.d`, squashed into one layer,
plus s6-rc source definitions:

- `containerd`: longrun, started after all onboot steps (`lk-onboot`), ready
  once `/run/containerd/containerd.sock` accepts connections. Services opt in
  to waiting for it with the annotation `org.linuxkit.s6.requires: containerd`.
- `containerd-log`: its logger, `s6-log` into `/var/log/containerd`.

Both are in the `default` bundle.

## `/etc/containerd/runtime-config.toml`

As with `linuxkit/init` (see [docs/faq.md](../../docs/faq.md)), the `cliopts`
key is honoured: its value is split on whitespace and appended to
containerd's command line.

The `stdout` and `stderr` keys are ignored: containerd's output always goes to
`/var/log/containerd` through `s6-log`.

# linuxkit/acpid for init-s6: the power button asks s6-linux-init to power off.
# busybox poweroff sends SIGUSR2 to PID 1, which s6-linux-init treats as halt;
# its poweroff signal is SIGUSR1. Squashed into one layer, without /etc/init.d
# and /etc/shutdown.d.
FROM linuxkit/acpid:a42051685d709b1007ff3138f19f8e01d33b4c44 AS upstream

FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS stage
COPY --from=upstream / /rootfs/
RUN rm -rf /rootfs/etc/init.d /rootfs/etc/shutdown.d
COPY --chown=0:0 --chmod=0755 power-button /rootfs/etc/acpi/PWRF/00000080

FROM scratch
ENTRYPOINT []
WORKDIR /
CMD ["/sbin/acpid", "-f", "-d"]
COPY --from=stage /rootfs/ /

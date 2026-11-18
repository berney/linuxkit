# linuxkit/sshd for init-s6: upstream image without /etc/init.d and /etc/shutdown.d,
# squashed into one layer so no lower layer still carries the init scripts.
FROM linuxkit/sshd:08e5d4a46603eff485d5d1b14001cc932a530858 AS upstream

FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS stage
COPY --from=upstream / /rootfs/
RUN rm -rf /rootfs/etc/init.d /rootfs/etc/shutdown.d
COPY --chown=0:0 etc/ /rootfs/etc/

FROM scratch
ENTRYPOINT []
WORKDIR /
CMD ["/sbin/tini", "-s", "/usr/bin/ssh.sh"]
COPY --from=stage /rootfs/ /

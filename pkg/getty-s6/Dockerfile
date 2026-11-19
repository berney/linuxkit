# linuxkit/getty for init-s6: upstream image without /etc/init.d and /etc/shutdown.d,
# squashed into one layer so no lower layer still carries the init scripts.
FROM linuxkit/getty:a86d74c8f89be8956330c3b115b0b1f2e09ef6e0 AS upstream
# for s6-instance-maker (static); its output only depends on the s6 version
FROM linuxkit/init-s6:5b400e14aa13bb34d96fafce370982b58559b1f0 AS s6

FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS stage
COPY --from=upstream / /rootfs/
RUN rm -rf /rootfs/etc/init.d /rootfs/etc/shutdown.d
# an init: image: must not replace init-s6's s6-linux-init commands or static column
RUN rm -f /rootfs/sbin/init /rootfs/sbin/halt /rootfs/sbin/poweroff /rootfs/sbin/reboot /rootfs/usr/bin/column
COPY --chown=0:0 usr/ /rootfs/usr/
COPY --chown=0:0 etc/ /rootfs/etc/
# the getty longrun: an s6 instanced service running template/ once per console (see getty-setup)
COPY --from=s6 /bin/s6-instance-maker /bin/
COPY template/ /template/
RUN s6-instance-maker -r getty /template /getty && cp -a /getty/getty /rootfs/usr/share/s6/sources/

FROM scratch
ENTRYPOINT ["/sbin/tini","-s","-v","--"]
WORKDIR /
CMD ["/usr/bin/rungetty.sh"]
COPY --from=stage /rootfs/ /

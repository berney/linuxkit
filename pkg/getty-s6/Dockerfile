# linuxkit/getty for init-s6: upstream image without /etc/init.d and /etc/shutdown.d,
# squashed into one layer so no lower layer still carries the init scripts.
FROM linuxkit/getty:a86d74c8f89be8956330c3b115b0b1f2e09ef6e0 AS upstream

FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS stage
COPY --from=upstream / /rootfs/
RUN rm -rf /rootfs/etc/init.d /rootfs/etc/shutdown.d
COPY --chown=0:0 usr/ /rootfs/usr/
COPY --chown=0:0 etc/ /rootfs/etc/

FROM scratch
ENTRYPOINT ["/sbin/tini","-s","-v","--"]
WORKDIR /
CMD ["/usr/bin/rungetty.sh"]
COPY --from=stage /rootfs/ /

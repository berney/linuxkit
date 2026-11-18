# linuxkit/containerd for init-s6: upstream image without /etc/init.d and /etc/shutdown.d,
# squashed into one layer so no lower layer still carries the init scripts.
FROM linuxkit/containerd:eb5daf20704109ea58abb38d2b808e0c3a7e3717 AS upstream

FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS stage
COPY --from=upstream / /rootfs/
RUN rm -rf /rootfs/etc/init.d /rootfs/etc/shutdown.d
COPY --chown=0:0 usr/ /rootfs/usr/

FROM scratch
ENTRYPOINT []
WORKDIR /
COPY --from=stage /rootfs/ /

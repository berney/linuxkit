# linuxkit/runc for init-s6: upstream image without /etc/init.d and /etc/shutdown.d,
# squashed into one layer so no lower layer still carries the init scripts.
FROM linuxkit/runc:9442aa234715e751a16144f1d4ae3fd1a00fd492 AS upstream

FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS stage
COPY --from=upstream / /rootfs/
RUN rm -rf /rootfs/etc/init.d /rootfs/etc/shutdown.d

FROM scratch
ENTRYPOINT []
WORKDIR /
COPY --from=stage /rootfs/ /

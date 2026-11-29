FROM docker.io/linuxkit/kernel-zfs-builtin:6.18.65-dev65 AS zfs
FROM docker.io/linuxkit/alpine:35b33c6b03c40e51046c3b053dd131a68a26c37a AS runtime
RUN apk add --no-cache util-linux libtirpc libuuid libblkid libcrypto3 zlib libgcc libintl && \
    rm -rf /mirror /go /Dockerfile
COPY --from=zfs /usr/local/ /usr/local/
COPY --from=zfs /sbin/mount.zfs /sbin/mount.zfs
COPY zpool-init.sh /zpool-init.sh
FROM scratch
COPY --from=runtime / /
ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ENTRYPOINT ["/bin/sh", "/zpool-init.sh"]

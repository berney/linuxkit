FROM docker.io/linuxkit/zpool-init:dev AS zi
FROM docker.io/linuxkit/alpine:35b33c6b03c40e51046c3b053dd131a68a26c37a AS runtime
RUN apk add --no-cache sgdisk dosfstools util-linux tar libtirpc libuuid libblkid libcrypto3 zlib libgcc libintl && rm -rf /mirror /go /Dockerfile
COPY --from=zi /usr/local/ /usr/local/
COPY --from=zi /sbin/mount.zfs /sbin/mount.zfs
COPY install.sh /install.sh
FROM scratch
COPY --from=runtime / /
ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ENTRYPOINT ["/bin/sh", "/install.sh"]

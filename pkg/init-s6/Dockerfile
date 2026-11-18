# Dockerfile to build linuxkit/init-s6 for linuxkit
FROM linuxkit/init:075ff447b68e23feef95589c90010a039533e5b5 AS init

FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS build
RUN apk add --no-cache build-base linux-headers xz curl

WORKDIR /src
# Tarball pins; bump with pkg/init-s6/README.md.
RUN printf '%s  %s\n' \
    90a3deda94a40d7d6a4495fe6feaf91c0185e0428d59cbd150a1a468741269aa skalibs-2.16.0.0.tar.gz \
    561be2ce578604644e2263a889bbdf4736e7980401ee88556a7f9017c166dbab execline-2.10.0.0.tar.gz \
    62080839eb5b04d51efd4ef6e7b43e29b5d0576efce9eb319ace32ea90c05931 s6-2.15.1.1.tar.gz \
    2fc0fcfe1e74b404b132a978eb316668c8bcdbc1104b3b0fe702a3d2d76caef5 s6-rc-0.8.0.2.tar.gz \
    6fad014da162c0c81924197c57d16e1a75c133b34a20e423431a1b741e907b1d s6-linux-init-1.2.0.2.tar.gz \
    ce1ae0149b6a57a34f608218fd6181aa6aa68135cac2f4d931b5b417b072e244 mdevd-0.1.8.2.tar.gz \
    4bce4e9bec8c1de9e3ee5ef764580421504a3c6303eff96997b69d1b89219536 s6-frontend-0.2.0.0.tar.gz \
    fbd62a100ab7bb8746ba0661255c3c48185b1e9021507c624da01fbc696330ec util-linux-2.42.4.tar.xz \
    > SHA256SUMS
RUN for f in $(cut -d' ' -f3 SHA256SUMS); do \
      case $f in \
        util-linux-*) url=https://www.kernel.org/pub/linux/utils/util-linux/v2.42/$f ;; \
        *) url=https://skarnet.org/software/${f%-*}/$f ;; \
      esac; \
      curl -fsSLO "$url" || exit 1; \
    done && \
    sha256sum -c SHA256SUMS && \
    for f in *.tar.*; do tar xf "$f" || exit 1; done

# skaware, in dependency order; headers, static libs and sysdeps stay in /out/usr for the next package.
ENV SKAWARE_FLAGS="--prefix=/usr --exec-prefix=/ --libexecdir=/bin --sysconfdir=/etc \
    --with-include=/out/usr/include --with-lib=/out/usr/lib --with-sysdeps=/out/usr/lib/skalibs/sysdeps \
    --enable-allstatic --enable-static-libc"
RUN cd skalibs-2.16.0.0 && ./configure --prefix=/usr --disable-shared \
      --with-sysdep-devurandom=yes --with-sysdep-posixspawnearlyreturn=no \
      --with-sysdep-procselfexe=/proc/self/exe --with-sysdep-selectinfinite=yes && \
    make -j$(nproc) && make DESTDIR=/out install
RUN cd execline-2.10.0.0 && ./configure $SKAWARE_FLAGS && make -j$(nproc) && make DESTDIR=/out install
RUN cd s6-2.15.1.1 && ./configure $SKAWARE_FLAGS && make -j$(nproc) && make DESTDIR=/out install
RUN cd s6-rc-0.8.0.2 && ./configure $SKAWARE_FLAGS && make -j$(nproc) && make DESTDIR=/out install
RUN cd s6-linux-init-1.2.0.2 && ./configure $SKAWARE_FLAGS --skeldir=/etc/s6-linux-init/skel && make -j$(nproc) && make DESTDIR=/out install
RUN cd mdevd-0.1.8.2 && ./configure $SKAWARE_FLAGS && make -j$(nproc) && make DESTDIR=/out install
RUN cd s6-frontend-0.2.0.0 && ./configure $SKAWARE_FLAGS --enable-util-linux && make -j$(nproc) && make DESTDIR=/out install

# util-linux: only column, for s6-frontend's formatted output. column can't be selected with
# --disable-all-programs, so configure everything and build just the column target.
RUN cd util-linux-2.42.4 && \
    ./configure --disable-shared --disable-nls --disable-liblastlog2 --disable-pam-lastlog2 \
      --without-python --without-ncursesw --without-ncurses --without-tinfo --without-readline \
      --without-systemd --without-udev && \
    make -j$(nproc) column LDFLAGS=-all-static && \
    mkdir -p /out-column/usr/bin && cp column /out-column/usr/bin/

# s6-linux-init: /etc/s6-linux-init/current from skel/ (execline), and its init, halt, poweroff,
# reboot, shutdown and telinit in /sbin, replacing busybox's. -1: catch-all log echoed to the
# console; -t 2: ISO 8601 timestamps; /sbin in PATH for mdev.conf's modprobe. No -d:
# rc.setup mounts /dev.
COPY skel/ /skel/
RUN mkdir -p /out-s6li/etc/s6-linux-init /out-s6li/sbin && \
    /out/bin/s6-linux-init-maker -1 -t 2 -p /usr/bin:/usr/sbin:/bin:/sbin -f /skel \
      /out-s6li/etc/s6-linux-init/current && \
    cp -a /out-s6li/etc/s6-linux-init/current/bin/. /out-s6li/sbin/

# service and rc.init: pkg/init's source (build.yml extra-sources) + fork/ files + patches/.
# A patch that no longer applies exactly (no fuzz) fails the build.
FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS fork
RUN apk add --no-cache go patch
COPY upstream/ /src/
COPY fork/ /src/cmd/
COPY patches/ /patches/
WORKDIR /src
RUN for p in /patches/*/*.patch; do patch -p1 --forward --batch --fuzz=0 < "$p" || exit 1; done
RUN CGO_ENABLED=0 go build -mod=vendor -ldflags "-s -w" -o /out/usr/bin/service ./cmd/service && \
    CGO_ENABLED=0 go build -mod=vendor -ldflags "-s -w" -o /out/bin/rc.init ./cmd/rc.init && \
    ln -s rc.init /out/bin/rc.setup

# lk-s6-gen: s6-rc sources from the assembled image, run by libexec/build-step.
FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS gen
RUN apk add --no-cache go
COPY cmd/lk-s6-gen/ /src/
WORKDIR /src
RUN CGO_ENABLED=0 go test ./... && \
    CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/usr/libexec/lk-s6/lk-s6-gen .
COPY libexec/build-step /out/usr/libexec/lk-s6/

FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS mirror
RUN mkdir -p /out/etc/apk && cp -r /etc/apk/* /out/etc/apk/
RUN apk add --no-cache --initdb -p /out alpine-baselayout busybox musl
# s6-linux-init provides these.
RUN rm /out/sbin/init /out/sbin/halt /out/sbin/poweroff /out/sbin/reboot

# Add /etc/ssl/certs so it can be bind-mounted into metadata package
RUN mkdir -p /out/etc/ssl/certs

# Remove cache residuals. We retain apk for SBOM tools
RUN rm -rf /out/var/cache

FROM scratch
ENTRYPOINT []
CMD []
WORKDIR /
COPY --from=mirror /out/ /
COPY --from=build /out/bin/ /bin/
COPY --from=build /out-s6li/ /
COPY --from=build /out-column/ /
COPY --from=init /init /
COPY --from=init /sbin/usermode-helper /sbin/
COPY --from=fork /out/ /
COPY --from=gen /out/ /
COPY --chown=0:0 etc/ /etc/
COPY --chown=0:0 lib/ /lib/
COPY --chown=0:0 usr/ /usr/
LABEL org.mobyproject.build-step='["/usr/libexec/lk-s6/build-step"]'

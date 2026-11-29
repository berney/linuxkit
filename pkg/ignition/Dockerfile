FROM golang:1.25-alpine AS build

RUN apk add --no-cache gcc musl-dev util-linux-dev util-linux-static libeconf-dev libeconf-static linux-headers git
WORKDIR /src
COPY systemd.go /tmp/systemd.go
RUN git clone --depth 1 --branch v2.28.0 https://github.com/coreos/ignition.git . \
	&& cp /tmp/systemd.go internal/systemd/systemd.go \
	&& sed -i '/func (s stage) waitForUdev(dev string) error {/a\\treturn nil' internal/exec/stages/disks/disks.go
ENV CGO_ENABLED=1 GOFLAGS=-mod=vendor CGO_LDFLAGS="-static -lblkid -leconf"
RUN go build -ldflags '-X github.com/coreos/ignition/v2/internal/version.Raw=v2.28.0' -o /out/ignition github.com/coreos/ignition/v2/internal

FROM linuxkit/alpine:7f3944798557de5518a56e3437d7ed982701f224 AS mirror

RUN mkdir -p /out/etc/apk && cp -r /etc/apk/* /out/etc/apk/
RUN apk add --no-cache --initdb -p /out \
	alpine-baselayout \
	busybox \
	e2fsprogs \
	musl \
	sgdisk \
	util-linux \
	&& true
RUN rm -rf /out/etc/apk /out/lib/apk /out/var/cache

FROM scratch
ENTRYPOINT []
CMD []
WORKDIR /
COPY --from=mirror /out/ /
COPY --from=build /out/ignition /usr/bin/ignition
COPY ignition.sh /usr/bin/ignition-run
ENTRYPOINT ["/usr/bin/ignition-run"]

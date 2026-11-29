# syntax=docker/dockerfile:1
FROM linuxkit/alpine:35b33c6b03c40e51046c3b053dd131a68a26c37a AS build
RUN apk add --no-cache build-base curl
ENV EARLYOOM_VERSION=1.9.0
# SHA256 of the GitHub tag archive for v1.9.0.
RUN <<-EOF
	set -e
	curl -fsSL -o /earlyoom.tar.gz https://github.com/rfjakob/earlyoom/archive/refs/tags/v${EARLYOOM_VERSION}.tar.gz
	echo "b2fe5e1e071a5a000b22fb9602c068fd69d09c057f0ba972dfc5d85daf464b2a  /earlyoom.tar.gz" | sha256sum -c -
	tar xzf /earlyoom.tar.gz -C /
	cd /earlyoom-${EARLYOOM_VERSION}
	make earlyoom VERSION=v${EARLYOOM_VERSION} LDFLAGS=-static
	strip earlyoom
	! readelf -l earlyoom | grep -q INTERP
	install -D -m 0755 earlyoom /out/usr/bin/earlyoom
EOF

# An init: image for init-s6: earlyoom runs on the host as an s6 longrun, not in a container,
# so it can see and kill any process and has no runtime of its own to page in under pressure.
FROM scratch
COPY --link --from=build /out/ /
COPY --link usr/ /usr/

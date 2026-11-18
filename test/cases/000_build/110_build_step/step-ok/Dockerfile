FROM alpine:3.20 AS build
RUN apk add --no-cache busybox-static

# scratch, so nothing but the step lands in the initrd on top of linuxkit/init
FROM scratch
COPY --from=build /bin/busybox.static /build-step/busybox
COPY step.sh /build-step/step.sh
LABEL org.mobyproject.build-step='["/build-step/step.sh"]'

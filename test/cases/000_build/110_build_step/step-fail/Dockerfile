FROM alpine:3.20 AS build
RUN apk add --no-cache busybox-static

FROM scratch
COPY --from=build /bin/busybox.static /build-step/busybox
COPY step.sh /build-step/step.sh
LABEL org.mobyproject.build-step='["/build-step/step.sh"]'

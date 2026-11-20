FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:4c9fe60190a2a3350ddc51de80d0224b8a6698d12bdfc999fee45ea9d6c46dbc AS build
RUN apk add --no-cache curl binutils file
WORKDIR /src
# v0.4.10 tag resolves to this commit; verify the immutable source archive.
RUN curl -fLsS https://codeload.github.com/goss-org/goss/tar.gz/3ff92c1224f06c3ee08a17bd58f03948d798b392 -o source.tar.gz && \
    echo '8c89797b90c054b28d53f0834ce62d9ec05e1495bca45a875077d9ae8d226ab1  source.tar.gz' | sha256sum -c - && \
    tar -xzf source.tar.gz --strip-components=1 && rm source.tar.gz
ARG TARGETARCH
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
RUN go mod download && go mod verify && \
    GOOS=linux GOARCH=$TARGETARCH go build -mod=readonly -trimpath \
    -ldflags='-s -w -X github.com/goss-org/goss/util.Version=v0.4.10' \
    -o /out/usr/bin/goss ./cmd/goss && \
    file /out/usr/bin/goss && \
    readelf -h /out/usr/bin/goss && \
    ! readelf -l /out/usr/bin/goss | grep INTERP && \
    ! readelf -d /out/usr/bin/goss | grep NEEDED
RUN mkdir -p /out/usr/share/doc/goss && cp LICENSE /out/usr/share/doc/goss/LICENSE
COPY --link goss/ /out/usr/share/goss/

FROM scratch
COPY --link --from=build /out/ /
ENTRYPOINT ["/usr/bin/goss"]
CMD ["--help"]

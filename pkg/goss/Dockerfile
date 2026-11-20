FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:4c9fe60190a2a3350ddc51de80d0224b8a6698d12bdfc999fee45ea9d6c46dbc AS build
RUN apk add --no-cache curl binutils file patch
WORKDIR /src
# v0.4.10 tag resolves to this commit; verify the immutable source archive.
RUN curl -fLsS https://codeload.github.com/goss-org/goss/tar.gz/3ff92c1224f06c3ee08a17bd58f03948d798b392 -o source.tar.gz && \
    echo '8c89797b90c054b28d53f0834ce62d9ec05e1495bca45a875077d9ae8d226ab1  source.tar.gz' | sha256sum -c - && \
    tar -xzf source.tar.gz --strip-components=1 && rm source.tar.gz
COPY --link patches/ /patches/
RUN patch -p1 --forward --batch --fuzz=0 < /patches/serve-cache.patch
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

# Explicit verification target; normal package builds do not run tests.
FROM build AS verify
RUN apk add --no-cache build-base
COPY --link test/cache_concurrency_test.go /src/cache_concurrency_test.go
RUN patch -p1 --reverse --batch --fuzz=0 < /patches/serve-cache.patch && \
    if go test -run '^TestServeConcurrentExpiry$' -count=1 . > /tmp/cache-red.log 2>&1; then cat /tmp/cache-red.log; exit 1; fi && \
    cat /tmp/cache-red.log && \
    grep -F 'cache refresh ran outside shared mutex' /tmp/cache-red.log && \
    patch -p1 --forward --batch --fuzz=0 < /patches/serve-cache.patch && \
    CGO_ENABLED=1 go test -race -run 'TestServe(Cache|ConcurrentExpiry)' -count=10 .

FROM scratch
COPY --link --from=build /out/ /
ENTRYPOINT ["/usr/bin/goss"]
CMD ["--help"]

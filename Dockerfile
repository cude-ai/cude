FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS web
WORKDIR /src
COPY package.json package-lock.json ./
COPY ui/package.json ui/package.json
RUN npm ci --no-fund --no-audit
COPY packages packages
COPY assets/brand assets/brand
COPY ui ui
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS builder
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY packages packages
COPY ui/embed.go ui/embed.go
COPY --from=web /src/ui/dist ui/dist
RUN mkdir -p /export/state/data /export/downloads && chmod 700 /export/state/data && \
    for os in linux darwin; do for arch in amd64 arm64; do \
    GOOS=$os GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "/export/downloads/cude-$os-$arch" ./cmd/cude || exit 1; \
    done; done && sed -n 's/^version=//p' internal/relay/manager.sh > /export/downloads/VERSION && \
    cd /export/downloads && sha256sum cude-* > SHA256SUMS
ARG TARGETARCH
RUN cp "/export/downloads/cude-linux-$TARGETARCH" /export/cude

FROM scratch
COPY LICENSE PERMISSIONS.md /licenses/cude/
COPY legal /licenses/third-party/
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /export/cude /cude
COPY --from=builder /export/downloads /downloads
COPY --from=builder --chown=10001:10001 /export/state /var/lib/cude
ENV HOME=/var/lib/cude
USER 10001:10001
EXPOSE 7341
ENTRYPOINT ["/cude"]
CMD ["hub", "--container", "--data", "/var/lib/cude/data"]

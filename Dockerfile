# Build on the host's platform and cross-compile: no emulation for other arches.
# Compiling gotd needs a few GB of RAM, so build in CI, not on a small VPS.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
ARG VERSION=dev TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /revanced-bot ./cmd/revanced-bot

FROM gcr.io/distroless/static
WORKDIR /app
COPY --from=build /revanced-bot /usr/local/bin/revanced-bot
# Runs as root so a bind-mounted ./data that Docker created root-owned is writable
# without chown; compose drops all capabilities and makes the rootfs read-only.
ENTRYPOINT ["/usr/local/bin/revanced-bot"]

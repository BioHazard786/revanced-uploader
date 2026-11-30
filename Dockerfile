FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /revanced-bot ./cmd/revanced-bot

FROM gcr.io/distroless/static
WORKDIR /app
COPY --from=build /revanced-bot /usr/local/bin/revanced-bot
# matches the owner of the existing ./data volume
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/revanced-bot"]

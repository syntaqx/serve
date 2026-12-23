FROM golang:1.27-alpine AS builder

ARG VERSION="0.0.0-docker"

RUN apk add --no-cache ca-certificates tzdata && update-ca-certificates

WORKDIR /src

COPY go.mod go.sum* ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/serve ./cmd/serve

FROM alpine:3.25

RUN adduser -S -D -H -h /app appuser
USER appuser

COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/serve /bin/serve

ENV PORT=8080
EXPOSE 8080

VOLUME ["/var/www"]

# Liveness probe against the auth-free health endpoint. The built-in
# subcommand reads the same SERVE_*/PORT config as the server, handles TLS,
# and needs no shell or wget in the image.
HEALTHCHECK --interval=30s --timeout=3s --start-period=2s --retries=3 \
  CMD ["serve", "healthcheck"]

CMD ["serve", "--dir", "/var/www"]

# syntax=docker/dockerfile:1

# -- Stage 1: Downloader
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS downloader
RUN apk add --no-cache ca-certificates tzdata

# -- Stage 2: Builder
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-w -s -X main.version=${VERSION}" -o /out/lldap-pocketid-sync ./cmd/lldap-pocketid-sync

# -- Stage 3: Final Image (minimal static distroless)
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
WORKDIR /
COPY --from=downloader /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=downloader /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=builder /out/lldap-pocketid-sync /app/lldap-pocketid-sync

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/app/lldap-pocketid-sync"]

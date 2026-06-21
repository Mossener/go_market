# syntax=docker/dockerfile:1

FROM golang:1.23-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/marketd \
    ./cmd/marketd

FROM alpine:3.20

RUN adduser -D -H -u 10001 appuser

WORKDIR /app

COPY --from=build /out/marketd /app/marketd

ENV HTTP_ADDR=:18080 \
    BUYBACK_RATIO=0.70 \
    TX_TIMEOUT=5s

EXPOSE 18080

USER appuser

ENTRYPOINT ["/app/marketd"]

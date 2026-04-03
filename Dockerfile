FROM golang:1.24-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /bin/nexus-proxy-for-trae ./cmd/proxy/

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata
RUN adduser -D -u 1000 appuser

COPY --from=builder /bin/nexus-proxy-for-trae /usr/local/bin/
COPY config.yaml /etc/nexus-proxy-for-trae/config.yaml

USER appuser
EXPOSE 8080

ENTRYPOINT ["nexus-proxy-for-trae"]
CMD ["-config", "/etc/nexus-proxy-for-trae/config.yaml"]

# Один образ со всеми бинарниками Go: registry, fusion, api, node-agent.
# Какой из них запустить, задаёт command в docker-compose.yml.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY gen gen
COPY internal internal
COPY cmd cmd
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

FROM alpine:3.20
# iproute2 — команда tc для имитации радиоканала (netem) на постах.
RUN apk add --no-cache iproute2 ca-certificates
COPY --from=build /out/ /usr/local/bin/
COPY deploy/netem.sh /usr/local/bin/netem.sh
ENTRYPOINT ["/usr/local/bin/netem.sh"]

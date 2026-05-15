FROM golang:1.25-alpine AS builder

WORKDIR /workspace

COPY go.mod ./
COPY src ./src

RUN CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/terminal-router ./src

FROM alpine:3.21

RUN addgroup -S terminal-router \
	&& adduser -S -G terminal-router terminal-router

COPY --from=builder /out/terminal-router /usr/local/bin/terminal-router

USER terminal-router:terminal-router
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/terminal-router"]

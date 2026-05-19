FROM golang:1.25-alpine AS builder

WORKDIR /workspace
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}

COPY go.mod go.sum ./
COPY src ./src

RUN CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/terminal-router ./src

FROM alpine:3.21

RUN addgroup -S -g 10001 terminal-router \
	&& adduser -S -D -H -u 10001 -G terminal-router terminal-router

COPY --from=builder /out/terminal-router /usr/local/bin/terminal-router

USER 10001:10001
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/terminal-router"]

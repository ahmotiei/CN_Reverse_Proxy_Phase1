FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
RUN CGO_ENABLED=0 go build -trimpath -o /out/proxy ./cmd/proxy && \
    CGO_ENABLED=0 go build -trimpath -o /out/backend ./cmd/backend

FROM alpine:3.23 AS proxy
RUN addgroup -S app && adduser -S -G app app && mkdir /logs && chown app:app /logs
COPY --from=build /out/proxy /usr/local/bin/reverse-proxy
USER app
ENTRYPOINT ["/usr/local/bin/reverse-proxy"]
CMD ["-config", "/etc/reverse-proxy/proxy.json", "-log", "/logs/proxy.jsonl"]

FROM alpine:3.23 AS backend
RUN addgroup -S app && adduser -S -G app app
COPY --from=build /out/backend /usr/local/bin/backend
USER app
ENTRYPOINT ["/usr/local/bin/backend"]

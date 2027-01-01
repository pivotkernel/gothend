# syntax=docker/dockerfile:1

# ─── Build ────────────────────────────────────────────────────────────────────
FROM golang:1.27-alpine AS builder

# Build context is the repository root: the example builds against the
# framework next to it through a go.mod replace. A generated service has no
# such replace and builds from its own directory — see `gothend new`.
WORKDIR /src

COPY go.mod go.sum ./
COPY examples/todo/go.mod examples/todo/go.sum examples/todo/
RUN cd examples/todo && go mod download

COPY . .

# Static binary: no cgo, symbol table and DWARF stripped.
RUN cd examples/todo && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /bin/api-binary ./cmd/todo

# ─── Runtime ──────────────────────────────────────────────────────────────────
FROM alpine:3.23

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S app && adduser -S app -G app && \
    mkdir -p /app/bin /app/scripts

WORKDIR /app

COPY --from=builder /bin/api-binary /bin/api-binary
COPY --from=builder /src/examples/todo/build/bin/entrypoint.sh /app/bin/entrypoint.sh
COPY --from=builder /src/examples/todo/build/scripts/ /app/scripts/

RUN chmod +x /app/bin/entrypoint.sh /app/scripts/*.sh

USER app

EXPOSE 3000 50051

ENTRYPOINT ["/app/bin/entrypoint.sh"]

CMD ["app:start"]

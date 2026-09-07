# syntax=docker/dockerfile:1

# ─── Build ────────────────────────────────────────────────────────────────────
FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Static binary: no cgo, symbol table and DWARF stripped.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /bin/api-binary ./cmd/api

# ─── Runtime ──────────────────────────────────────────────────────────────────
FROM alpine:3.23

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S app && adduser -S app -G app && \
    mkdir -p /app/bin /app/scripts

WORKDIR /app

COPY --from=builder /bin/api-binary /bin/api-binary
COPY --from=builder /src/build/bin/entrypoint.sh /app/bin/entrypoint.sh
COPY --from=builder /src/build/scripts/ /app/scripts/

RUN chmod +x /app/bin/entrypoint.sh /app/scripts/*.sh

USER app

EXPOSE 3000 50051

ENTRYPOINT ["/app/bin/entrypoint.sh"]

CMD ["app:start"]

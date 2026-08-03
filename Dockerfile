# Stage 1: Builder
FROM golang:1.26.4-alpine AS builder

ARG BUILDKIT_INLINE_CACHE=0

WORKDIR /app

COPY go.mod go.sum ./

COPY cmd ./cmd
COPY internal ./internal
COPY web ./web

RUN --mount=type=cache,target=/gocache \
    --mount=type=cache,target=/gomodcache \
    GOCACHE=/gocache \
    GOMODCACHE=/gomodcache \
    GOOS=linux GOARCH=amd64 \
    go build -ldflags="-w -s" -o /app/logservice ./cmd/

# Stage 2: Final image
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder --chown=nonroot:nonroot /app/logservice /logservice

EXPOSE 8080

ENTRYPOINT ["/logservice"]

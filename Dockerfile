# syntax=docker/dockerfile:1

FROM golang:1.23 as builder
ENV GOTOOLCHAIN=auto
WORKDIR /src
# Improve caching by copying go.mod and go.sum first
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

# Now copy the rest of the source
COPY . .

# Build binaries with build cache mounts for faster incremental builds
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/migrator ./cmd/migrator
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/ingest ./cmd/ingest
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/silver ./cmd/silver


FROM gcr.io/distroless/base-debian12
WORKDIR /app
COPY --from=builder /out/migrator /app/migrator
COPY --from=builder /out/ingest /app/ingest
COPY --from=builder /out/silver /app/silver

ENV BATCH_SIZE=1000 MAX_IN_FLIGHT=4 GOLD_MODE=single  DATABASE_DIALECT=postgres
#ENTRYPOINT ["/app/migrator"]

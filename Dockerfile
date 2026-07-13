# syntax=docker/dockerfile:1

# ---- build stage ---------------------------------------------------------
FROM golang:1.26-bookworm AS build
WORKDIR /src

# Cache dependencies first for fast incremental builds.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# Static, stripped binary; CGO off for a scratch-friendly artifact.
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath -ldflags="-s -w" \
    -o /out/marketflow ./cmd/marketflow

# ---- runtime stage -------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot AS runtime
WORKDIR /app
COPY --from=build /out/marketflow /app/marketflow

EXPOSE 8082
USER nonroot:nonroot
# distroless has no shell, so the HEALTHCHECK runs the binary's own --health probe.
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/app/marketflow", "--health"]
ENTRYPOINT ["/app/marketflow"]

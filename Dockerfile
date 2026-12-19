# ─── Stage 1: build a static binary ──────────────────────────────────────────
ARG TARGETOS=linux
ARG TARGETARCH
# The build always runs natively; Go cross-compiles for the target platform.
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY ./cmd ./cmd
COPY ./internal ./internal
COPY ./docs ./docs
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o server ./cmd

# ─── Stage 2: runtime ────────────────────────────────────────────────────────
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app && adduser -S app -G app
WORKDIR /app
COPY --from=builder /app/server .
COPY internal/pkg/config/config.yaml /app/config.yaml
# The Drosophila GAF that `load` imports into every data version.
COPY data/gaf /app/data/gaf
USER app
EXPOSE 8080
ENTRYPOINT ["./server", "-c", "/app/config.yaml"]
CMD ["api"]

# Build stage: compile the Go binary in a full Go image.
# The binary is statically linked (CGO_ENABLED=0) so it runs
# on scratch with zero runtime dependencies.
FROM golang:1.25-alpine AS builder

WORKDIR /build

# Copy dependency files first for Docker layer caching.
# go.mod and go.sum change rarely — this layer is cached across
# most builds, avoiding re-downloading dependencies every time.
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build.
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /vaultgate .

# Runtime stage: scratch image — no shell, no libc, no package manager.
# The final image contains only the binary and CA certificates.
#
# Image size comparison:
#   golang:1.25-alpine  ~300MB  (Go compiler, musl, shell, packages)
#   alpine:latest       ~7MB    (musl, busybox, apk)
#   scratch             ~0MB    (empty filesystem)
#   + our binary        ~8MB    (statically linked Go binary)
#   = final image       ~8MB
#
# Smaller image = faster pull, smaller attack surface, less CVE exposure.
FROM scratch

# CA certificates for TLS connections to downstream HTTPS services.
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Copy the binary.
COPY --from=builder /vaultgate /vaultgate

# Non-root user. scratch doesn't have /etc/passwd, but we can still
# set the UID. The Go binary doesn't need any OS user database.
USER 65534:65534

EXPOSE 8080

ENTRYPOINT ["/vaultgate"]

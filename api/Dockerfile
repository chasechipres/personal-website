# syntax=docker/dockerfile:1
# Image for the Go API. Build for the VM (ARM) from any machine:
#   docker buildx build --platform linux/arm64 -t chasechipres-api api/
# The build stage runs on the builder's own CPU and cross-compiles, so no emulation is needed.

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/api ./cmd/api

# distroless/static: no shell or package manager, runs as an unprivileged user.
FROM gcr.io/distroless/static-debian12:nonroot
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/chasechipres/personal-website" \
      org.opencontainers.image.revision="${VERSION}"
COPY --from=build /out/api /api
USER nonroot:nonroot
EXPOSE 8080
ENV API_ADDR=:8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/api", "-healthcheck"]
ENTRYPOINT ["/api"]

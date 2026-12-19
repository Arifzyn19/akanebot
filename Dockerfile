# Multi-stage, reproducible Linux image.
#   podman build -t akane .
# Cross-compilation is pinned so the build is cacheable and independent of
# the host platform.
FROM docker.io/library/golang:1.27 AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown
RUN go build -ldflags "-s -w \
      -X github.com/akane-bot/akane/internal/version.Version=${VERSION} \
      -X github.com/akane-bot/akane/internal/version.Commit=${COMMIT} \
      -X github.com/akane-bot/akane/internal/version.Date=${BUILD_DATE}" \
      -o /out/akane-server ./cmd/server && \
    go build -ldflags "-s -w" -o /out/akane ./cmd/akane

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/akane-server /out/akane /usr/local/bin/
# Config is mounted, never baked in: secrets come from the environment.
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/akane-server"]

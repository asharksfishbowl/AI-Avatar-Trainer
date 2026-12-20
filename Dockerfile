# syntax=docker/dockerfile:1

# --- Build ---
FROM golang:1.22.12-alpine AS build
WORKDIR /src

RUN --mount=type=bind,source=go.mod,target=go.mod \
    --mount=type=bind,source=go.sum,target=go.sum \
    --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/avatar-trainer ./cmd/server \
    && mkdir -p /out/data

# --- Runtime ---
FROM gcr.io/distroless/static-debian12:nonroot AS runtime
WORKDIR /app

COPY --from=build --link /out/avatar-trainer /app/avatar-trainer
COPY --from=build --link /src/web /app/web
# Named volumes inherit this ownership, so the nonroot user can write course data.
COPY --from=build --link --chown=65532:65532 /out/data /data

USER nonroot:nonroot
EXPOSE 8080
VOLUME ["/data"]

ENV HTTP_ADDR=:8080 \
    AVATAR_PROVIDER=both \
    DATA_DIR=/data

LABEL org.opencontainers.image.source="https://github.com/asharksfishbowl/AI-Avatar-Trainer" \
      org.opencontainers.image.title="AI Avatar Trainer" \
      org.opencontainers.image.description="Go control plane for Nuance Live + native/MetaHuman avatar training"

ENTRYPOINT ["/app/avatar-trainer"]

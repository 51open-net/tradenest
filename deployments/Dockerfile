# syntax=docker/dockerfile:1

# --------------------------------------------------
# Go dependencies
# --------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27-alpine3.24 AS go-deps

WORKDIR /src

COPY go.mod go.sum ./

RUN --mount=type=cache,id=gomod,target=/go/pkg/mod \
    go mod download

# --------------------------------------------------
# Development
# --------------------------------------------------
FROM go-deps AS development

COPY . .

CMD ["go", "tool", "gowatch"]

# --------------------------------------------------
# Web build
# --------------------------------------------------
FROM --platform=$BUILDPLATFORM node:22-alpine3.24 AS web-builder

WORKDIR /src/web

COPY web/package.json web/package-lock.json ./

RUN --mount=type=cache,id=npm-cache,target=/root/.npm \
    npm ci

COPY web/ ./

RUN npm run build

# --------------------------------------------------
# Go build
# --------------------------------------------------
FROM go-deps AS builder

ARG TARGETOS
ARG TARGETARCH

COPY . .

RUN --mount=type=cache,id=gomod,target=/go/pkg/mod \
    --mount=type=cache,id=gobuild,target=/root/.cache/go-build \
    mkdir -p /out && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build \
    -trimpath \
    -buildvcs=false \
    -ldflags="-s -w" \
    -o /out/tradenest \
    ./cmd

# --------------------------------------------------
# Runtime
# --------------------------------------------------
FROM alpine:3.24 AS runtime

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S tradenest \
    && adduser -S -G tradenest tradenest

COPY --from=builder /out/tradenest /usr/local/bin/tradenest
COPY --from=web-builder /src/web/dist /usr/share/tradenest/web

ENV TRADENEST_ADMIN_HOST=0.0.0.0 \
    TRADENEST_WEB_STATIC_DIR=/usr/share/tradenest/web

USER tradenest

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/tradenest"]

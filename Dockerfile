# syntax=docker/dockerfile:1.7
# The Banyan server image.
# The web and Go stages run on the build machine; Go cross-compiles for TARGETARCH, so an arm64 image needs no arm host.
FROM --platform=$BUILDPLATFORM oven/bun:1.4.4-alpine AS web
WORKDIR /src
COPY package.json bun.lock bunfig.toml ./
COPY apps/web/package.json apps/web/
COPY packages/api/package.json packages/api/
COPY packages/editor/package.json packages/editor/
COPY packages/database/package.json packages/database/
RUN bun install --frozen-lockfile --filter web
COPY packages/api/ packages/api/
COPY packages/editor/ packages/editor/
COPY packages/database/ packages/database/
COPY apps/web/ apps/web/
WORKDIR /src/apps/web
RUN bun run build

# The Go version of go.mod. The module download is its own layer: it changes only with go.mod and go.sum.
FROM --platform=$BUILDPLATFORM golang:1.27.3-alpine3.23 AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY server/ server/
COPY demo/ demo/
# The files that the Go packages outside server/ embed.
COPY apps/server/migrations/ apps/server/migrations/
COPY apps/web/embed.go apps/web/embed_none.go apps/web/
COPY --from=web /src/apps/web/dist/ apps/web/dist/
# schema_migrations records the version.
ARG BANYAN_VERSION TARGETOS TARGETARCH
RUN test -n "$BANYAN_VERSION" || { echo 'Set --build-arg BANYAN_VERSION=$(scripts/version.sh)' >&2; exit 1; }
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -tags webdist \
      -ldflags "-s -w -X main.version=$BANYAN_VERSION" -o /banyan ./server/cmd/banyan

FROM alpine:3.23
RUN apk add --no-cache bash ca-certificates tzdata sqlite \
    && mkdir -p /var/lib/banyan /var/backups/banyan \
    && chown -R 65532:65532 /var/lib/banyan /var/backups/banyan
COPY --from=server /banyan /banyan
# No BANYAN_TRUSTED_PROXIES default: production refuses to start until it lists the reverse proxy addresses.
# The HEALTHCHECK works without it: the health probes answer over plain HTTP.
ENV BANYAN_ENV=production \
    BANYAN_BIND=0.0.0.0 \
    BANYAN_DATABASE_PATH=/var/lib/banyan/banyan.sqlite \
    BANYAN_ATTACHMENTS_PATH=/var/lib/banyan/attachments \
    BANYAN_BACKUPS_PATH=/var/backups/banyan
USER 65532:65532
VOLUME ["/var/lib/banyan", "/var/backups/banyan"]
EXPOSE 8080 2525
HEALTHCHECK --interval=5s --timeout=3s --start-period=5s --retries=10 CMD ["/banyan", "healthcheck"]
ENTRYPOINT ["/banyan"]
CMD ["serve"]

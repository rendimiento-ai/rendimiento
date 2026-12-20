# The UI and the binary are built on the builder's own platform and the Go
# binary is cross-compiled, so an image for another architecture (the
# public arm64 + amd64 one) needs no emulation.
FROM --platform=$BUILDPLATFORM node:24-alpine AS ui
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY web/ ./
# Types and translations are checked here, so every image build checks the UI.
RUN npm run typecheck && npm run build

FROM --platform=$BUILDPLATFORM golang:1.27 AS build
WORKDIR /src
# The module and build caches stay on the BuildKit daemon between builds
# (cache mounts, not layers), so a change recompiles only what it touched
# and the image's cache export stays small.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=ui /web/dist ./web/dist
ARG GIT_SHA=""
# VERSION is a release's (the image workflow passes it for a tag); else the commit.
ARG VERSION=""
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=${VERSION:-${GIT_SHA:-dev}}" -o /out/rendimiento ./cmd/rendimiento

# The syntax merge of the integration queue (internal/platform/sintaxis.go),
# for the image's architecture: a static program, pinned by its sha256.
FROM --platform=$BUILDPLATFORM alpine/git:v2.56.1 AS mergiraf
ARG TARGETARCH
COPY hack/mergiraf.sh /mergiraf.sh
RUN sh /mergiraf.sh "$TARGETARCH" /out

# The internal publisher executes Git to update the approved refs atomically.
FROM alpine/git:v2.56.1
COPY --from=mergiraf /out/mergiraf /usr/local/bin/mergiraf
COPY --from=mergiraf /out/mergiraf.NOTICE /usr/share/licenses/mergiraf/NOTICE
COPY --from=build /out/rendimiento /rendimiento
USER 65532:65532
EXPOSE 8080 9090
ENTRYPOINT ["/rendimiento"]

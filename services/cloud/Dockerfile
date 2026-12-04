# Build context is the repository root (go.work needs all modules):
#   docker build -f services/cloud/Dockerfile -t clarae-cloud .
# The Web UI is built first and embedded into the binary (services/cloud/web-embed). It includes the vault
# workbench (ADR-0029), which needs two things the repository does not hold: the Wails bindings the UI is
# typed against (generated from the Go code) and the desktop core compiled to WebAssembly.

# 1. The Wails bindings (packages/workbench/wailsjs): TypeScript generated from the Go API by a Go program
# of this repository (ADR-0051, B-D3), so neither the Wails CLI nor cgo (GTK, WebKit) is needed.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine3.24@sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf AS bindings
RUN apk add --no-cache git ca-certificates
WORKDIR /src
COPY go.work go.work.sum ./
COPY shared/go/go.mod shared/go/go.sum shared/go/
COPY services/cloud/go.mod services/cloud/go.sum services/cloud/
COPY apps/desktop/go.mod apps/desktop/go.sum apps/desktop/
RUN cd apps/desktop && go mod download
COPY shared/ shared/
COPY apps/desktop/ apps/desktop/
# The generator writes <root>/packages/workbench/wailsjs; it does not need the desktop frontend build.
RUN mkdir -p packages/workbench && cd apps/desktop && CGO_ENABLED=0 go run ./internal/app/gen/bindings

# 2. The desktop core as WebAssembly (apps/desktop/cmd/clarae-core), run in a Web Worker by the browser, and the
# document engines as a second module (cmd/clarae-office, ADR-0074 §6), loaded lazily in a worker of its own.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine3.24@sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf AS wasm
WORKDIR /src
COPY go.work go.work.sum ./
COPY shared/go/go.mod shared/go/go.sum shared/go/
COPY services/cloud/go.mod services/cloud/go.sum services/cloud/
COPY apps/desktop/go.mod apps/desktop/go.sum apps/desktop/
RUN cd apps/desktop && go mod download
COPY shared/ shared/
COPY apps/desktop/ apps/desktop/
ARG VERSION=dev
RUN mkdir -p /out && cd apps/desktop \
    && GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" -o /out/clarae-core.wasm ./cmd/clarae-core \
    && GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o /out/clarae-office.wasm ./cmd/clarae-office \
    && cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" /out/wasm_exec.js

# 3. The Web UI: the console and the vault workbench.
FROM --platform=$BUILDPLATFORM node:24.22.2-alpine3.24@sha256:8a32c8cf649a49915a66e81e7a609223c708d0adabf288ee3f4077d765542f85 AS web
WORKDIR /src
RUN corepack enable
COPY package.json yarn.lock .yarnrc.yml tsconfig.base.json ./
COPY web web
COPY packages packages
COPY --from=bindings /src/packages/workbench/wailsjs packages/workbench/wailsjs
COPY --from=wasm /out/ build/wasm/
# The admin console validates configuration profiles against the shared JSON Schema.
COPY api/config-profile.schema.json api/config-profile.schema.json
# The two checks of a release build (scripts/release/check-*.sh, plain sh): the front end build switches
# (AI, collaboration, test doubles) must not be set in this stage, and no collaboration code may be in what is built,
# which must have the Milkdown editor.
COPY scripts/release/check-editor-switches.sh scripts/release/check-dist.sh scripts/release/
# yarn needs the manifest of every workspace to resolve the lockfile; only the web app is installed.
COPY apps/desktop/frontend/package.json apps/desktop/frontend/package.json
COPY shared/conformance/ts/package.json shared/conformance/ts/package.json
RUN yarn workspaces focus @clarae/web
ARG VERSION=dev
RUN sh scripts/release/check-editor-switches.sh \
    && CLARAE_VERSION=${VERSION} yarn workspace @clarae/web run build \
    && sh scripts/release/check-dist.sh web/dist

# 4. The cloud binary, with the Web UI embedded. It runs on the build machine and cross-compiles for the
# target (CGO is off), so a multi-arch image needs no emulation: the Go compiler is the same speed for both.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine3.24@sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.work go.work.sum ./
COPY shared/go/go.mod shared/go/go.sum shared/go/
COPY services/cloud/go.mod services/cloud/go.sum services/cloud/
COPY apps/desktop/go.mod apps/desktop/go.sum apps/desktop/
RUN cd services/cloud && go mod download
COPY shared/ shared/
COPY services/cloud/ services/cloud/
COPY --from=web /src/web/dist/ services/cloud/web-embed/dist/
COPY apps/desktop/go.mod apps/desktop/go.sum apps/desktop/
ARG VERSION=dev
RUN cd services/cloud && CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -trimpath \
    -ldflags "-s -w -X main.Version=${VERSION}" -o /out/clarae-cloud ./cmd/clarae-cloud

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/clarae-cloud /clarae-cloud
USER nonroot:nonroot
# 18083: internal listener of --role=worker (/metrics, /healthz, /readyz).
EXPOSE 18081 18082 18083
ENV LISTEN_ADDR=0.0.0.0:18081 GRPC_LISTEN_ADDR=0.0.0.0:18082 METRICS_LISTEN_ADDR=0.0.0.0:18083
ENTRYPOINT ["/clarae-cloud"]
CMD ["--role=all"]

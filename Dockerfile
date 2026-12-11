# syntax=docker/dockerfile:1
# Local / CI image: compile inside Docker (e.g. make docker-build, docker compose).
# Release images: GoReleaser builds static binaries, then Dockerfile.release packages them.
# Multi-arch: docker buildx build --platform linux/amd64,linux/arm64 -t groot:local .
# Makefile passes APP_VERSION, GIT_COMMIT, GIT_BRANCH, BUILD_DATE from VERSION, git, and date.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS builder
# Pin module proxy so builds do not inherit a broken or empty GOPROXY from the host/BuildKit environment.
ENV GOPROXY=https://proxy.golang.org,direct
ENV GOSUMDB=sum.golang.org
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG APP_VERSION=0.0.0
ARG GIT_COMMIT=unknown
ARG GIT_BRANCH=unknown
ARG BUILD_DATE=unknown
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
	-ldflags="-s -w -X main.version=${APP_VERSION} -X main.commit=${GIT_COMMIT} -X main.branch=${GIT_BRANCH} -X main.buildDate=${BUILD_DATE}" \
	-o /out/groot ./cmd/groot

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
WORKDIR /app
COPY --from=builder /out/groot /app/groot
COPY configs/groot.yml.sample /app/groot.yml.sample
USER nonroot:nonroot
ENTRYPOINT ["/app/groot"]
CMD ["--help"]

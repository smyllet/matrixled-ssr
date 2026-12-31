# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

# Go cross-compiles on the platform of the builder and the final stage only
# copies: an arm64 image needs no emulation.

FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH
# Reported to the platform. Set by the CI, from the git tag or the commit.
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
  -ldflags="-s -w -X main.version=$VERSION" -o /renderer ./cmd/renderer
RUN mkdir /state

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
ENV RENDERER_LISTEN_ADDR=0.0.0.0:8889 RENDERER_STATE_FILE=/var/lib/matrixled-renderer/state.json
COPY --from=build /renderer /usr/local/bin/renderer
# A new volume mounted here takes the owner of this folder. Mount the folder and
# not the file, which the renderer replaces on each write.
COPY --from=build --chown=65532:65532 --chmod=700 /state /var/lib/matrixled-renderer
EXPOSE 8889
ENTRYPOINT ["/usr/local/bin/renderer"]

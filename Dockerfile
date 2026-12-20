# SPDX-License-Identifier: GPL-2.0-only
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS=linux
ARG TARGETARCH
ARG VERSION=1.0.0
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd ./cmd
COPY internal ./internal
COPY tools/build ./tools/build
RUN apk add --no-cache libarchive-tools
RUN go run ./tools/build -os "$TARGETOS" -arch "$TARGETARCH" -version "$VERSION" -out /ps4-server -license-out /7zip-license.txt

# Prepare architecture-independent files on the builder's CPU. The target stage
# executes no RUN commands, so amd64/arm64 image builds do not require emulation.
FROM --platform=$BUILDPLATFORM alpine:3.23 AS runtime-files
RUN apk add --no-cache ca-certificates && addgroup -g 10001 ps4 && adduser -D -u 10001 -G ps4 ps4 && mkdir /data /packages

FROM alpine:3.23
COPY --from=runtime-files /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=runtime-files /etc/passwd /etc/group /etc/
COPY --from=runtime-files --chown=10001:10001 /data /data
COPY --from=runtime-files /packages /packages
COPY --from=build /ps4-server /usr/local/bin/ps4-server
COPY --from=build /7zip-license.txt /usr/local/share/licenses/7zip/License.txt
USER 10001:10001
WORKDIR /data
ENV PS4_CONFIG_PATH=/data/config.json PS4_DATA_DIR=/data PS4_LISTEN=:8080
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=6s --start-period=10s CMD ["/usr/local/bin/ps4-server", "health"]
ENTRYPOINT ["/usr/local/bin/ps4-server"]

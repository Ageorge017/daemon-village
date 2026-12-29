FROM --platform=$BUILDPLATFORM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /daemonvillage ./cmd/daemonvillage
RUN mkdir -p /rootfs/data
# The program contains parts of Go, whose license must travel with it.
RUN mkdir /licenses && cp LICENSE /licenses/daemon-village && cp "$(go env GOROOT)/LICENSE" /licenses/go

FROM scratch
# Certificates let it verify an https Beszel address.
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /daemonvillage /daemonvillage
COPY --from=build /licenses /licenses
# An empty /data that the non-root user owns. A new named volume copies this.
COPY --from=build --chown=65534:65534 /rootfs/ /
USER 65534:65534
EXPOSE 8390
ENTRYPOINT ["/daemonvillage", "--listen", "0.0.0.0:8390", "--data", "/data"]

# ghostlistener: the dashboard is built first, then embedded in a static Go binary.
FROM --platform=$BUILDPLATFORM node:25-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26.11-alpine AS go
ARG TARGETOS TARGETARCH
# Set by the release workflow to the tag, such as v1.2.3. "dev" turns off the
# dashboard's new-version check.
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY web/embed.go ./web/
COPY --from=web /src/web/build ./web/build
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/ghostlistener ./cmd/ghostlistener \
 && mkdir /out/data

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=go /out/ghostlistener /ghostlistener
# A named volume mounted here starts out owned by the nonroot user.
COPY --from=go --chown=nonroot:nonroot /out/data /data
ENV GHOST_STATE_DIR=/data
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/ghostlistener"]

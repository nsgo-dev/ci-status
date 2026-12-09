ARG GO_IMAGE=mirror.gcr.io/library/golang:1.27.4-alpine
ARG RUNTIME_IMAGE=mirror.gcr.io/library/alpine:3.22

FROM ${GO_IMAGE} AS web
WORKDIR /src/web
COPY web/go.mod web/go.sum ./
RUN go mod download
COPY web/ ./
RUN go tool nsgo build -target web && mkdir /site && cp -R dist/ci-status-*-web/. /site/

FROM ${GO_IMAGE} AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/server ./cmd/server && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/sync ./cmd/sync

FROM ${RUNTIME_IMAGE}
RUN apk add --no-cache ca-certificates
COPY --from=server /out/server /usr/local/bin/ci-status
COPY --from=server /out/sync /usr/local/bin/ci-status-sync
COPY --from=web /site /srv/web
ENV WEB_DIR=/srv/web
EXPOSE 8099
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/ci-status"]

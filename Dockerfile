# syntax=docker/dockerfile:1.10
FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS dashboard
WORKDIR /web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN --mount=type=secret,id=npm_token,required=true \
    --mount=type=tmpfs,target=/run/npm \
    printf '//npm.pkg.github.com/:_authToken=%s\n' "$(cat /run/secrets/npm_token)" > /run/npm/npmrc && \
    npm ci --userconfig=/run/npm/npmrc --ignore-scripts --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm AS server
WORKDIR /src
COPY go.mod go.sum account.go pairing.go members.go activity.go alerts.go history.go limits.go cluster.go database.go pool.go outbox.go factory.go hooks.go project_scan.go projects.go tasks.go supervision.go server.go stream.go controlplane.go ./
ARG TARGETOS TARGETARCH
ARG REVISION=development
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -tags controlplane -trimpath -ldflags="-s -w -X main.buildRevision=$REVISION" -o /out/synaxis .

FROM alpine:3.23
WORKDIR /app
COPY --from=server /out/synaxis /usr/local/bin/synaxis
COPY --from=dashboard /web/dist ./web/dist
RUN mkdir /data && chown 65532:65532 /data
ENV SYNAXIS_HISTORY_DIR=/data
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/livez || exit 1
ENTRYPOINT ["/usr/local/bin/synaxis"]
CMD ["-listen", "0.0.0.0:8080"]

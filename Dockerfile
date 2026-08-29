# Build the portal separately so the Go binary embeds the production assets.
FROM node:22-bookworm AS web-build
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26.5-bookworm AS go-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY --from=web-build /src/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/trackd ./cmd/trackd

# No model or project data is baked into this stage. Both live in /data.
FROM gcr.io/distroless/static-debian12:nonroot
ARG VERSION=dev
ARG REVISION=unknown
ARG CREATED=unknown
LABEL org.opencontainers.image.title="trackd" \
      org.opencontainers.image.description="A private, local-first workspace for issues, notes, files, and AI coding agents." \
      org.opencontainers.image.source="https://github.com/manua/track-mcp" \
      org.opencontainers.image.url="https://github.com/manua/track-mcp" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.created="${CREATED}"
WORKDIR /data
COPY --from=go-build /out/trackd /usr/local/bin/trackd
VOLUME ["/data"]
EXPOSE 9483
ENTRYPOINT ["/usr/local/bin/trackd"]
CMD ["--listen", "0.0.0.0:9483", "--data-dir", "/data/.trackd", "--mcp-allow-remote"]
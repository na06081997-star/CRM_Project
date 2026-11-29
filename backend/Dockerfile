# Build context is the repository root (docker-compose.yml): the image bakes in
# VERSION and the branch/commit read from .git, without installing git
# (internal/release). backend/Dockerfile.dockerignore keeps the context small.
FROM golang:1.23-alpine AS build
WORKDIR /src
RUN apk add --no-cache tzdata ca-certificates
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY VERSION /tmp/VERSION
COPY backend/go.mod .gi[t] /tmp/git/
RUN ref=""; sha=""; version=$(tr -cd '0-9.' < /tmp/VERSION); \
    if [ -f /tmp/git/HEAD ]; then \
      head=$(cat /tmp/git/HEAD); \
      case "$head" in \
        "ref: "*) ref=$(printf %s "${head#ref: refs/heads/}" | tr -cd 'A-Za-z0-9._/-' | sed 's/\.\.//g'); \
          if [ -f "/tmp/git/refs/heads/$ref" ]; then sha=$(cat "/tmp/git/refs/heads/$ref"); \
          elif [ -f /tmp/git/packed-refs ]; then sha=$(grep " refs/heads/$ref\$" /tmp/git/packed-refs | cut -d' ' -f1); fi ;; \
        *) sha=$head ;; \
      esac; \
    fi; \
    sha=$(printf %s "$sha" | tr -cd 'a-f0-9'); \
    echo "version=$version ref=$ref sha=$sha"; \
    CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$version -X main.ref=$ref -X main.sha=$sha -X main.builtAt=$(date -u +%Y-%m-%dT%H:%M:%SZ)" -o /out/server ./cmd/server; \
    rm -rf /tmp/git /tmp/VERSION

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=build /out/server /app/server
ENV TZ=Asia/Jerusalem HTTP_ADDR=:8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/server"]

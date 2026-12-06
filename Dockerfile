# syntax=docker/dockerfile:1

# Frontend assets. Vite reads every module's pages, so it needs the whole tree.
FROM node:22-bookworm-slim AS assets
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY . .
RUN npm run build

# One static binary with every module, migration, seeder, and view compiled in.
FROM golang:1.27-bookworm AS server
# The image workflows set these; the About and updates page shows them.
ARG TRADEHALL_COMMIT=""
ARG TRADEHALL_BUILD=""
WORKDIR /app
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X tradehall/updates.commit=${TRADEHALL_COMMIT} -X tradehall/updates.build=${TRADEHALL_BUILD}" \
    -o /usr/local/bin/tradehall .

# PostgreSQL's client tools for backups. pg_dump refuses a server newer than itself and handles
# every older one, so ship the newest major. Only the three tools and the libraries they load are
# copied, into /opt/postgresql, so they can't clash with the runtime image's own libraries.
FROM postgres:19-bookworm AS postgres-client
RUN set -eu; \
    mkdir -p /out/bin /out/lib; \
    for tool in pg_dump pg_restore psql; do cp "/usr/lib/postgresql/19/bin/$tool" /out/bin/; done; \
    ldd /out/bin/* | awk '/=> \// { print $3 }' | sort -u \
        | grep -Ev '/(libc|libm|libdl|libpthread|librt|libresolv|ld-linux[^/]*)\.so' \
        | xargs -I{} cp -L {} /out/lib/; \
    for tool in pg_dump pg_restore psql; do \
        printf '#!/bin/sh\nLD_LIBRARY_PATH=/opt/postgresql/lib exec /opt/postgresql/bin/%s "$@"\n' "$tool" > "/out/$tool"; \
        chmod +x "/out/$tool"; \
    done

FROM debian:bookworm-slim
WORKDIR /app
COPY --from=postgres-client /out/bin /opt/postgresql/bin
COPY --from=postgres-client /out/lib /opt/postgresql/lib
COPY --from=postgres-client /out/pg_dump /out/pg_restore /out/psql /usr/local/bin/
# Root certificates for Stripe and the Claude API, from the build image rather than apt.
COPY --from=server /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=server /usr/local/bin/tradehall /usr/local/bin/tradehall
COPY --from=assets /app/public ./public
COPY .env.example ./.env.example
COPY docker/entrypoint.sh /usr/local/bin/entrypoint
RUN mkdir -p storage/app storage/logs && chmod +x /usr/local/bin/entrypoint

ENV APP_ENV=production \
    APP_DEBUG=false \
    LOG_CHANNEL=stderr \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8000

EXPOSE 8000
HEALTHCHECK --interval=5s --timeout=3s --start-period=10s --retries=60 \
    CMD ["bash", "-c", "exec 3<>/dev/tcp/127.0.0.1/8000 && printf 'GET /up HTTP/1.0\\r\\n\\r\\n' >&3 && head -1 <&3 | grep -q ' 200 '"]
ENTRYPOINT ["entrypoint"]
CMD ["serve"]

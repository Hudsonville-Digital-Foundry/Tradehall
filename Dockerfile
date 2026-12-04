# syntax=docker/dockerfile:1

# Frontend assets. Vite reads every module's pages, so it needs the whole tree.
FROM node:22-bookworm-slim AS assets
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY . .
RUN npm run build

FROM rust:1-slim-bookworm AS server
# The image workflows set these; build.rs bakes them in for the About and updates page.
ARG TRADEHALL_COMMIT=""
ARG TRADEHALL_BUILD=""
ENV TRADEHALL_COMMIT=$TRADEHALL_COMMIT \
    TRADEHALL_BUILD=$TRADEHALL_BUILD
WORKDIR /app
COPY . .
RUN --mount=type=cache,target=/usr/local/cargo/registry \
    --mount=type=cache,target=/app/target \
    cargo build --release --locked && cp target/release/tradehall /usr/local/bin/tradehall

FROM debian:bookworm-slim
WORKDIR /app
# Root certificates for Stripe and the Claude API, from the build image rather than apt.
COPY --from=server /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=server /usr/local/bin/tradehall /usr/local/bin/tradehall
COPY --from=assets /app/public ./public
COPY resources/views ./resources/views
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

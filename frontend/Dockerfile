FROM --platform=$BUILDPLATFORM node:24-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . ./
RUN npm run build
ARG BUILDPLATFORM
ARG TARGETPLATFORM
RUN if [ "$BUILDPLATFORM" != "$TARGETPLATFORM" ]; then node check-portable-output.mjs; fi

FROM node:24-alpine
ENV HOST=0.0.0.0 NITRO_HOST=0.0.0.0 PORT=3000 NITRO_PORT=3000 NITRO_SHUTDOWN_TIMEOUT=15000 NODE_ENV=production
WORKDIR /app
COPY --from=build --chown=65532:65532 /app/.output ./
USER 65532:65532
EXPOSE 3000
STOPSIGNAL SIGTERM
# Keep the public Host header across login and setup redirects.
HEALTHCHECK --interval=10s --timeout=3s --start-period=30s --retries=3 CMD \
    canonical_host=$(node -p 'new URL(process.env.PUBLIC_ORIGIN).host') && \
    wget -q -T 2 -O /dev/null --header "Host: $canonical_host" "http://127.0.0.1:${PORT:-3000}/"
CMD ["node", "server/index.mjs"]

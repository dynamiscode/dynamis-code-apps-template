FROM node:24-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . ./
RUN npm run build

FROM node:24-alpine
ENV HOST=0.0.0.0 NITRO_HOST=0.0.0.0 PORT=3000 NITRO_PORT=3000 NITRO_SHUTDOWN_TIMEOUT=15000 NODE_ENV=production
WORKDIR /app
COPY --from=build --chown=65532:65532 /app/.output ./
USER 65532:65532
EXPOSE 3000
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=10s --timeout=3s --start-period=30s --retries=3 CMD node -e 'process.env.NODE_TLS_REJECT_UNAUTHORIZED="0"; const scheme = process.env.NITRO_SSL_CERT && process.env.NITRO_SSL_KEY ? "https" : "http"; fetch(`${scheme}://127.0.0.1:${process.env.PORT || 3000}/`, { headers: { host: new URL(process.env.PUBLIC_ORIGIN).host }, signal: AbortSignal.timeout(2000) }).then(r => process.exit(r.ok ? 0 : 1)).catch(() => process.exit(1))'
CMD ["node", "server/index.mjs"]

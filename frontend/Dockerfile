FROM --platform=$BUILDPLATFORM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f AS build
WORKDIR /app/frontend
COPY package.json package-lock.json ./
RUN npm ci
COPY . ./
RUN npm run build
ARG BUILDPLATFORM
ARG TARGETPLATFORM
RUN if [ "$BUILDPLATFORM" != "$TARGETPLATFORM" ]; then node check-portable-output.mjs; fi

FROM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f
ENV HOST=0.0.0.0 NITRO_HOST=0.0.0.0 PORT=3000 NITRO_PORT=3000 NITRO_SHUTDOWN_TIMEOUT=15000 NODE_ENV=production
WORKDIR /app
COPY --from=build --chown=65532:65532 /app/frontend/.output ./
USER 65532:65532
EXPOSE 3000
STOPSIGNAL SIGTERM
# Keep the public Host header across login and setup redirects; support optional frontend-direct HTTPS.
HEALTHCHECK --interval=10s --timeout=3s --start-period=30s --retries=3 CMD node -e 'const http=require("http"),https=require("https"),u=new URL(process.env.PUBLIC_ORIGIN),host=u.host,port=process.env.PORT||3000,tls=!!(process.env.NITRO_SSL_CERT&&process.env.NITRO_SSL_KEY),lib=tls?https:http;let n=0;const go=p=>{const r=lib.get({host:"127.0.0.1",port,path:p,headers:{host},rejectUnauthorized:false,timeout:2000},res=>{if([301,302,303,307,308].includes(res.statusCode)&&res.headers.location&&n++<5){const next=new URL(res.headers.location,`${tls?"https":"http"}://${host}`);res.resume();go(next.pathname+next.search);return;}process.exit(res.statusCode>=200&&res.statusCode<400?0:1);});r.on("error",()=>process.exit(1));r.on("timeout",()=>{r.destroy();process.exit(1);});};go("/");'
CMD ["node", "server/index.mjs"]

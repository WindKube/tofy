# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM node:24-alpine AS assets
WORKDIR /src
RUN corepack enable
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY vite.config.ts tsconfig.json ./
COPY resources ./resources
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/tofy . \
    && mkdir -p /out/storage/app/private /out/storage/app/public /out/storage/framework/sessions /out/storage/logs

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/tofy /app/tofy
COPY --from=build --chown=65532:65532 /out/storage /app/storage
COPY public /app/public
COPY --from=assets /src/public/build /app/public/build
ENV APP_ENV=production \
    APP_DEBUG=false \
    LOG_CHANNEL=stderr \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8000 \
    SESSION_DRIVER=database \
    CACHE_STORE=database \
    QUEUE_CONNECTION=database
EXPOSE 8000
ENTRYPOINT ["/app/tofy"]

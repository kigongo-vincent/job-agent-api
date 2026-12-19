# syntax=docker/dockerfile:1

# The API's own pages (the welcome and error pages).
FROM node:24-slim AS assets
WORKDIR /src
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY tsconfig.json vite.config.ts ./
COPY public public
COPY resources resources
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/njia .

# One image serves the API, runs the queue worker, and migrates the database.
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 njia
WORKDIR /srv/njia
COPY --from=build /out/njia ./njia
COPY --from=assets /src/public public
# Uploads land here unless STORAGE_DRIVER is r2 or cloudinary. A new volume
# takes its owner from this directory.
RUN mkdir -p storage/app/private storage/app/public storage/framework/sessions storage/logs && chown -R njia storage
USER njia
ENV APP_ENV=production APP_DEBUG=false LOG_CHANNEL=stderr SERVER_HOST=0.0.0.0 SERVER_PORT=8080
EXPOSE 8080
ENTRYPOINT ["./njia"]
CMD ["serve"]

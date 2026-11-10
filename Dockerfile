# --- 1. Build the Svelte UI -------------------------------------------------
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- 2. Build the Go binary with the UI embedded ----------------------------
FROM golang:1.26-alpine AS app
WORKDIR /src
COPY go.mod ./
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /mitube .

# --- 3. Runtime: the binary + ffmpeg (for thumbnails & probing) -------------
FROM alpine:3.22
RUN apk add --no-cache ffmpeg tzdata && adduser -D -u 1000 mitube
COPY --from=app /mitube /usr/local/bin/mitube
RUN mkdir /data && chown mitube /data
# Optional sources: mount folders read-only under /sources (see README).
ENV MITUBE_LIBRARY=/library MITUBE_DATA=/data MITUBE_SOURCES=/sources MITUBE_ADDR=:8080
VOLUME /library /data
USER mitube
EXPOSE 8080
ENTRYPOINT ["mitube"]

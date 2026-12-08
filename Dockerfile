# --- 1. Build the Svelte UI -------------------------------------------------
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- 2. Build the Go binary with the UI embedded ----------------------------
FROM golang:1.26-alpine AS app
ARG VERSION=dev
WORKDIR /src
COPY go.mod ./
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -tags timetzdata -ldflags="-s -w -X main.version=${VERSION}" -o /mitube .

# --- 3. A small ffmpeg: every decoder, only the encoders MiTube uses ---------
# Alpine's ffmpeg package brings about 125 MB of libraries. This build reads
# whatever a camera or phone made, and writes only H.264, AAC, Opus, JPEG and
# PPM, into MP4, Ogg and image streams. ffmpeg and ffprobe share one copy of the code.
FROM alpine:3.22 AS ffmpeg
ARG FFMPEG_VERSION=7.1.5
ARG FFMPEG_SHA256=de668509caf9e35e3cd162473441fdb29538c6d96ed080292b3cf9e6fc5d558f
RUN apk add --no-cache build-base nasm pkgconf curl xz \
      x264-dev opus-dev zimg-dev dav1d-dev zlib-dev
WORKDIR /build
RUN curl -fsSLO https://ffmpeg.org/releases/ffmpeg-${FFMPEG_VERSION}.tar.xz \
 && echo "${FFMPEG_SHA256}  ffmpeg-${FFMPEG_VERSION}.tar.xz" | sha256sum -c - \
 && tar -xJf ffmpeg-${FFMPEG_VERSION}.tar.xz --strip-components=1
RUN ./configure \
      --enable-gpl --enable-shared --disable-static --disable-debug --disable-doc \
      --disable-autodetect --disable-network --disable-ffplay \
      --extra-ldflags=-Wl,-z,stack-size=2097152 \
      --enable-zlib --enable-libx264 --enable-libopus --enable-libzimg --enable-libdav1d \
      --disable-encoders --enable-encoder=libx264,aac,libopus,mjpeg,ppm \
      --disable-muxers  --enable-muxer=mp4,ogg,image2,image2pipe \
      --disable-protocols --enable-protocol=file,pipe \
      --disable-devices --disable-hwaccels \
 && make -j"$(nproc)" \
 && make DESTDIR=/out install \
 && rm -rf /out/usr/local/include /out/usr/local/share /out/usr/local/lib/pkgconfig \
 && strip --strip-unneeded /out/usr/local/bin/* /out/usr/local/lib/*.so.*

# --- 4. Runtime --------------------------------------------------------------
# Alpine with ffmpeg's libraries, then without apk: it is the only user of
# OpenSSL (about 6 MB). MiTube's own HTTPS calls use Go's TLS and the CA list.
FROM alpine:3.22 AS base
RUN apk add --no-cache x264-libs opus zimg dav1d zlib ca-certificates-bundle \
 && apk del --no-cache apk-tools ssl_client libssl3 libcrypto3 \
 && rm -rf /lib/apk /etc/apk /var/cache/apk \
 && adduser -D -u 1000 mitube && mkdir /data && chown mitube /data

FROM scratch
COPY --from=base / /
COPY --from=ffmpeg /out/usr/local/ /usr/local/
COPY --from=app /mitube /usr/local/bin/mitube
# Optional sources: mount folders read-only under /sources (see README).
ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    MITUBE_LIBRARY=/library MITUBE_DATA=/data MITUBE_SOURCES=/sources MITUBE_ADDR=:8080
VOLUME /library /data
USER mitube
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/api/auth/me || exit 1
ENTRYPOINT ["mitube"]

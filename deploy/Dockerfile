FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27-trixie AS deps
ARG TARGETARCH
RUN if [ "$TARGETARCH" = "arm64" ]; then dpkg --add-architecture arm64; fi \
    && apt-get update \
    && apt-get install -y --no-install-recommends pkg-config ffmpeg \
    && if [ "$TARGETARCH" = "arm64" ]; then \
         apt-get install -y --no-install-recommends gcc-aarch64-linux-gnu libmagickwand-7.q16-dev:arm64; \
       else \
         apt-get install -y --no-install-recommends libmagickwand-7.q16-dev; \
       fi \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
COPY third_party ./third_party
RUN go mod download

FROM deps AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
COPY cmd ./cmd
COPY internal ./internal
RUN if [ "$TARGETARCH" = "arm64" ]; then \
      export CC=aarch64-linux-gnu-gcc PKG_CONFIG_LIBDIR=/usr/lib/aarch64-linux-gnu/pkgconfig:/usr/share/pkgconfig; \
    else \
      export CC=gcc PKG_CONFIG_LIBDIR=/usr/lib/x86_64-linux-gnu/pkgconfig:/usr/share/pkgconfig; \
    fi \
    && CGO_ENABLED=1 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -trimpath \
        -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${DATE}" \
        -o /out/ocphotos ./cmd/ocphotos

FROM debian:trixie-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates tzdata ffmpeg exiftool \
        libmagickwand-7.q16-10 libmagickcore-7.q16-10-extra \
        libheif1 libraw23t64 \
        libheif-plugin-libde265 libheif-plugin-aomdec libheif-plugin-dav1d \
        libheif-plugin-x265 libheif-plugin-jpegdec libheif-plugin-jpegenc \
    && rm -rf /var/lib/apt/lists/* \
    && useradd -r -u 10001 -m -d /var/lib/ocphotos -s /usr/sbin/nologin ocphotos \
    && mkdir -p /var/lib/ocphotos \
    && chown -R 10001:10001 /var/lib/ocphotos
COPY --from=build /out/ocphotos /ocphotos
ENV OCAPPS_LISTEN_ADDR=0.0.0.0:8077 \
    OCAPPS_DATA_DIR=/var/lib/ocphotos
VOLUME /var/lib/ocphotos
EXPOSE 8077
USER ocphotos
ENTRYPOINT ["/ocphotos"]

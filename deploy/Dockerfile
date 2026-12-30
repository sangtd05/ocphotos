FROM docker.io/library/golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY third_party ./third_party
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${DATE}" \
    -o /out/ocphotos ./cmd/ocphotos

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata ffmpeg \
    && adduser -D -u 10001 ocphotos \
    && mkdir -p /var/lib/ocphotos \
    && chown ocphotos:ocphotos /var/lib/ocphotos
COPY --from=build /out/ocphotos /ocphotos
ENV OCAPPS_LISTEN_ADDR=0.0.0.0:8077 \
    OCAPPS_DATA_DIR=/var/lib/ocphotos
VOLUME /var/lib/ocphotos
EXPOSE 8077
USER ocphotos
ENTRYPOINT ["/ocphotos"]

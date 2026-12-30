# ocphotos

Photo gallery for OpenCloud. Photos stay in the OpenCloud folder you choose (default `/Photos`); a Go backend indexes them (EXIF, GPS, tags, albums, perceptual hashes), generates thumbnails including HEIC and video posters, and the Vue 3 extension renders the timeline, memories, albums, places, map and duplicates.

![Screenshot](picture.png)

## Features

- Timeline grouped by month and day using EXIF capture dates, infinite scroll, year/month scrubber, Immich-style justified rows and thumbhash blur placeholders (HiDPI thumbnails fetched at 800px)
- RAW photos (DNG, CR2/CR3, NEF, ARW, RAF, ORF, RW2, PEF, SRW) via their embedded JPEG preview
- On this day (+/- 3 days, up to 25 per year) and highlights
- Explore search by file name, camera and path
- Albums, tags, favorites, archive, duplicate detection (dHash plus SHA-256 exact match)
- Places with reverse geocoding (Nominatim, cached) and a map with thumbnail markers
- Folders view over the OpenCloud tree, Spaces support (scans every space the user can see)
- HEIC/HEIF thumbnails, video posters via ffmpeg, Range streaming for videos
- Video transcode on first play with ffmpeg (non-browser codecs to H.264/AAC MP4, cached)
- Live Photos: paired HEIC/JPEG + MOV shown as one item, video plays from the viewer
- Live updates over SSE, client reloads on change without polling
- Multi-user: each OpenCloud account gets its own index scoped to its oc_id
- Tags and favorites mirrored as XMP sidecars next to the file

## Architecture

- `cmd/ocphotos`, `internal/photos` — Go HTTP backend: scanner, EXIF worker, thumbnails, places, API and SSE under `/ocphotos-api/api/`
- `internal/common` — config, Graph auth validator, WebDAV client, storage, live hub
- `internal/xmp` — XMP sidecar read/write
- `web/` — Vue 3 extension for OpenCloud (`@opencloud-eu/extension-sdk`)
- `deploy/Dockerfile` — Go binary on Alpine with ffmpeg, runs as uid 10001

The extension calls the backend with the OpenCloud session bearer; the backend validates it against Graph `/me`. Metadata lives in SQLite (`memories.db`) per data root; the files remain the source of truth in OpenCloud.

## Environment

| Variable | Default | Description |
| --- | --- | --- |
| `OCAPPS_OPENCLOUD_URL` | required | OpenCloud server root, e.g. `https://cloud.example.com` |
| `OCAPPS_OPENCLOUD_TLS_INSECURE` | `false` | Skip TLS verification towards OpenCloud (self-signed internal compose endpoint) |
| `OCAPPS_LISTEN_ADDR` | `127.0.0.1:8077` | Listen address |
| `OCAPPS_DATA_DIR` | `/var/lib/ocphotos` | Data root: `photos/memories.db`, `mediasecret`, `photos/thumbs` |
| `OCAPPS_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `OCAPPS_AUTH_MODE` | `opencloud` | `opencloud` or `local` |
| `OCAPPS_PHOTOS_ENABLED` | `true` | Enable the photos module |
| `OCAPPS_PHOTOS_SCAN_ROOT` | `Fotos` | Folder the scan starts at inside each space, `/` for the whole space |
| `OCAPPS_PHOTOS_SCAN_EVERY` | `5m` | Periodic background scan interval |
| `OCAPPS_PHOTOS_SCAN_SPACES` | all | Comma separated drive ids or `personal`; empty scans every visible space |
| `OCAPPS_PHOTOS_USERS` | | `user:apptoken[,...]` users scanned in background even if they never open the app |
| `OCAPPS_PHOTOS_CACHE_DIR` | `<data>/photos/thumbs` | Thumbnail cache root |
| `OCAPPS_PHOTOS_DB` | SQLite `<data>/photos/memories.db` | Database URL: `sqlite:///path/memories.db`, `mysql://user:pass@host:3306/photos`, `postgres://user:pass@host:5432/photos?sslmode=disable` |
| `GOMEMLIMIT` | | Go runtime memory limit (read by the Go runtime) |

Deprecated names still accepted: `OC_USER`, `OC_APP_TOKEN`, `MEMORIES_TOKEN`, `SCAN_ROOT`, `SCAN_EVERY`, `OCAPPS_PHOTOS_SCAN_SPACE`, `DATA_DIR`.

## OpenCloud integration

`proxy.yaml`:

```yaml
additional_policies:
  - name: default
    routes:
      - endpoint: /ocphotos-api/
        backend: http://ocphotos:8077
        unprotected: true
```

The route is unprotected in the OpenCloud proxy because the backend validates the caller itself (session bearer against Graph, or Basic user:app-token for mobile clients). If you front it with nginx, Caddy or Traefik instead, keep the `/ocphotos-api/` prefix intact, keep the `Authorization` header and disable buffering for `/ocphotos-api/api/stream` and `/ocphotos-api/api/video/`.

Install the built extension (`web/dist`) at `config/opencloud/apps/ocphotos`, add it to `apps.yaml`:

```yaml
ocphotos:
  config:
    rootPath: /Photos
```

and restart OpenCloud. The app is available at `/ocphotos/`.

## API

- `GET /ocphotos-api/api/stats`
- `GET /ocphotos-api/api/timeline`, `/api/timeline/calendar`
- `GET /ocphotos-api/api/assets/{id}`, `/api/assets/{id}/thumb`, `/api/assets/{id}/original`
- `GET /ocphotos-api/api/video/{id}` — signed Range streaming
- `GET /ocphotos-api/api/stream` — SSE change notices
- `/api/albums`, `/api/tags`, `/api/places`, `/api/map`, `/api/duplicates`, `/api/archive`, `/api/favorites`, `/api/folders`, `/api/memories`
- `GET`/`PUT /api/settings` — scan root per user
- `POST /api/scan`, `POST /api/admin/exif`
- `GET /healthz`, `GET /readyz`

## Build

```bash
go build ./cmd/ocphotos
go test ./...
cd web && pnpm install && pnpm check:types && pnpm build
```

Backend container: `docker build -f deploy/Dockerfile -t ocphotos .` (CGO build with ImageMagick/libheif/libraw and ffmpeg; media workers adapted from PhotoView, see `internal/photos/engine/NOTICE.txt`).

## Release

Push a `v*` tag. GitHub Actions builds the `ocphotos-web-<tag>.zip` extension bundle and the multi-arch image `ghcr.io/sangtd05/ocphotos:<tag>` plus `:latest`.

## License

AGPL-3.0. See `LICENSE`.

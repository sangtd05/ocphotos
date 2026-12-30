module github.com/sangtd05/ocphotos

go 1.26.12

require (
	github.com/gen2brain/h265 v0.3.4
	github.com/go-sql-driver/mysql v1.11.0
	github.com/jackc/pgx/v5 v5.14.1
	github.com/rwcarlsen/goexif v0.0.0-20190401152319-9e8de2bddbd4
	golang.org/x/image v0.49.0
	golang.org/x/sync v0.25.0
	modernc.org/sqlite v1.64.0
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.4 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	go.n16f.net/thumbhash v1.1.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	gopkg.in/gographics/imagick.v3 v3.7.3 // indirect
	gopkg.in/vansante/go-ffprobe.v2 v2.3.1 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace github.com/rwcarlsen/goexif => ./third_party/goexif

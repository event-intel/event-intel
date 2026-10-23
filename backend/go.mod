module github.com/event-intel/event-intel/backend

go 1.25.0

require (
	github.com/glebarez/sqlite v1.11.0
	github.com/go-chi/chi/v5 v5.2.1
	github.com/golang-jwt/jwt/v5 v5.3.1
	github.com/google/uuid v1.6.0
	github.com/jackc/pgx/v5 v5.7.2
	golang.org/x/crypto v0.55.0
	google.golang.org/grpc v1.83.2
	google.golang.org/protobuf v1.36.12
	gorm.io/gorm v1.25.7
)

require google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect

require (
	github.com/dustin/go-humanize v1.0.1 
	github.com/glebarez/go-sqlite v1.21.2 
	github.com/jackc/pgpassfile v1.0.0 
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 
	github.com/jackc/puddle/v2 v2.2.2 
	github.com/jinzhu/inflection v1.0.0 
	github.com/jinzhu/now v1.1.5 
	github.com/mattn/go-isatty v0.0.17 
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec 
	golang.org/x/net v0.58.0 
	golang.org/x/sync v0.22.0 
	golang.org/x/sys v0.47.0 
	golang.org/x/text v0.41.0 
	modernc.org/libc v1.22.5 
	modernc.org/mathutil v1.5.0 
	modernc.org/memory v1.5.0 
	modernc.org/sqlite v1.23.1 
)
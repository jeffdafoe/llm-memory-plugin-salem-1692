module github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine

go 1.26.0

toolchain go1.27.5

require (
	github.com/coder/websocket v1.8.17
	github.com/fergusstrange/embedded-postgres/v2 v2.0.1
	github.com/jackc/pgx/v5 v5.13.0
	github.com/pashagolub/pgxmock/v6 v6.0.0
	github.com/yuin/goldmark v1.8.8
	golang.org/x/sync v0.25.0
	golang.org/x/text v0.45.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/telemetry v0.0.0-20261209163622-71384a4e5764 // indirect
	golang.org/x/tools v0.54.0 // indirect
	golang.org/x/vuln v1.11.0 // indirect
)

tool golang.org/x/vuln/cmd/govulncheck

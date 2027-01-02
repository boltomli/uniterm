module github.com/ys-ll/uniterm

go 1.26.2

// Some RDP servers (e.g. Windows Server 2008) present self-signed
// certificates with a negative serial number; restore the pre-Go 1.23
// parser leniency so the proxy's TLS leg can still terminate on them.
godebug x509negativeserial=1

// Frontend dependencies are not Go packages; keep `go list ./...` / `go test
// ./...` from scanning the npm trees (whose @scope directories are invalid
// import paths).
ignore ./frontend/node_modules

ignore ./node_modules

require (
	gitee.com/GBase8s/go-gbase8s v1.0.5
	gitee.com/travelliu/dm v1.8.11192
	github.com/ClickHouse/clickhouse-go/v2 v2.53.0
	github.com/FZambia/sentinel v1.1.1
	github.com/UserExistsError/conpty v0.1.4
	github.com/alexbrainman/sspi v0.0.0-20250919150558-7d374ff0d59e
	github.com/alicebob/miniredis/v2 v2.41.0
	github.com/cloudsoda/go-smb2 v0.0.0-20261105190815-95be04a983b8
	github.com/creack/pty v1.1.24
	github.com/danieljoos/wincred v1.2.3
	github.com/ebitengine/purego v0.11.3
	github.com/go-git/go-git/v5 v5.19.5
	github.com/go-sql-driver/mysql v1.11.0
	github.com/godbus/dbus/v5 v5.2.4
	github.com/gomodule/redigo v1.9.3
	github.com/google/uuid v1.6.0
	github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4
	github.com/jackc/pgx/v5 v5.13.0
	github.com/jcmturner/gofork v1.7.6
	github.com/jcmturner/gokrb5/v8 v8.4.4
	github.com/jlaffaye/ftp v0.2.4
	github.com/kevinburke/ssh_config v1.6.0
	github.com/masterzen/winrm v0.0.0-20261203182748-da935e8e1142
	github.com/mattn/go-ieproxy v0.0.12
	github.com/mattn/go-runewidth v0.0.33
	github.com/microsoft/go-mssqldb v1.12.0
	github.com/minio/selfupdate v0.6.0
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/pkg/sftp v1.13.13
	github.com/refraction-networking/utls v1.8.2
	github.com/rhnvrm/simples3 v0.11.1
	github.com/robfig/cron/v3 v3.0.1
	github.com/rqlite/gorqlite v0.0.0-20261020015727-7224ce2bd419
	github.com/sijms/go-ora/v2 v2.9.0
	github.com/smallfz/libnfs-go v0.0.7
	github.com/studio-b12/gowebdav v0.13.0
	github.com/unixshells/mosh-go v0.5.2
	github.com/wailsapp/wails/v3 v3.2.0
	github.com/xanzy/ssh-agent v0.3.3
	github.com/zalando/go-keyring v0.2.9
	go.bug.st/serial v1.8.0
	go.mongodb.org/mongo-driver v1.17.10
	golang.org/x/crypto v0.62.0
	golang.org/x/image v0.49.0
	golang.org/x/net v0.65.0
	golang.org/x/sync v0.25.0
	golang.org/x/sys v0.51.0
	golang.org/x/text v0.45.0
	gopkg.in/yaml.v3 v3.0.1
	modernc.org/sqlite v1.64.0
)

require (
	aead.dev/minisign v0.4.0 // indirect
	dario.cat/mergo v1.0.2 // indirect
	filippo.io/edwards25519 v1.2.0 // indirect
	git.sr.ht/~jackmordaunt/go-toast/v2 v2.0.3 // indirect
	github.com/Azure/go-ntlmssp v0.1.2-0.20261111092545-5846b35b583b // indirect
	github.com/ChrisTrenkamp/goxpath v0.0.0-20210404020558-97928f7e12b6 // indirect
	github.com/ClickHouse/ch-go v0.76.0 // indirect
	github.com/Microsoft/go-winio v0.6.4 // indirect
	github.com/ProtonMail/go-crypto v1.5.2 // indirect
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/charmbracelet/colorprofile v0.4.3 // indirect
	github.com/charmbracelet/ultraviolet v0.0.0-20261216112014-4a8c41abade1 // indirect
	github.com/charmbracelet/x/ansi v0.12.1 // indirect
	github.com/charmbracelet/x/exp/ordered v0.1.0 // indirect
	github.com/charmbracelet/x/term v0.2.2 // indirect
	github.com/charmbracelet/x/termios v0.1.1 // indirect
	github.com/charmbracelet/x/windows v0.2.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/cloudflare/circl v1.6.5 // indirect
	github.com/cloudsoda/sddl v0.0.0-20261105185302-1c8f96799263 // indirect
	github.com/coder/websocket v1.8.17 // indirect
	github.com/cyphar/filepath-securejoin v0.7.0 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/emirpasic/gods v1.18.1 // indirect
	github.com/geoffgarside/ber v1.2.0 // indirect
	github.com/go-faster/city v1.0.1 // indirect
	github.com/go-faster/errors v0.8.0 // indirect
	github.com/go-git/gcfg v1.5.1-0.20230307220236-3a3c6141e376 // indirect
	github.com/go-git/go-billy/v5 v5.9.2 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/gofrs/uuid v4.4.0+incompatible // indirect
	github.com/golang-sql/civil v0.0.0-20220223132316-b832511892a9 // indirect
	github.com/golang-sql/sqlexp v0.1.0 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/golang/snappy v1.0.0 // indirect
	github.com/google/jsonschema-go v0.4.4 // indirect
	github.com/hashicorp/go-uuid v1.0.4 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.4 // indirect
	github.com/jbenet/go-context v0.0.0-20150711004518-d14ea06fba99 // indirect
	github.com/jcmturner/aescts/v2 v2.0.0 // indirect
	github.com/jcmturner/dnsutils/v2 v2.0.0 // indirect
	github.com/jcmturner/goidentity/v6 v6.0.1 // indirect
	github.com/jcmturner/rpc/v2 v2.0.3 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.1 // indirect
	github.com/masterzen/simplexml v0.0.0-20190410153822-31eea3082786 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/montanaflynn/stats v0.16.1 // indirect
	github.com/muesli/cancelreader v0.2.2 // indirect
	github.com/ncruces/go-strftime v1.2.2 // indirect
	github.com/paulmach/orb v0.14.0 // indirect
	github.com/pierrec/lz4/v4 v4.2.0 // indirect
	github.com/pjbgf/sha1cd v0.8.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/sergi/go-diff v1.4.5 // indirect
	github.com/shopspring/decimal v1.6.0 // indirect
	github.com/skeema/knownhosts v1.3.3 // indirect
	github.com/stretchr/objx v0.5.3 // indirect
	github.com/unixshells/vt-go v0.2.0 // indirect
	github.com/xdg-go/scram v1.4.1 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	github.com/xo/terminfo v1.3.1 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	github.com/yuin/gopher-lua v1.1.1 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	gopkg.in/warnings.v0 v0.1.2 // indirect
	modernc.org/libc v1.83.3 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.13.2 // indirect
)

// Every replace below points into this repository (third_party/). Patched
// modules carry their upstream base and local diff there; unmodified mirrors
// (Gitee-only modules) are vendored for hermetic builds. Upstream provenance
// lives in third_party/modules.json; supply_chain_test.go rejects external
// replace targets, and scripts/check-fork-advisories.py queries OSV under the
// upstream identities. See third_party/README.md before bumping any of them.
replace github.com/jlaffaye/ftp => ./third_party/ftp

replace github.com/unixshells/mosh-go => ./third_party/mosh-go

replace github.com/rhnvrm/simples3 => ./third_party/simples3

replace golang.org/x/crypto => ./third_party/x-crypto

replace github.com/wailsapp/wails/v3 => ./third_party/wails

replace github.com/refraction-networking/utls => ./third_party/utls

replace gitee.com/GBase8s/go-gbase8s => ./third_party/go-gbase8s

replace gitee.com/travelliu/dm => ./third_party/dm

replace go.bug.st/serial => ./third_party/go-serial

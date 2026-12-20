module github.com/UniClipboard/unic-plugin-template/go

go 1.27.3

require github.com/uniclipboard/unic v0.0.0-20261123154424-2f50d940ab2a

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/net v0.61.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.43.0 // indirect
	modernc.org/libc v1.79.0 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.61.1 // indirect
)

// UniClipboard's Go module path is github.com/uniclipboard/unic while its GitHub
// repository is github.com/UniClipboard/UniClipboard. Keep a pinned remote
// version here; never commit a local filesystem path replace.
replace github.com/uniclipboard/unic => github.com/UniClipboard/UniClipboard v0.0.0-20261123154424-2f50d940ab2a

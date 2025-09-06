# go-ytdlp-mngr Agent Guide

## Build & Test Commands
- **Build**: `go build` or `go build -o go-ytdlp-mngr .`
- **Run**: `go run main.go` or `./go-ytdlp-mngr`
- **Test all**: `go test ./...`
- **Test single**: `go test ./internal/url` or `go test -run TestName ./internal/url`
- **Format**: `go fmt ./...`
- **Vet**: `go vet ./...`
- **Mod tidy**: `go mod tidy`

## Architecture
- **Main entry**: `main.go` (creates and runs TUI app)
- **UI package**: `ui/` - Bubbletea-based terminal interface with table view, input dialogs
- **Internal API**: `internal/url/` - URL item management, command execution, download states
- **Dependencies**: Charmbracelet ecosystem (bubbletea, lipgloss, bubbles), bubble-table, uuid
- **External tool**: Requires `yt-dlp` binary in PATH for video downloading

## Code Style
- **Go 1.25**, standard Go formatting with `go fmt`
- **Imports**: Group std library, external, internal packages
- **Types**: Use strong typing, custom enums (DownloadStage), UUIDs for IDs
- **Error handling**: Return errors, check all error returns, use log.Println for debugging
- **Concurrency**: Use goroutines with sync.WaitGroup, channels for communication
- **Testing**: Mock interfaces for external dependencies, table-driven tests preferred

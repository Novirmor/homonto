// Package catalog embeds the bundled framework metadata and skill content.
// Package resolution lives in github.com/Novirmor/homonto/internal/catalog.
package catalog

import (
	"embed"
	"strconv"
	"strings"
)

//go:embed all:engines all:workflows all:experts all:skills all:commands all:core all:integrations all:tooling version.txt
var FS embed.FS

//go:embed core/safeguard-retry.md
var safeguardRetry string

// SafeguardRetry names the worker as installed in this harness.
func SafeguardRetry(worker string) string {
	return strings.ReplaceAll(safeguardRetry, "{{worker}}", strconv.Quote(worker))
}

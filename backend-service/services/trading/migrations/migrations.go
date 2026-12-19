// Package migrations holds the versioned SQL files, embedded so the binary always carries
// the schema it was built for. Never edit a file once it has been applied anywhere.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS

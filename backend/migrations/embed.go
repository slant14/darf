// Package migrations embeds the SQL migration files so they can be applied by
// the store's migration runner without depending on an external CLI. Files are
// applied in ascending filename order; use a zero-padded numeric prefix
// (0001_, 0002_, ...). Each file is executed as a single transaction.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS

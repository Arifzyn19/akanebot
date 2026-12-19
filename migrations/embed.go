// Package migrations embeds the app-owned SQL migrations.
//
// Files must be named <version>_<name>.{up,down}.sql (golang-migrate layout).
// Never add whatsmeow store DDL here; that schema is library-owned.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS

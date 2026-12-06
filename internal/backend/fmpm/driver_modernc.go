//go:build !cgo_sqlite

package fmpm

import _ "modernc.org/sqlite"

const sqliteDriverName = "sqlite"

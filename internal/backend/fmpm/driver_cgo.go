//go:build cgo_sqlite

package fmpm

import _ "github.com/mattn/go-sqlite3"

const sqliteDriverName = "sqlite3"

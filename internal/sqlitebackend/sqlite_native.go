//go:build ios || noveldl_sqlite_cgo

package sqlitebackend

import (
	"net/url"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const driverName = "sqlite3"

func dialector(dsn string) gorm.Dialector {
	return sqlite.Open(dsn)
}

func dsn(path string, foreignKeys bool) string {
	options := url.Values{"_busy_timeout": {"5000"}}
	if foreignKeys {
		options.Set("_foreign_keys", "on")
	}
	if path != ":memory:" {
		// SQLite accepts both relative and absolute file URIs.
		path = "file:" + (&url.URL{Path: path}).EscapedPath()
	}
	return path + "?" + options.Encode()
}

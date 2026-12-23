//go:build !ios && !noveldl_sqlite_cgo

package sqlitebackend

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const driverName = "sqlite"

func dialector(dsn string) gorm.Dialector {
	return sqlite.Open(dsn)
}

func dsn(path string, foreignKeys bool) string {
	dsn := path + "?_pragma=busy_timeout(5000)"
	if foreignKeys {
		dsn += "&_pragma=foreign_keys(1)"
	}
	return dsn
}

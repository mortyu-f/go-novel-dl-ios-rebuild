package sqlitebackend

import (
	"database/sql"

	"gorm.io/gorm"
)

func Dialector(path string, foreignKeys bool) gorm.Dialector {
	return dialector(dsn(path, foreignKeys))
}

func Open(path string, foreignKeys bool) (*sql.DB, error) {
	return sql.Open(driverName, dsn(path, foreignKeys))
}

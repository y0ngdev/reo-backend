package merchants

import "encore.dev/storage/sqldb"

var db = sqldb.NewDatabase("merchants", sqldb.DatabaseConfig{
	Migrations: "./migrations",
})

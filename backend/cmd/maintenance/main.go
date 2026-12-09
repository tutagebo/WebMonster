// Run daily from the deployment scheduler. This removes expired operational data only.
package main

import (
	"database/sql"
	_ "github.com/go-sql-driver/mysql"
	"log"
	"os"
	"strings"
	"time"
)

func main() {
	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		log.Fatal("DATABASE_DSN is required")
	}
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		log.Fatal("invalid database configuration")
	}
	defer db.Close()
	for _, q := range []string{"DELETE FROM sessions WHERE expires_at < UTC_TIMESTAMP(6) LIMIT 10000", "DELETE FROM rate_limits WHERE window_start < ? LIMIT 10000"} {
		var result sql.Result
		if strings.HasPrefix(q, "DELETE FROM rate_limits") {
			result, e = db.Exec(q, time.Now().Unix()/60-1440)
		} else {
			result, e = db.Exec(q)
		}
		if e != nil {
			log.Fatal("maintenance query failed")
		}
		n, _ := result.RowsAffected()
		log.Printf("removed %d expired rows", n)
	}
}

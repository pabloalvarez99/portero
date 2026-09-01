package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx := context.Background()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	t := time.NewTicker(time.Hour)
	for {
		_, _ = db.Exec(ctx, `DELETE FROM access_events WHERE at < now() - interval '180 days'`)
		log.Println("retention tick 180d events / nvr-metadata 14d default")
		<-t.C
	}
}

package main

import (
	"context"
	"log"
	"os"

	"github.com/afine907/zhihu-exploration-card/server/internal/seed"
	"github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: exportpreset <output.db> <YYYY-MM-DD>")
	}
	ctx := context.Background()
	repo, err := sqlite.NewInMemory()
	if err != nil {
		log.Fatal(err)
	}
	defer repo.Close()
	if err := seed.Load(ctx, repo, os.Args[2]); err != nil {
		log.Fatal(err)
	}
	var cards, pool, translations int
	for query, target := range map[string]*int{
		"SELECT COUNT(*) FROM cards":                                   &cards,
		"SELECT COUNT(*) FROM daily_pool":                              &pool,
		"SELECT COUNT(*) FROM card_blocks WHERE type = 'editorial_en'": &translations,
	} {
		if err := repo.DB().QueryRowContext(ctx, query).Scan(target); err != nil {
			log.Fatal(err)
		}
	}
	if cards != seed.PresetCardCount || pool != seed.PresetCardCount || translations != seed.PresetCardCount {
		log.Fatalf("cards=%d pool=%d translations=%d", cards, pool, translations)
	}
	if _, err := repo.DB().ExecContext(ctx, "VACUUM INTO ?", os.Args[1]); err != nil {
		log.Fatal(err)
	}
	log.Printf("SQLite export verified: %d cards, %d pool entries, %d English articles", cards, pool, translations)
}

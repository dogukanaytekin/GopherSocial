package main

import (
	"github.com/dogukanaytekin/social/internal/db"
	"github.com/dogukanaytekin/social/internal/env"
	"github.com/dogukanaytekin/social/internal/store"
	"go.uber.org/zap"

	_ "github.com/dogukanaytekin/social/docs"
)

const version = "0.0.1"

//	@title			Social API
//	@version		0.0.1
//	@description	A social network REST API
//
//	@host		localhost:8080
//	@BasePath	/v1

func main() {
	cfg := config{
		addr: env.GetString("ADDR", ":8080"),
		db: dbconfig{
			addr:         env.GetString("DB_ADDR", "postgres://admin:adminpassword@localhost:5433/social?sslmode=disable"),
			maxOpenConns: env.GetInt("DB_MAXOPENCONNS", 30),
			maxIdleConns: env.GetInt("DB_MAXIDLECONNS", 30),
			maxIdleTime:  env.GetString("DB_MAXIDLETIME", "15m"),
		},
		env: env.GetString("ENV", "developement"),
	}

	logger := zap.Must(zap.NewProduction()).Sugar()
	defer logger.Sync()

	db, err := db.New(cfg.db.addr, cfg.db.maxOpenConns, cfg.db.maxIdleConns, cfg.db.maxIdleTime)
	if err != nil {
		logger.Fatal(err)
	}
	defer db.Close()

	logger.Infow("database connection pool established")

	store := store.NewStorage(db)

	app := application{
		config: cfg,
		store:  store,
		logger: logger,
	}

	logger.Infow("server starting", "addr", app.config.addr)
	logger.Fatal(app.run(app.mount()))
}

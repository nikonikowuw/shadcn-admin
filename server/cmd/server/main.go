// Command server boots the Tianshu HTTP service or runs embedded database migrations.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"tianshu/server/internal/app"
	"tianshu/server/internal/platform/config"
	"tianshu/server/internal/platform/database"
	"tianshu/server/internal/platform/logger"
	"tianshu/server/migrations"
)

func main() {
	os.Exit(run())
}

func run() int {
	configPath := flag.String("config", "server/configs/config.yaml", "path to YAML configuration file")
	dotEnvPath := flag.String("env-file", ".env", "optional path to local .env file")
	migrateOnly := flag.Bool("migrate-only", false, "run embedded database migrations and exit")
	flag.Parse()

	cfg, err := config.Load(config.LoadOptions{
		ConfigFile: *configPath,
		DotEnvFile: *dotEnvPath,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load configuration: %v\n", err)
		return 1
	}

	log := logger.New(logger.Options{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
	})
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if *migrateOnly {
		pool, poolErr := database.NewPool(ctx, cfg.Database)
		if poolErr != nil {
			log.ErrorContext(ctx, "failed to connect database for migration", slog.Any("error", poolErr))
			return 1
		}
		defer pool.Close()

		if migErr := database.MigrateUp(ctx, pool, migrations.FS); migErr != nil {
			log.ErrorContext(ctx, "database migration failed", slog.Any("error", migErr))
			return 1
		}
		log.InfoContext(ctx, "database migrations applied successfully")
		return 0
	}

	application, err := app.New(ctx, &cfg, log)
	if err != nil {
		log.ErrorContext(ctx, "failed to initialize application", slog.Any("error", err))
		return 1
	}

	if err := application.Run(ctx); err != nil {
		log.ErrorContext(ctx, "application exited with error", slog.Any("error", err))
		return 1
	}

	log.Info("application stopped cleanly")
	return 0
}

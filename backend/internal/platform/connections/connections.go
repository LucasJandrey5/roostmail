package connections

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"roostmail/backend/internal/platform/config"
)

type Connections struct {
	Database *pgxpool.Pool
	Redis    *redis.Client
}

func Open(ctx context.Context, cfg config.Config) (*Connections, error) {
	databaseConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, errors.New("database connection configuration is invalid")
	}
	databaseConfig.ConnConfig.ConnectTimeout = 2 * time.Second
	databaseConfig.MaxConns = 10
	database, err := pgxpool.NewWithConfig(ctx, databaseConfig)
	if err != nil {
		return nil, errors.New("database client could not be initialized")
	}
	redisOptions, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		database.Close()
		return nil, errors.New("Redis connection configuration is invalid")
	}
	redisOptions.DialTimeout = time.Second
	redisOptions.ReadTimeout = time.Second
	redisOptions.WriteTimeout = time.Second
	redisOptions.MaxRetries = -1
	redisOptions.ContextTimeoutEnabled = true
	return &Connections{Database: database, Redis: redis.NewClient(redisOptions)}, nil
}

func (c *Connections) Close() {
	c.Database.Close()
	_ = c.Redis.Close()
}

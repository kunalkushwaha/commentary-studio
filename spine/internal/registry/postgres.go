package registry

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRegistry connects a Registry to the `streams` table.
func PostgresRegistry(ctx context.Context, dsn string) (*Registry, *pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("registry: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("registry: ping: %w", err)
	}

	loader := func(ctx context.Context, streamID string) (StreamConfig, bool, error) {
		var c StreamConfig
		err := pool.QueryRow(ctx,
			"SELECT domain, persona_id, language, tenant FROM streams WHERE stream_id = $1",
			streamID,
		).Scan(&c.Domain, &c.PersonaID, &c.Language, &c.Tenant)
		if errors.Is(err, pgx.ErrNoRows) {
			return StreamConfig{}, false, nil
		}
		if err != nil {
			return StreamConfig{}, false, err
		}
		return c, true, nil
	}
	return NewWithLoader(loader), pool, nil
}

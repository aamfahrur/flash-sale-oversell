// Package store contains all PostgreSQL access.
package store

import (
	"context"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

// ProductID is the only product in this demo.
const ProductID = 1

// ErrSoldOut is returned when no stock is left.
var ErrSoldOut = errors.New("sold out")

type Store struct {
	pool *pgxpool.Pool
}

type Stats struct {
	Stock  int `json:"stock"`
	Orders int `json:"orders"`
}

// Open creates the connection pool and sets up the tables.
func Open(ctx context.Context, url string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	// PostgreSQL allows 100 connections by default. With a pool, 1000 requests
	// take turns on 20 connections instead of opening 1000.
	cfg.MaxConns = 20

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

// BuyUnsafe contains the bug: between the SELECT and the UPDATE, other requests
// can read the same stock, so several buyers pass the check.
func (s *Store) BuyUnsafe(ctx context.Context, userID int64) error {
	var stock int
	err := s.pool.QueryRow(ctx,
		`SELECT stock FROM products WHERE id = $1`, ProductID).Scan(&stock)
	if err != nil {
		return err
	}
	if stock <= 0 {
		return ErrSoldOut
	}
	if _, err := s.pool.Exec(ctx,
		`UPDATE products SET stock = stock - 1 WHERE id = $1`, ProductID); err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO orders (product_id, user_id) VALUES ($1, $2)`, ProductID, userID)
	return err
}

// BuySafe runs the same steps in one transaction. FOR UPDATE locks the product
// row, so other buyers wait until this transaction ends and then read the
// latest stock.
func (s *Store) BuySafe(ctx context.Context, userID int64) error {
	// BeginFunc commits if the function succeeds and rolls back on error.
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var stock int
		err := tx.QueryRow(ctx,
			`SELECT stock FROM products WHERE id = $1 FOR UPDATE`, ProductID).Scan(&stock)
		if err != nil {
			return err
		}
		if stock <= 0 {
			return ErrSoldOut
		}
		if _, err := tx.Exec(ctx,
			`UPDATE products SET stock = stock - 1 WHERE id = $1`, ProductID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx,
			`INSERT INTO orders (product_id, user_id) VALUES ($1, $2)`, ProductID, userID)
		return err
	})
}

// Reset deletes all orders and refills the stock.
func (s *Store) Reset(ctx context.Context, stock int) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `TRUNCATE orders RESTART IDENTITY`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO products (id, name, stock) VALUES ($1, 'Flash Sale Item', $2)
			ON CONFLICT (id) DO UPDATE SET stock = EXCLUDED.stock`, ProductID, stock)
		return err
	})
}

// Stats reads the current stock and order count from the database.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	err := s.pool.QueryRow(ctx, `
		SELECT stock, (SELECT count(*) FROM orders WHERE product_id = $1)
		FROM products WHERE id = $1`, ProductID).Scan(&st.Stock, &st.Orders)
	return st, err
}

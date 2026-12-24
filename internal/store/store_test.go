package store

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
)

// This test empties the orders table, so it only runs when TEST_DATABASE_URL is set.
func TestBuySafeNeverOversells(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	const buyers = 1000
	for _, stock := range []int{1, 10} {
		if err := s.Reset(ctx, stock); err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		errs := make(chan error, buyers)
		var wg sync.WaitGroup
		for i := range buyers {
			wg.Go(func() {
				<-start
				errs <- s.BuySafe(ctx, int64(i+1))
			})
		}
		close(start)
		wg.Wait()
		close(errs)

		sold := 0
		for err := range errs {
			switch {
			case err == nil:
				sold++
			case !errors.Is(err, ErrSoldOut):
				t.Errorf("unexpected error: %v", err)
			}
		}

		got, err := s.Stats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if sold != stock || got.Orders != stock || got.Stock != 0 {
			t.Errorf("initial stock %d: sold=%d orders=%d final stock=%d", stock, sold, got.Orders, got.Stock)
		}
	}
}

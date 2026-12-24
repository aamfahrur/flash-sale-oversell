# flash-sale-oversell

A case study: one item left in stock, sold to many buyers during a flash sale. This repo reproduces the bug, fixes it, and proves the fix with 1000 concurrent buyers.

Built with Go, PostgreSQL, and k6.

![Animated diagram. Before: buyers A and B both read a stock of 1 and both buy, leaving 2 orders and a stock of -1. After: buyer A locks the row, buyer B waits, then reads a stock of 0 and is told it is sold out.](docs/how-it-works.gif)

## Results

Initial stock of 1, with 1000 concurrent buyers. Each mode was run several times, and the order count and final stock were the same every time.

| | Before (`/buy-unsafe`) | After (`/buy-safe`) |
|---|---|---|
| Orders recorded | **1000** | **1** |
| Final stock | **-999** | **0** |
| Buyers rejected | 0 | 999 |
| Request errors | 0 | 0 |
| Median response time | about 0.8 s | about 0.25–0.3 s |

Measured on a single Windows 10 machine running the server, the database (in Docker), and k6 together. Response times will differ on other machines. The safe version is faster here because 999 buyers are rejected without writing to the database, not because locking speeds up queries.

## The problem

The buggy code performs three separate steps:

1. Read the stock.
2. If the stock is above 0, decrease it.
3. Record the order.

Between steps 1 and 2, another buyer can read the same stock:

| Buyer A | Buyer B | Stock |
|---|---|---|
| reads stock: 1 | | 1 |
| | reads stock: 1 | 1 |
| decreases stock, records order | | 0 |
| | decreases stock, records order | **-1** |

In this demo all 1000 buyers get through. They queue for 20 database connections, so every buyer's stock read finishes before anyone decreases the stock. Under a different load or configuration fewer buyers may get through, but the bug is still there.

## The solution

All three steps run in one transaction, and the product row is locked when it is read:

```sql
BEGIN;
SELECT stock FROM products WHERE id = 1 FOR UPDATE;
-- sold out? ROLLBACK
UPDATE products SET stock = stock - 1 WHERE id = 1;
INSERT INTO orders (product_id, user_id) VALUES (1, 123);
COMMIT;
```

- **`FOR UPDATE`** makes other buyers wait, then read the latest stock.
- **The transaction** holds that lock until it ends, and ensures the stock and the order change together or not at all.

A transaction alone is not enough. At PostgreSQL's default isolation level (`READ COMMITTED`), two transactions can still both read a stock of 1 without `FOR UPDATE`.

Both versions are in [internal/store/store.go](internal/store/store.go), as `BuyUnsafe` and `BuySafe`.

## Running it

Requires Go, Docker, and [k6](https://k6.io).

Terminal 1:

```
docker compose up -d --wait
go run ./cmd/server
```

Terminal 2:

```
k6 run -e MODE=unsafe loadtest/buy.js
k6 run -e MODE=safe loadtest/buy.js
```

Look for the line `initial stock=... | orders in database=... | final stock=...`. The `unsafe` mode is expected to fail (`thresholds ... have been crossed`), because passing requires exactly 1 order.

Automated test (PowerShell). It empties the `orders` table, so do not point it at another database:

```powershell
$env:TEST_DATABASE_URL = "postgres://demo:demo@127.0.0.1:5433/flashsale"
go test -v ./internal/store
```

When you are done, `docker compose down` removes the database and its data.

## Endpoints

| Endpoint | Body | Purpose |
|---|---|---|
| `POST /buy-unsafe` | `{"user_id": 1}` | Buy, buggy version |
| `POST /buy-safe` | `{"user_id": 1}` | Buy, safe version |
| `POST /reset` | `{"stock": 1}` | Delete orders and refill the stock (demo only) |
| `GET /stats` | | Stock and order count in the database |

Purchases return `201` on success and `409` when sold out.

## Limitations

- All buyers of the same product queue on a single row. For much higher traffic, consider a message queue or reserving stock in Redis.
- `UPDATE products SET stock = stock - 1 WHERE id = 1 AND stock > 0` is also safe and shorter, as long as the application checks the number of affected rows. `FOR UPDATE` is used here because it suits purchases that need other checks first.
- In production, add `CHECK (stock >= 0)` as a last line of defense. It is left out here so the bug stays visible.

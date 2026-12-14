package checkout

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "github.com/Penlk/firewood/backend/internal/domain/checkout"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) LockUser(ctx context.Context, userID string) (string, error) {
	db := postgres.DB(ctx, r.pool)
	_, err := db.Exec(ctx, "INSERT INTO carts(user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING", userID)
	if err != nil {
		return "", err
	}
	var id string
	err = db.QueryRow(ctx, "SELECT id FROM carts WHERE user_id = $1 FOR UPDATE", userID).Scan(&id)
	return id, err
}

func (r *Repository) LockGuest(ctx context.Context, tokenHash []byte) (string, error) {
	var id string
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
        SELECT id FROM carts WHERE guest_hash = $1 AND expires_at > clock_timestamp() FOR UPDATE`, tokenHash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (r *Repository) NewGuest(ctx context.Context, tokenHash []byte, ttl time.Duration) (string, error) {
	var id string
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
        INSERT INTO carts(guest_hash, expires_at) VALUES ($1, now() + $2 * interval '1 second') RETURNING id`,
		tokenHash, ttl.Seconds()).Scan(&id)
	return id, err
}

func (r *Repository) Merge(ctx context.Context, guestID, userCartID string) error {
	if err := r.lockProducts(ctx, guestID); err != nil {
		return err
	}
	db := postgres.DB(ctx, r.pool)
	_, err := db.Exec(ctx, `
        WITH moved AS (
            DELETE FROM cart_items WHERE cart_id = $1 RETURNING product_id, quantity, title, title_en, unit_price
        )
        INSERT INTO cart_items(cart_id, product_id, quantity, title, title_en, unit_price)
        SELECT $2, product_id, quantity, title, title_en, unit_price FROM moved
        ON CONFLICT (cart_id, product_id) DO UPDATE SET quantity = cart_items.quantity + excluded.quantity`,
		guestID, userCartID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22003" {
			return problem.Invalid("Проверьте количество и стоимость товаров.")
		}
		return err
	}
	_, err = db.Exec(ctx, "UPDATE carts SET expires_at = now() WHERE id = $1", guestID)
	return err
}

func (r *Repository) Put(ctx context.Context, cartID, productID string, quantity int64) error {
	result, err := postgres.DB(ctx, r.pool).Exec(ctx, `
        WITH selected AS (
            SELECT id, title, title_en, price FROM products WHERE id = $2 FOR SHARE
        )
        INSERT INTO cart_items(cart_id, product_id, quantity, title, title_en, unit_price)
        SELECT $1, id, $3, title, title_en, price FROM selected
        ON CONFLICT (cart_id, product_id) DO UPDATE SET quantity = excluded.quantity`, cartID, productID, quantity)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return problem.NotFound()
	}
	return nil
}

func (r *Repository) Remove(ctx context.Context, cartID, productID string) error {
	const query = "DELETE FROM cart_items WHERE cart_id = $1 AND product_id = $2"
	_, err := postgres.DB(ctx, r.pool).Exec(ctx, query, cartID, productID)
	return err
}

func (r *Repository) lockProducts(ctx context.Context, cartID string) error {
	_, err := postgres.DB(ctx, r.pool).Exec(ctx, `
        SELECT p.id FROM products p JOIN cart_items i ON i.product_id = p.id
        WHERE i.cart_id = $1 ORDER BY p.id FOR SHARE OF p`, cartID)
	return err
}

func (r *Repository) Items(ctx context.Context, cartID string, lockPrices bool) ([]domain.CartItem, error) {
	db := postgres.DB(ctx, r.pool)
	if lockPrices {
		if err := r.lockProducts(ctx, cartID); err != nil {
			return nil, err
		}
	}
	rows, err := db.Query(ctx, `
        SELECT i.product_id, i.quantity, p.id IS NOT NULL, coalesce(p.title, i.title),
               coalesce(p.title_en, p.title, i.title_en, i.title), coalesce(p.price, i.unit_price)
        FROM cart_items i LEFT JOIN products p ON p.id = i.product_id
        WHERE i.cart_id = $1 ORDER BY i.product_id`, cartID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.CartItem{}
	for rows.Next() {
		var item domain.CartItem
		err = rows.Scan(&item.ProductID, &item.Quantity, &item.IsAvailable, &item.Title, &item.TitleEN, &item.UnitPrice)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

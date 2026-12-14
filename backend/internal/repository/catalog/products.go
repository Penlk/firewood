package catalog

import (
	"context"

	"github.com/jackc/pgx/v5"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

const productsQuery = `
    WITH localized AS (
        SELECT id, category_id, price,
            CASE WHEN $1 = 'en' THEN coalesce(title_en, title) ELSE title END AS title,
            CASE WHEN $1 = 'en' THEN coalesce(description_en, description) ELSE description END AS description
        FROM products
        WHERE ($2 = '' OR id = nullif($2, '')::uuid)
          AND ($3 = '' OR category_id = nullif($3, '')::uuid)
    ), filtered AS (
        SELECT * FROM localized
        WHERE strpos(lower(title), lower($4)) > 0 OR strpos(lower(description), lower($4)) > 0
    ), page AS (
        SELECT * FROM filtered ORDER BY id LIMIT $5 OFFSET $6
    )
    SELECT (SELECT count(*) FROM filtered),
        coalesce(jsonb_agg(item ORDER BY item.id), '[]'::jsonb)
    FROM (
        SELECT page.*, (
            SELECT coalesce(jsonb_agg(jsonb_build_object('id', pi.image_id) ORDER BY pi.position), '[]'::jsonb)
            FROM product_images pi
            WHERE pi.product_id = page.id
        ) AS images
        FROM page
    ) AS item`

func (r *Repository) products(ctx context.Context, id, lang string, filter domain.Filter) (domain.Page, error) {
	page := domain.Page{Limit: filter.Limit, Offset: filter.Offset}
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, productsQuery, lang, id, filter.CategoryID,
		filter.Search, filter.Limit, filter.Offset).Scan(&page.Total, &page.Items)
	if err != nil {
		return domain.Page{}, err
	}
	return page, nil
}

func (r *Repository) Products(ctx context.Context, lang string, filter domain.Filter) (domain.Page, error) {
	return r.products(ctx, "", lang, filter)
}

func (r *Repository) Product(ctx context.Context, id, lang string) (domain.Product, error) {
	page, err := r.products(ctx, id, lang, domain.Filter{Limit: 1})
	if err != nil {
		return domain.Product{}, err
	}
	if len(page.Items) == 0 {
		return domain.Product{}, problem.NotFound()
	}
	return page.Items[0], nil
}

func (r *Repository) SaveProduct(ctx context.Context, id, lang string, in domain.ProductInput) (domain.Product, error) {
	db := postgres.DB(ctx, r.pool)
	var row pgx.Row
	if id == "" {
		row = db.QueryRow(ctx, `
            INSERT INTO products (category_id, price, title, description, title_en, description_en)
            VALUES ($1, $2, $3, $4, CASE WHEN $5 = 'en' THEN $3 END, CASE WHEN $5 = 'en' THEN $4 END)
            RETURNING id`, in.CategoryID, *in.Price, in.Title, *in.Description, lang)
	} else if lang == "en" {
		row = db.QueryRow(ctx, `
            UPDATE products SET category_id=$1, price=$2, title_en=$3, description_en=$4
            WHERE id=$5 RETURNING id`, in.CategoryID, *in.Price, in.Title, *in.Description, id)
	} else {
		row = db.QueryRow(ctx, `
            UPDATE products SET category_id=$1, price=$2, title=$3, description=$4
            WHERE id=$5 RETURNING id`, in.CategoryID, *in.Price, in.Title, *in.Description, id)
	}
	if err := row.Scan(&id); err != nil {
		if foreignKeyError(err) {
			return domain.Product{}, problem.Invalid("Укажите название, категорию и неотрицательную цену в копейках.")
		}
		return domain.Product{}, missing(err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM product_images WHERE product_id=$1", id); err != nil {
		return domain.Product{}, err
	}
	_, err := db.Exec(ctx, `
        INSERT INTO product_images (product_id, image_id, position)
        SELECT $1, image_id::uuid, n-1 FROM unnest($2::text[]) WITH ORDINALITY AS files(image_id, n)`, id, in.ImageIDs)
	if foreignKeyError(err) {
		return domain.Product{}, problem.Invalid("Одно из изображений не найдено.")
	}
	if err != nil {
		return domain.Product{}, err
	}
	return r.Product(ctx, id, lang)
}

func (r *Repository) DeleteProduct(ctx context.Context, id string) error {
	return r.deleteRow(ctx, "DELETE FROM products WHERE id=$1", id)
}

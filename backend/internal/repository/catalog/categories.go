package catalog

import (
	"context"

	"github.com/jackc/pgx/v5"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

const categorySelect = `
    SELECT id, CASE WHEN $1 = 'en' THEN coalesce(title_en, title) ELSE title END,
        CASE WHEN $1 = 'en' THEN coalesce(description_en, description) ELSE description END
    FROM categories`

func (r *Repository) Categories(ctx context.Context, lang string) ([]domain.Category, error) {
	rows, err := postgres.DB(ctx, r.pool).Query(ctx, categorySelect+" ORDER BY id", lang)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Category])
}

func (r *Repository) Category(ctx context.Context, id, lang string) (domain.Category, error) {
	var c domain.Category
	row := postgres.DB(ctx, r.pool).QueryRow(ctx, categorySelect+" WHERE id = $2", lang, id)
	err := row.Scan(&c.ID, &c.Title, &c.Description)
	return c, missing(err)
}

func (r *Repository) SaveCategory(ctx context.Context, id, lang string, in domain.CategoryInput) (domain.Category, error) {
	db := postgres.DB(ctx, r.pool)
	var row pgx.Row
	if id == "" {
		row = db.QueryRow(ctx, `
            INSERT INTO categories (title, description, title_en, description_en)
            VALUES ($1, $2, CASE WHEN $3 = 'en' THEN $1 END, CASE WHEN $3 = 'en' THEN $2 END)
            RETURNING id`, in.Title, *in.Description, lang)
	} else if lang == "en" {
		row = db.QueryRow(ctx, "UPDATE categories SET title_en=$1, description_en=$2 WHERE id=$3 RETURNING id",
			in.Title, *in.Description, id)
	} else {
		row = db.QueryRow(ctx, "UPDATE categories SET title=$1, description=$2 WHERE id=$3 RETURNING id",
			in.Title, *in.Description, id)
	}
	if err := row.Scan(&id); err != nil {
		return domain.Category{}, missing(err)
	}
	return domain.Category{ID: id, Title: in.Title, Description: *in.Description}, nil
}

func (r *Repository) DeleteCategory(ctx context.Context, id string) error {
	err := r.deleteRow(ctx, "DELETE FROM categories WHERE id=$1", id)
	if foreignKeyError(err) {
		return problem.New(409, "resource_in_use", "Сначала удалите или перенесите товары этой категории.")
	}
	return err
}

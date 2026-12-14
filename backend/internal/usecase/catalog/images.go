package catalog

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/domain/event"
)

func (u *Usecase) setURLs(images []domain.Image) {
	for i := range images {
		images[i].URL = u.storage.URL(images[i].ID)
	}
}

func (u *Usecase) UploadImage(ctx context.Context, contentType string, data []byte) (domain.Image, error) {
	ext, err := domain.ImageExtension(contentType, data)
	if err != nil {
		return domain.Image{}, err
	}
	id := uuid.NewString()
	key := "uploads/" + id + "." + ext
	if err := u.storage.Put(ctx, key, contentType, data); err != nil {
		return domain.Image{}, err
	}
	image := domain.Image{ID: id, URL: u.storage.URL(id), StorageKey: key}
	if err := u.repo.AddImage(ctx, image); err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return domain.Image{}, errors.Join(err, u.storage.Delete(cleanup, key))
	}
	return image, nil
}

func (u *Usecase) DeleteImage(ctx context.Context, id string) error {
	return u.tx.Do(ctx, func(ctx context.Context) error {
		key, err := u.repo.DeleteImage(ctx, id)
		if err != nil {
			return err
		}
		return u.events.Enqueue(ctx, event.ImageDelete, map[string]string{"key": key})
	})
}

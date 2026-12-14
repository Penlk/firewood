package catalog

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

const MaxImageBytes = 10 << 20

func TooLarge() error {
	return problem.New(413, "payload_too_large", "Изображение должно быть не больше 10 МБ.")
}

func ImageExtension(contentType string, data []byte) (string, error) {
	if len(data) > MaxImageBytes {
		return "", TooLarge()
	}
	formats := map[string]string{"image/jpeg": "jpeg", "image/png": "png", "image/webp": "webp"}
	expected, ok := formats[contentType]
	if !ok {
		return "", problem.New(415, "unsupported_media_type", "Поддерживаются JPEG, PNG и WebP.")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != expected || cfg.Width <= 0 || cfg.Height <= 0 {
		return "", problem.New(415, "unsupported_media_type", "Файл не соответствует формату.")
	}
	if cfg.Width > 25_000_000/cfg.Height {
		return "", problem.New(413, "payload_too_large", "Разрешение изображения превышает 25 мегапикселей.")
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return "", problem.New(415, "unsupported_media_type", "Файл не соответствует формату.")
	}
	return format, nil
}

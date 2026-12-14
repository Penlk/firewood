package catalog

import (
	"errors"
	"io"
	"mime"
	"net/http"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/http/httpx"
)

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxImageBytes+64<<10)
	data, contentType, err := readImage(r)
	if err != nil {
		httpx.Error(w, err)
		return
	}
	image, err := h.service.UploadImage(r.Context(), contentType, data)
	respond(w, http.StatusCreated, image, err)
}

func fileError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return domain.TooLarge()
	}
	return problem.Invalid("Выберите изображение.")
}

func readImage(r *http.Request) ([]byte, string, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		return nil, "", problem.Invalid("Выберите изображение.")
	}
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, "", fileError(err)
	}
	file, err := reader.NextPart()
	if err != nil || file.FormName() != "file" || file.FileName() == "" {
		return nil, "", fileError(err)
	}
	data, err := io.ReadAll(io.LimitReader(file, domain.MaxImageBytes+1))
	if err != nil {
		return nil, "", fileError(err)
	}
	if len(data) > domain.MaxImageBytes {
		return nil, "", domain.TooLarge()
	}
	if _, err := reader.NextPart(); err != io.EOF {
		return nil, "", fileError(err)
	}
	contentType, _, err := mime.ParseMediaType(file.Header.Get("Content-Type"))
	if err != nil {
		return nil, "", problem.New(415, "unsupported_media_type", "Поддерживаются JPEG, PNG и WebP.")
	}
	return data, contentType, nil
}

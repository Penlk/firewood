package media

import (
	"context"
	"io"
	"net/http"
	"strconv"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/http/httpx"
)

type images interface {
	ImageKey(context.Context, string) (string, error)
}
type storage interface {
	Open(context.Context, string) (io.ReadCloser, string, int64, error)
}

func Handler(repo images, files storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !httpx.UUID(id) {
			httpx.Error(w, problem.Invalid("Некорректный UUID."))
			return
		}
		key, err := repo.ImageKey(r.Context(), id)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		file, contentType, size, err := files.Open(r.Context(), key)
		if err != nil {
			httpx.Error(w, err)
			return
		}
		defer file.Close()
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		w.Header().Set("Cache-Control", "public, max-age=3600")
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, file)
		}
	}
}

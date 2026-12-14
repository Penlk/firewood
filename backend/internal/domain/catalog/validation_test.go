package catalog

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

func TestProductRequiresExplicitPriceAndOrderedUniqueIDs(t *testing.T) {
	var price int64
	var description string
	id := "8e81b0fc-8d7e-41bb-ba38-641821720e29"
	product := ProductInput{CategoryID: uuid.NewString(), Title: "Дрова", Description: &description, Price: &price}
	for _, ids := range [][]string{nil, {id, strings.ToUpper(id)}, {"bad"}} {
		product.ImageIDs = ids
		if product.Validate() == nil {
			t.Fatalf("accepted invalid image IDs %v", ids)
		}
	}
	product.ImageIDs = []string{}
	if err := product.Validate(); err != nil {
		t.Fatal(err)
	}
	product.Price = nil
	if product.Validate() == nil {
		t.Fatal("missing price accepted")
	}
}

func TestImageValidation(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if ext, err := ImageExtension("image/png", buf.Bytes()); err != nil || ext != "png" {
		t.Fatalf("valid image: %s %v", ext, err)
	}
	cases := []struct {
		media  string
		data   []byte
		status int
	}{
		{"image/png", buf.Bytes()[:buf.Len()-5], 415},
		{"image/jpeg", buf.Bytes(), 415},
		{"image/svg+xml", []byte("<svg/>"), 415},
		{"image/webp", make([]byte, MaxImageBytes+1), 413},
	}
	for _, tc := range cases {
		_, err := ImageExtension(tc.media, tc.data)
		var p *problem.Problem
		if !errors.As(err, &p) || p.Status != tc.status {
			t.Errorf("%s: expected %d, got %v", tc.media, tc.status, err)
		}
	}
}

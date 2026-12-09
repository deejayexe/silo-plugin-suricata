package review

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPosterForCatalogAndAnalysis(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/catalog/items/movie:42":
			if r.URL.Query().Get("image_size") != "small" || r.URL.Query().Has("library_id") {
				t.Errorf("expected a small global catalog poster, got %s", r.URL.RawQuery)
			}
			json.NewEncoder(w).Encode(map[string]string{"poster_url": "/images/movie.webp"})
		case "/api/v2/catalog/items/episode:5":
			if r.URL.Query().Get("library_id") != "tv" {
				t.Errorf("expected the scan library, got %s", r.URL.RawQuery)
			}
			json.NewEncoder(w).Encode(map[string]string{"poster_url": "/images/episode.webp"})
		case "/api/v2/catalog/items/series:8":
			json.NewEncoder(w).Encode(map[string]string{})
		case "/images/movie.webp", "/images/episode.webp":
			if r.Header.Get("Authorization") != "" {
				t.Error("artwork request carried the API key")
			}
			w.Header().Set("Content-Type", "image/webp")
			w.Write([]byte(r.URL.Path))
		default:
			t.Errorf("unexpected Silo request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	h := NewHandler()
	cfg := DefaultConfig()
	cfg.APIKey = "test"
	client, err := NewClient(server.URL, cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.client = client
	h.scan = Scan{ID: "scan", Library: "tv", Groups: []Group{{ID: "group", ItemID: "episode:5"}}}

	for _, test := range []struct {
		name  string
		query map[string]any
		code  int32
		image string
	}{
		{"catalog", map[string]any{"catalog_id": "movie:42"}, http.StatusOK, "/images/movie.webp"},
		{"analysis", map[string]any{"group": "group", "scan_id": "scan"}, http.StatusOK, "/images/episode.webp"},
		{"missing poster", map[string]any{"catalog_id": "series:8"}, http.StatusNotFound, ""},
		{"invalid title", map[string]any{"catalog_id": "a/b"}, http.StatusBadRequest, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			res := historyRequest(h, "GET", "/poster", test.query, nil)
			if res.StatusCode != test.code {
				t.Fatalf("HTTP %d: %s", res.StatusCode, res.Body)
			}
			if test.image != "" && (res.Headers["Content-Type"] != "image/webp" || string(res.Body) != test.image) {
				t.Fatalf("incorrect poster response: %s", res.Body)
			}
		})
	}
}

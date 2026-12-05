package review

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
)

func newCatalogFixture(t *testing.T, alias, multipart bool) (*Handler, []string, *atomic.Int32) {
	t.Helper()
	root := t.TempDir()
	paths := []string{
		filepath.Join(root, "UHD", "Film.2160p.REMUX.mkv"),
		filepath.Join(root, "HD", "Film.1080p.AV1.mkv"),
		filepath.Join(root, "HD", "Film.1080p.HEVC.mkv"),
	}
	for i, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if alias && i != 0 {
			if err := os.Symlink(paths[0], path); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(path, []byte("media"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	files := []member{
		{ID: "remux", Library: "uhd", Path: paths[0]},
		{ID: "av1", Library: "hd", Path: paths[1]},
		{ID: "hevc", Library: "hd", Path: paths[2]},
	}
	versions := []Version{
		{ID: "remux", Path: paths[0], Size: 5, Resolution: "2160p", Codec: "hevc"},
		{ID: "av1", Path: paths[1], Size: 5, Resolution: "1080p", Codec: "av1"},
		{ID: "hevc", Path: paths[2], Size: 5, Resolution: "1080p", Codec: "hevc"},
	}
	if multipart {
		versions[0].MultiEnd = 2
	}
	var versionCount atomic.Int32
	versionCount.Store(int32(len(versions)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var result any
		switch r.URL.Path {
		case "/api/v2/account/me":
			result = map[string]string{"role": "admin"}
		case "/api/v2/profiles":
			result = map[string]any{"items": []Profile{{ID: "main", Name: "Administrator", Primary: true}}}
		case "/api/v2/catalog":
			if q.Has("library_id") || q.Get("limit") != "24" {
				t.Error("catalog query is not global and paginated", q)
			}
			switch q.Get("type") {
			case "movie":
				if q.Get("q") != "" && q.Get("q") != "Film" {
					t.Error("unexpected search", q)
				}
				if q.Get("cursor") == "more" {
					result = map[string]any{"items": []Item{{ID: "other", Type: "movie", Title: "Other Film"}}}
				} else if q.Get("q") == "Film" {
					result = map[string]any{"items": []Item{{ID: "film", Type: "movie", Title: "Film"}}, "page": map[string]any{"has_more": true, "next_cursor": "more"}}
				} else {
					result = map[string]any{"items": []Item{{ID: "film", Type: "movie", Title: "Film"}}}
				}
			case "series":
				result = map[string]any{"items": []Item{{ID: "show", Type: "series", Title: "Show"}}}
			}
		case "/api/v2/catalog/series/show/seasons":
			result = map[string]any{"items": []catalogSeason{{Number: 1, Title: "Season 1"}}}
		case "/api/v2/catalog/series/show/seasons/1/episodes":
			result = map[string]any{"items": []catalogEpisode{{ID: "episode", Number: 1, Title: "Pilot"}}}
		case "/api/v2/catalog/items/film":
			result = Item{ID: "film", Type: "movie", Title: "Film"}
		case "/api/v2/catalog/items/episode":
			result = catalogDetails{Item: Item{ID: "episode", Type: "episode", Title: "Pilot"}, SeriesID: "show"}
		case "/api/v2/catalog/items/film/versions", "/api/v2/catalog/items/episode/versions":
			if q.Has("library_id") {
				t.Error("version lookup is scoped to one library", q)
			}
			count := int(versionCount.Load())
			if r.URL.Path == "/api/v2/catalog/items/episode/versions" {
				count = min(count, 2)
			}
			result = map[string]any{"items": versions[:count]}
		case "/api/v2/admin/items/film/files", "/api/v2/admin/items/show/files":
			result = map[string]any{"items": files}
		case "/api/v2/user/libraries":
			result = map[string]any{"items": []Library{{ID: "uhd", Name: "Movies 4K"}, {ID: "hd", Name: "Movies HD"}}}
		}
		if result == nil {
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(result); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	h := NewHandler()
	cfg := DefaultConfig()
	cfg.APIKey = "test"
	cfg.BaseURL = server.URL
	cfg.MediaRoots = root
	cfg.DeleteEnabled = true
	h.cfg = cfg
	var err error
	h.client, err = NewClient(server.URL, cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.client.interval = 0
	return h, paths, &versionCount
}

func decodeCatalogResponse[T any](t *testing.T, response *pluginv1.HandleHTTPResponse) T {
	t.Helper()
	if response.GetStatusCode() != http.StatusOK {
		t.Fatalf("HTTP %d: %s", response.GetStatusCode(), response.GetBody())
	}
	var out T
	if err := json.Unmarshal(response.GetBody(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCatalogBrowseAndDeleteAcrossLibraries(t *testing.T) {
	h, paths, _ := newCatalogFixture(t, false, false)
	titles := decodeCatalogResponse[page[Item]](t, historyRequest(h, "GET", "/catalog", map[string]any{"type": "movie", "q": "Film"}, nil))
	if len(titles.Items) != 1 || titles.Items[0].ID != "film" || titles.Page.NextCursor != "more" {
		t.Fatal(titles)
	}
	next := decodeCatalogResponse[page[Item]](t, historyRequest(h, "GET", "/catalog", map[string]any{"type": "movie", "q": "Film", "cursor": titles.Page.NextCursor}, nil))
	if len(next.Items) != 1 || next.Items[0].ID != "other" || next.Page.HasMore {
		t.Fatal(next)
	}
	details := decodeCatalogResponse[struct {
		Versions []Version `json:"versions"`
	}](t, historyRequest(h, "GET", "/catalog", map[string]any{"view": "versions", "id": "film"}, nil))
	if len(details.Versions) != 3 || details.Versions[0].LibraryName != "Movies 4K" ||
		details.Versions[1].LibraryName != "Movies HD" || details.Versions[1].Codec != "av1" {
		t.Fatal(details)
	}

	body := map[string]string{"csrf": h.csrf, "content_id": "film", "file_id": "remux"}
	preview := decodeCatalogResponse[map[string]any](t, historyRequest(h, "POST", "/catalog/delete/preview", nil, body))
	if preview["path"] != paths[0] || preview["keep_path"] != paths[1] || preview["keep_library"] != "Movies HD" {
		t.Fatal(preview)
	}
	if _, err := os.Stat(paths[0]); err != nil {
		t.Fatalf("preview changed the disk: %v", err)
	}
	body["token"] = preview["token"].(string)
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	otherUser, err := h.Handle(context.Background(), &pluginv1.HandleHTTPRequest{
		Method: "POST", Path: "/catalog/delete/confirm", Body: raw,
		Headers: map[string]string{"Content-Type": "application/json", "X-Silo-User-Role": "admin", "X-Silo-User-Id": "other-admin"},
	})
	if err != nil || otherUser.StatusCode != http.StatusConflict {
		t.Fatal("confirmation accepted from a different administrator", otherUser, err)
	}
	decodeCatalogResponse[map[string]any](t, historyRequest(h, "POST", "/catalog/delete/confirm", nil, body))
	if _, err := os.Stat(paths[0]); !os.IsNotExist(err) {
		t.Fatalf("selected file was not removed: %v", err)
	}
	for _, path := range paths[1:] {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("another version was removed: %v", err)
		}
	}
	if h.scan.Status != "idle" || historyRequest(h, "POST", "/catalog/delete/confirm", nil, body).StatusCode != http.StatusConflict {
		t.Fatal("catalog deletion changed the analysis or allowed replay")
	}
}

func TestCatalogEpisodeListsOnlyItsOwnVersions(t *testing.T) {
	h, _, _ := newCatalogFixture(t, false, false)
	shows := decodeCatalogResponse[page[Item]](t, historyRequest(h, "GET", "/catalog", map[string]any{"type": "series"}, nil))
	if len(shows.Items) != 1 || shows.Items[0].ID != "show" {
		t.Fatal(shows)
	}
	seasons := decodeCatalogResponse[page[catalogSeason]](t, historyRequest(h, "GET", "/catalog", map[string]any{"view": "seasons", "id": "show"}, nil))
	if len(seasons.Items) != 1 || seasons.Items[0].Number != 1 {
		t.Fatal(seasons)
	}
	episodes := decodeCatalogResponse[page[catalogEpisode]](t, historyRequest(h, "GET", "/catalog", map[string]any{"view": "episodes", "id": "show", "season": "1"}, nil))
	if len(episodes.Items) != 1 || episodes.Items[0].ID != "episode" {
		t.Fatal(episodes)
	}
	details := decodeCatalogResponse[struct {
		Versions []Version `json:"versions"`
	}](t, historyRequest(h, "GET", "/catalog", map[string]any{"view": "versions", "id": "episode"}, nil))
	if len(details.Versions) != 2 || details.Versions[1].LibraryID != "hd" {
		t.Fatal(details)
	}
	body := map[string]string{"csrf": h.csrf, "content_id": "episode", "file_id": "hevc"}
	if res := historyRequest(h, "POST", "/catalog/delete/preview", nil, body); res.StatusCode != http.StatusConflict {
		t.Fatalf("another episode's file was accepted: %s", res.Body)
	}
}

func TestCatalogDeletionRechecksExactPairAndProtectsLastCopy(t *testing.T) {
	for _, scenario := range []string{"keeper removed", "target replaced", "same path", "missing catalog copies", "multi-episode", "outside roots", "disabled"} {
		t.Run(scenario, func(t *testing.T) {
			h, paths, _ := newCatalogFixture(t, scenario == "same path", scenario == "multi-episode")
			body := map[string]string{"csrf": h.csrf, "content_id": "film", "file_id": "remux"}
			route := "/catalog/delete/preview"
			want := http.StatusConflict
			switch scenario {
			case "disabled":
				h.cfg.DeleteEnabled = false
				want = http.StatusForbidden
			case "outside roots":
				h.cfg.MediaRoots = filepath.Dir(paths[1])
			case "missing catalog copies":
				for _, path := range paths[1:] {
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
			case "keeper removed", "target replaced":
				preview := decodeCatalogResponse[map[string]any](t, historyRequest(h, "POST", route, nil, body))
				body["token"] = preview["token"].(string)
				route = "/catalog/delete/confirm"
				if scenario == "keeper removed" {
					if err := os.Remove(paths[1]); err != nil {
						t.Fatal(err)
					}
				} else {
					replacement := paths[0] + ".new"
					if err := os.WriteFile(replacement, []byte("media"), 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(replacement, paths[0]); err != nil {
						t.Fatal(err)
					}
				}
			}
			if res := historyRequest(h, "POST", route, nil, body); res.StatusCode != int32(want) {
				t.Fatalf("expected HTTP %d: %s", want, res.Body)
			}
			if _, err := os.Stat(paths[0]); err != nil {
				t.Fatal("target removed by a rejected request", err)
			}
		})
	}
}

func TestCatalogDeletingOnlyVersionRequiresExplicitConfirmation(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		item      string
		newCopy   bool
		multipart bool
	}{
		{name: "movie", item: "film"},
		{name: "episode", item: "episode"},
		{name: "another version appeared", item: "film", newCopy: true},
		{name: "only version spans episodes", item: "episode", multipart: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			h, paths, versionCount := newCatalogFixture(t, false, scenario.multipart)
			versionCount.Store(1)
			body := map[string]string{"csrf": h.csrf, "content_id": scenario.item, "file_id": "remux"}
			preview := historyRequest(h, "POST", "/catalog/delete/preview", nil, body)
			if scenario.multipart {
				if preview.StatusCode != http.StatusConflict {
					t.Fatalf("multi-episode file accepted: %s", preview.Body)
				}
				return
			}
			plan := decodeCatalogResponse[struct {
				Token       string `json:"token"`
				KeepPath    string `json:"keep_path"`
				LastVersion bool   `json:"last_version"`
			}](t, preview)
			if !plan.LastVersion || plan.KeepPath != "" || plan.Token == "" {
				t.Fatal(plan)
			}

			body["token"] = plan.Token
			if res := historyRequest(h, "POST", "/catalog/delete/confirm", nil, body); res.StatusCode != http.StatusConflict {
				t.Fatalf("deleted without acknowledging only version: %s", res.Body)
			}
			if _, err := os.Stat(paths[0]); err != nil {
				t.Fatalf("preview or rejected confirmation changed the file: %v", err)
			}
			if scenario.newCopy {
				versionCount.Store(2)
			}
			payload, err := json.Marshal(map[string]any{
				"csrf": h.csrf, "content_id": scenario.item, "file_id": "remux",
				"token": plan.Token, "last_version": true,
			})
			if err != nil {
				t.Fatal(err)
			}
			req := &pluginv1.HandleHTTPRequest{
				Method: "POST", Path: "/catalog/delete/confirm", Body: payload,
				Headers: map[string]string{"X-Silo-User-Role": "admin", "X-Silo-User-Id": "admin", "Content-Type": "application/json"},
			}
			response, err := h.Handle(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if scenario.newCopy {
				if response.StatusCode != http.StatusConflict {
					t.Fatalf("deletion with outdated warning accepted: %s", response.Body)
				}
				if _, err := os.Stat(paths[0]); err != nil {
					t.Fatal("target removed after versions changed", err)
				}
				return
			}
			decodeCatalogResponse[map[string]any](t, response)
			if _, err := os.Stat(paths[0]); !os.IsNotExist(err) {
				t.Fatalf("reviewed version was not removed: %v", err)
			}
			for _, path := range paths[1:] {
				if _, err := os.Stat(path); err != nil {
					t.Fatalf("another file was removed: %v", err)
				}
			}
		})
	}
}

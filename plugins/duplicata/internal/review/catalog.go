package review

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
)

type catalogSeason struct {
	Number int    `json:"season_number"`
	Title  string `json:"title"`
}

type catalogEpisode struct {
	ID     string `json:"content_id"`
	Number int    `json:"episode_number"`
	Title  string `json:"title"`
}

type catalogDetails struct {
	Item
	SeriesID string `json:"series_id"`
}

type catalogDeletePlan struct {
	Token, User, Item, Type string
	Target, Keeper          Version
	Expires                 time.Time
}

func validCatalogID(id string) bool {
	return id != "" && len(id) <= 512 && id != "." && id != ".." && !strings.ContainsAny(id, "/\\")
}

func (h *Handler) browseCatalog(ctx context.Context, req *pluginv1.HandleHTTPRequest) *pluginv1.HandleHTTPResponse {
	h.mu.Lock()
	cfg := h.cfg
	h.mu.Unlock()
	client, err := h.connect(ctx)
	if err != nil {
		return failure(http.StatusBadGateway, err)
	}

	view := queryString(req, "view")
	if view == "" {
		kind := queryString(req, "type")
		if kind != "movie" && kind != "series" {
			return failure(http.StatusBadRequest, errors.New("Choose movies or series"))
		}
		search, cursor := strings.TrimSpace(queryString(req, "q")), queryString(req, "cursor")
		if len(search) > 400 || len(cursor) > 4096 {
			return failure(http.StatusBadRequest, errors.New("Search or page cursor is too long"))
		}
		query := url.Values{"type": {kind}, "limit": {"24"}}
		if search != "" {
			query.Set("q", search)
		} else {
			query.Set("sort", "title")
		}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		var titles page[Item]
		if err = client.get(ctx, "/catalog", query, &titles); err != nil {
			return catalogFailure(err)
		}
		if titles.Items == nil || titles.Page.HasMore && (titles.Page.NextCursor == "" || titles.Page.NextCursor == cursor) {
			return failure(http.StatusBadGateway, errors.New("Invalid catalog page from Silo"))
		}
		return jsonResponse(http.StatusOK, titles)
	}

	id := queryString(req, "id")
	if !validCatalogID(id) {
		return failure(http.StatusBadRequest, errors.New("Invalid catalog title"))
	}
	series := "/catalog/series/" + url.PathEscape(id) + "/seasons"
	switch view {
	case "seasons":
		seasons, err := collection[catalogSeason](ctx, client, series, url.Values{"include_artwork": {"false"}})
		if err != nil {
			return catalogFailure(err)
		}
		return jsonResponse(http.StatusOK, map[string]any{"items": append([]catalogSeason{}, seasons...)})
	case "episodes":
		season, err := strconv.Atoi(queryString(req, "season"))
		if err != nil || season < 0 {
			return failure(http.StatusBadRequest, errors.New("Choose a season"))
		}
		episodes, err := collection[catalogEpisode](ctx, client, series+"/"+strconv.Itoa(season)+"/episodes", url.Values{})
		if err != nil {
			return catalogFailure(err)
		}
		return jsonResponse(http.StatusOK, map[string]any{"items": append([]catalogEpisode{}, episodes...)})
	case "versions":
		details, versions, err := client.catalogVersions(ctx, id, cfg)
		if err != nil {
			return catalogFailure(err)
		}
		return jsonResponse(http.StatusOK, map[string]any{"item": details.Item, "versions": versions, "delete_enabled": cfg.DeleteEnabled})
	default:
		return failure(http.StatusBadRequest, errors.New("Unknown catalog view"))
	}
}

func catalogFailure(err error) *pluginv1.HandleHTTPResponse {
	var upstream *siloHTTPError
	if errors.As(err, &upstream) && upstream.Status == http.StatusNotFound {
		return failure(http.StatusNotFound, errors.New("This title is no longer available in Silo"))
	}
	return failure(http.StatusBadGateway, err)
}

func (c *Client) catalogVersions(ctx context.Context, id string, cfg Config) (catalogDetails, []Version, error) {
	var details catalogDetails
	if err := c.get(ctx, "/catalog/items/"+url.PathEscape(id), url.Values{}, &details); err != nil {
		return details, nil, err
	}
	owner := id
	switch details.Type {
	case "movie":
	case "episode":
		if !validCatalogID(details.SeriesID) {
			return details, nil, errors.New("Silo did not identify the episode's series")
		}
		owner = details.SeriesID
	default:
		return details, nil, errors.New("File review is available for movies and episodes")
	}
	if details.ID != id {
		return details, nil, errors.New("Silo returned a different catalog title")
	}
	versions, err := c.Versions(ctx, id, "")
	if err != nil || len(versions) == 0 {
		return details, []Version{}, err
	}

	// The catalog version list establishes which files play this exact movie or
	// episode. The administrative list establishes each file's library and path.
	rows, err := c.itemFiles(ctx, owner)
	if err != nil {
		return details, nil, err
	}
	libraries, err := c.Libraries(ctx)
	if err != nil {
		return details, nil, err
	}
	byLibrary := make(map[string]string, len(libraries))
	for _, library := range libraries {
		byLibrary[library.ID] = library.Name
	}
	members := make(map[string]member, len(rows))
	for _, row := range rows {
		if _, exists := members[row.ID]; exists {
			return details, nil, errors.New("Silo returned ambiguous file membership")
		}
		members[row.ID] = row
	}
	seen := make(map[string]bool, len(versions))
	for i := range versions {
		v := &versions[i]
		if !validCatalogID(v.ID) || seen[v.ID] {
			return details, nil, errors.New("Silo returned ambiguous versions")
		}
		seen[v.ID] = true
		row := members[v.ID]
		library, available := byLibrary[row.Library]
		v.Ready, v.Deleted = false, false
		v.LibraryID, v.LibraryName, v.ResolvedPath = "", "", ""
		if !available || row.Path == "" || (v.Path != "" && v.Path != row.Path) {
			v.Blocked = "Could not verify the file's library and path"
			v.Path = ""
			continue
		}
		v.LibraryID, v.LibraryName, v.Path = row.Library, library, row.Path
		if cfg.DeleteEnabled {
			captureFile(v, cfg.MediaRoots)
		}
	}
	return details, versions, nil
}

func (h *Handler) catalogDeletion(ctx context.Context, req *pluginv1.HandleHTTPRequest, confirm bool) *pluginv1.HandleHTTPResponse {
	var input struct {
		Item        string `json:"content_id"`
		File        string `json:"file_id"`
		Token       string `json:"token"`
		LastVersion bool   `json:"last_version"`
	}
	if json.Unmarshal(req.Body, &input) != nil || !validCatalogID(input.Item) || !validCatalogID(input.File) {
		return failure(http.StatusBadRequest, errors.New("Select a catalog version"))
	}
	user := header(req, "X-Silo-User-Id")
	expired := errors.New("Confirmation expired; review the file again")
	h.mu.Lock()
	cfg, revision, plan := h.cfg, h.configRevision, h.catalogPlan
	if !cfg.DeleteEnabled {
		h.mu.Unlock()
		return failure(http.StatusForbidden, errors.New("Deletion is disabled in settings"))
	}
	if confirm {
		if plan.Token == "" || plan.Token != input.Token || plan.User != user ||
			plan.Item != input.Item || plan.Target.ID != input.File || time.Now().After(plan.Expires) {
			h.mu.Unlock()
			return failure(http.StatusConflict, expired)
		}
		if input.LastVersion != (plan.Keeper.ID == "") {
			h.mu.Unlock()
			return failure(http.StatusConflict, errors.New("Confirm the deletion shown in the review"))
		}
		h.catalogPlan = catalogDeletePlan{}
	}
	h.mu.Unlock()

	client, err := h.connect(ctx)
	if err != nil {
		return failure(http.StatusBadGateway, err)
	}
	details, versions, err := client.catalogVersions(ctx, input.Item, cfg)
	if err != nil {
		return catalogFailure(err)
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if revision != h.configRevision {
		return failure(http.StatusConflict, expired)
	}
	if confirm && (time.Now().After(plan.Expires) || plan.Type != details.Type) {
		return failure(http.StatusConflict, expired)
	}
	if err = ctx.Err(); err != nil {
		return failure(http.StatusConflict, err)
	}
	lastVersion := len(versions) == 1
	if confirm && input.LastVersion != lastVersion {
		return failure(http.StatusConflict, errors.New("The available versions changed; review the file again"))
	}
	targetIndex := -1
	for i, v := range versions {
		if v.ID == input.File {
			targetIndex = i
			break
		}
	}
	if targetIndex < 0 || !versions[targetIndex].Ready || versions[targetIndex].WriteBlocked != "" {
		return failure(http.StatusConflict, errors.New("The selected file is unavailable for deletion"))
	}
	target := versions[targetIndex]
	if confirm && !sameReviewedVersion(target, plan.Target) {
		return failure(http.StatusConflict, errors.New("The selected file changed; review it again"))
	}
	targetFile, err := openReviewedFile(target, cfg.MediaRoots)
	if err != nil {
		return failure(http.StatusConflict, err)
	}
	defer targetFile.close()
	if lastVersion {
		if confirm {
			return h.removeVersion(targetFile, nil, details.Type)
		}
		return h.previewCatalogDeletion(user, details, target, Version{}, targetFile)
	}
	for _, keeper := range versions {
		if !keeper.Ready || keeper.ID == target.ID || confirm && !sameReviewedVersion(keeper, plan.Keeper) {
			continue
		}
		keeperFile, err := openReviewedFile(keeper, cfg.MediaRoots)
		if err != nil {
			continue
		}
		same, err := sameFileEntry(targetFile, keeperFile)
		if err != nil || same || keeperFile.check() != nil {
			keeperFile.close()
			continue
		}
		defer keeperFile.close()
		if confirm {
			return h.removeVersion(targetFile, keeperFile, details.Type)
		}
		return h.previewCatalogDeletion(user, details, target, keeper, targetFile)
	}
	return failure(http.StatusConflict, errors.New("Another verified file path must remain; review the versions again"))
}

// A plan with no keeper is created only when the catalog returned one version.
func (h *Handler) previewCatalogDeletion(user string, item catalogDetails, target, keeper Version, file *heldFile) *pluginv1.HandleHTTPResponse {
	if err := file.check(); err != nil {
		return failure(http.StatusConflict, err)
	}
	if err := file.writable(); err != nil {
		return failure(http.StatusConflict, err)
	}
	plan := catalogDeletePlan{
		Token: token(), User: user, Item: item.ID, Type: item.Type,
		Target: target, Keeper: keeper, Expires: time.Now().Add(time.Minute),
	}
	h.catalogPlan = plan
	return jsonResponse(http.StatusOK, map[string]any{
		"token": plan.Token, "size": target.Size, "path": file.path, "library": target.LibraryName,
		"last_version": keeper.ID == "", "keep_path": keeper.ResolvedPath, "keep_library": keeper.LibraryName,
	})
}

func sameReviewedVersion(current, reviewed Version) bool {
	return current.ID == reviewed.ID && current.LibraryID == reviewed.LibraryID &&
		current.Path == reviewed.Path && current.ResolvedPath == reviewed.ResolvedPath && current.Snapshot == reviewed.Snapshot
}

func openReviewedFile(v Version, roots string) (*heldFile, error) {
	f, err := holdFile(v.Path, roots)
	if err != nil {
		return nil, err
	}
	if f.stamp != v.Snapshot || f.path != v.ResolvedPath {
		f.close()
		return nil, errors.New("The file changed; review it again")
	}
	return f, nil
}

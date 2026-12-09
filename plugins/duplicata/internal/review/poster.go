package review

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
)

func (h *Handler) poster(ctx context.Context, req *pluginv1.HandleHTTPRequest) (*pluginv1.HandleHTTPResponse, error) {
	item := queryString(req, "catalog_id")
	query := url.Values{}
	if item != "" {
		if !validCatalogID(item) {
			return failure(http.StatusBadRequest, errors.New("Invalid catalog title")), nil
		}
		query.Set("image_size", "small")
	} else {
		groupID := queryString(req, "group")
		h.mu.Lock()
		selected := h.selectedScanLocked(queryString(req, "scan_id"))
		if selected != nil {
			query.Set("library_id", selected.Library)
			for _, group := range selected.Groups {
				if group.ID == groupID {
					item = group.ItemID
					break
				}
			}
		}
		h.mu.Unlock()
		if item == "" {
			return failure(http.StatusNotFound, errors.New("No image")), nil
		}
	}

	client, err := h.connect(ctx)
	if err != nil {
		return failure(http.StatusBadGateway, err), nil
	}
	// Ask Silo for fresh signed artwork using the configured profile.
	var detail struct {
		Poster string `json:"poster_url"`
	}
	if err = client.get(ctx, "/catalog/items/"+url.PathEscape(item), query, &detail); err != nil {
		return failure(http.StatusBadGateway, err), nil
	}
	base, err := url.Parse(client.base + "/")
	if err != nil {
		return failure(http.StatusBadGateway, errors.New("Invalid Silo URL")), nil
	}
	imageURL, err := base.Parse(detail.Poster)
	if err != nil || detail.Poster == "" || imageURL.User != nil || imageURL.Host != base.Host || imageURL.Scheme != base.Scheme {
		return failure(http.StatusNotFound, errors.New("Image unavailable on this server")), nil
	}
	if err = client.pace(ctx); err != nil {
		return failure(http.StatusBadGateway, err), nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL.String(), nil)
	if err != nil {
		return failure(http.StatusBadGateway, errors.New("Invalid image")), nil
	}
	// The signed image request does not need the administrative API key.
	res, err := client.http.Do(request)
	if err != nil {
		return failure(http.StatusBadGateway, errors.New("Could not load the poster")), nil
	}
	defer res.Body.Close()
	mediaType, _, _ := strings.Cut(res.Header.Get("Content-Type"), ";")
	if res.StatusCode != http.StatusOK ||
		(mediaType != "image/jpeg" && mediaType != "image/png" && mediaType != "image/webp" && mediaType != "image/avif") {
		return failure(http.StatusNotFound, errors.New("No poster")), nil
	}
	const posterLimit = 2 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(res.Body, posterLimit+1))
	if err != nil || len(data) > posterLimit {
		return failure(http.StatusRequestEntityTooLarge, errors.New("Image too large")), nil
	}
	return response(http.StatusOK, mediaType, data), nil
}

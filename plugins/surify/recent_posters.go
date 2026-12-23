package main

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// recentPosterLookup resolves optional artwork during one scan, sharing the
// key owner's profile and the series poster across episodes and recipients.
func (c *siloClient) recentPosterLookup(base, key, publicBase string) func(context.Context, catalogAddition) string {
	client := *c.http
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req := siloRequest{method: http.MethodGet, baseURL: base, apiKey: key}
	profileChecked := false
	posters := map[string]string{}

	return func(ctx context.Context, item catalogAddition) string {
		if poster := recentPosterURL(publicBase, item.PosterURL); poster != "" || ctx.Err() != nil {
			return poster
		}
		if !profileChecked {
			req.profileID = c.recentPosterProfile(ctx, &client, req)
			profileChecked = ctx.Err() == nil || req.profileID != ""
		}
		if req.profileID == "" {
			return ""
		}
		ids := []string{item.ContentID}
		if item.Type == "episode" && item.SeriesID != "" && item.SeriesID != item.ContentID {
			ids = []string{item.SeriesID, item.ContentID}
		}
		for _, id := range ids {
			if poster, found := posters[id]; found {
				if poster != "" {
					return poster
				}
				continue
			}
			if ctx.Err() != nil {
				break
			}
			req.path = "/api/v2/catalog/items/" + url.PathEscape(id)
			var detail struct {
				Poster string `json:"poster_url"`
				Season string `json:"season_poster_url"`
				Series string `json:"series_poster_url"`
			}
			err := siloCall(ctx, &client, c.timeout, req, &detail)
			if err != nil {
				if isNotFound(err) {
					posters[id] = ""
				}
				continue
			}
			posters[id] = ""
			for _, candidate := range []string{detail.Poster, detail.Season, detail.Series} {
				if poster := recentPosterURL(publicBase, candidate); poster != "" {
					posters[id] = poster
					return poster
				}
			}
		}
		return ""
	}
}

func (c *siloClient) recentPosterProfile(ctx context.Context, client *http.Client, req siloRequest) string {
	req.path = "/api/v2/profiles"
	var response struct {
		Items []struct {
			ID        string `json:"id"`
			IsPrimary bool   `json:"is_primary"`
		} `json:"items"`
	}
	if err := siloCall(ctx, client, c.timeout, req, &response); err != nil {
		return ""
	}
	for _, profile := range response.Items {
		if profile.IsPrimary {
			return profile.ID
		}
	}
	return ""
}

func recentPosterURL(publicBase, raw string) string {
	if !strings.HasPrefix(raw, "/") {
		return safeMessageURL(raw)
	}
	if strings.HasPrefix(raw, "//") || safeMessageURL(publicBase) == "" {
		return ""
	}
	base, _ := url.Parse(publicBase)
	ref, err := url.Parse(raw)
	if err != nil || ref.Host != "" {
		return ""
	}
	return safeMessageURL(base.ResolveReference(ref).String())
}

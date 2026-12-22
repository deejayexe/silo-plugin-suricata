package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPosterDownloadReportsHTTPStatus(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusServiceUnavailable} {
		data, mime, err := readPoster(&http.Response{StatusCode: status, Body: http.NoBody})
		var got posterHTTPStatus
		if !errors.As(err, &got) || int(got) != status || data != nil || mime != "" {
			t.Errorf("HTTP %d: unexpected error or attachment: %v, %q, %v", status, data, mime, err)
		}
	}
}

func TestPosterDownloadKeepsValidAttachment(t *testing.T) {
	const pngHeader = "\x89PNG\r\n\x1a\n"
	response := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(pngHeader))}
	defer response.Body.Close()
	data, mime, err := readPoster(response)
	if err != nil || mime != "image/png" || string(data) != pngHeader {
		t.Fatalf("unexpected attachment: %v, %q, %v", data, mime, err)
	}
}

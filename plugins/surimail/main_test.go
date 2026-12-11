package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/manifest"
)

func TestMain(m *testing.M) {
	claimSettle = 0 // tests share one process, so there is no rival to wait for
	os.Exit(m.Run())
}

func TestSuricataPackageManifest(t *testing.T) {
	m, err := manifest.Load(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	if m.GetPluginId() != "local.surimail" {
		t.Fatalf("unexpected plugin ID %q", m.GetPluginId())
	}
	navigation := map[string]string{}
	for _, route := range m.GetHttpRoutes() {
		if path.Clean(route.GetPath()) != route.GetPath() {
			t.Errorf("non-canonical Silo route: %q", route.GetPath())
		}
		if route.GetNavigable() {
			navigation[route.GetNavigationKind()] = route.GetPath() + " " + route.GetAccess()
		}
	}
	if navigation["admin"] != "/admin admin" || navigation["user"] != "/me authenticated" {
		t.Fatalf("unexpected navigation routes: %v", navigation)
	}
	// The catalog loader uses encoding/json for protobuf configuration enums.
	var catalog pluginv1.PluginManifest
	if err := json.Unmarshal(manifestJSON, &catalog); err != nil {
		t.Fatal(err)
	}
	secretCount := 0
	for _, section := range catalog.GetGlobalConfigSchema() {
		var schema struct {
			Properties map[string]struct {
				WriteOnly bool `json:"writeOnly"`
			} `json:"properties"`
		}
		if err := json.Unmarshal([]byte(section.GetJsonSchema()), &schema); err != nil {
			t.Fatal(err)
		}
		for _, field := range section.GetAdminForm().GetFields() {
			if field.GetKey() != "api_key" && field.GetKey() != "password" {
				continue
			}
			secretCount++
			if !field.GetSecret() || !schema.Properties[field.GetKey()].WriteOnly {
				t.Fatalf("%s must be write-only", field.GetKey())
			}
		}
	}
	if secretCount != 2 {
		t.Fatalf("expected two protected credentials, found %d", secretCount)
	}
}

func TestNewInstallRequiresOptInForSelfService(t *testing.T) {
	signup := defaultSettings().SelfService
	if signup.Enabled || !signup.RequireVerification {
		t.Fatalf("unexpected self-service settings: %+v", signup)
	}
}

func TestEmbeddedLogo(t *testing.T) {
	response, err := (&routeServer{}).Handle(context.Background(), &pluginv1.HandleHTTPRequest{
		Method: http.MethodGet,
		Path:   "/brand/surimail.webp",
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.GetStatusCode() != http.StatusOK || http.DetectContentType(response.GetBody()) != "image/webp" {
		t.Fatal("logo route did not serve a WebP image")
	}
}

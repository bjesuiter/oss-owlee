package platform

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOIDCConfig(t *testing.T) {
	for _, key := range []string{"PROVIDER_NAME", "AUTO_CREATE", "CLIENT_SECRET", "CLIENT_SECRET_FILE", "ISSUER", "CLIENT_ID", "SESSION_TTL", "SCOPES", "REQUIRED_GROUP", "WORKSPACE_ID"} {
		t.Setenv("OWLEE_OIDC_"+key, "")
	}
	config := DevelopmentConfig()
	t.Setenv("OWLEE_AUTH_MODE", "local")
	if loadOIDC(&config) != nil || config.OIDC != nil {
		t.Fatal("unexpected provider")
	}
	t.Setenv("OWLEE_AUTH_MODE", "oidc")
	t.Setenv("OWLEE_OIDC_ISSUER", "https://id.example.org")
	t.Setenv("OWLEE_OIDC_CLIENT_ID", "test")
	if loadOIDC(&config) == nil {
		t.Fatal("missing secret")
	}
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte("test-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OWLEE_OIDC_CLIENT_SECRET_FILE", path)
	if err := loadOIDC(&config); err != nil {
		t.Fatal(err)
	}
	if config.OIDC.Name != "SSO" || config.OIDC.Secret != "test-secret" || !config.OIDCOnly() || config.OIDC.TTL != 8*time.Hour {
		t.Fatal("wrong defaults")
	}
	for key, value := range map[string]string{"AUTH_MODE": "unknown", "OIDC_CLIENT_SECRET": "duplicate", "OIDC_AUTO_CREATE": "true", "OIDC_ISSUER": "http://id.example.org", "OIDC_SESSION_TTL": "0s", "OIDC_SCOPES": "profile"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("OWLEE_"+key, value)
			if loadOIDC(&config) == nil {
				t.Fatal("accepted invalid configuration")
			}
		})
	}
}

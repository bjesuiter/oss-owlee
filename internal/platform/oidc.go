package platform

import (
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

type OIDCConfig struct {
	Only                           bool
	Name, Issuer, ClientID, Secret string
	Scopes                         []string
	GroupsClaim, RequiredGroup     string
	Workspace                      *ID
	TTL                            time.Duration
}

func (OIDCConfig) String() string   { return "[REDACTED]" }
func (OIDCConfig) GoString() string { return "[REDACTED]" }

// Changes to the provider or access rules require a fresh sign-in.
func (c *OIDCConfig) Policy() string {
	return HashToken(strings.Join([]string{c.Issuer, c.ClientID, c.GroupsClaim, c.RequiredGroup, c.TTL.String()}, "\x00"))
}

func loadOIDC(config *Config) error {
	mode := os.Getenv("OWLEE_AUTH_MODE")
	switch mode {
	case "", "local":
		return nil
	case "oidc", "mixed":
	default:
		return errors.New("OWLEE_AUTH_MODE must be local, mixed or oidc")
	}
	get := func(key, fallback string) string {
		if v, ok := optional("OWLEE_OIDC_" + key); ok {
			return v
		}
		return fallback
	}
	c := &OIDCConfig{
		Only:          mode == "oidc",
		Name:          get("PROVIDER_NAME", "OpenID Connect"),
		Issuer:        get("ISSUER", ""),
		ClientID:      get("CLIENT_ID", ""),
		Secret:        get("CLIENT_SECRET", ""),
		Scopes:        strings.Fields(get("SCOPES", "openid profile email groups")),
		GroupsClaim:   get("GROUPS_CLAIM", "groups"),
		RequiredGroup: get("REQUIRED_GROUP", ""),
	}
	issuer, err := url.Parse(c.Issuer)
	if err != nil || issuer.Scheme != "https" || issuer.Hostname() == "" || issuer.User != nil || strings.ContainsAny(c.Issuer, "?#") {
		return errors.New("OWLEE_OIDC_ISSUER must be an HTTPS issuer URL")
	}
	if config.Environment == Production && !config.SecureCookies() {
		return errors.New("OIDC requires HTTPS for OWLEE_PUBLIC_ORIGIN in production")
	}
	if path := get("CLIENT_SECRET_FILE", ""); path != "" {
		if c.Secret != "" {
			return errors.New("choose only one OIDC client secret source")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return errors.New("cannot read OWLEE_OIDC_CLIENT_SECRET_FILE")
		}
		c.Secret = strings.TrimSpace(string(data))
	}
	if c.ClientID == "" || c.Secret == "" || !slices.Contains(c.Scopes, "openid") {
		return errors.New("OIDC requires a client ID, secret and openid scope")
	}
	c.TTL, err = time.ParseDuration(get("SESSION_TTL", "8h"))
	if err != nil || c.TTL < time.Minute || c.TTL > 90*24*time.Hour {
		return errors.New("OWLEE_OIDC_SESSION_TTL must be between 1m and 2160h")
	}
	switch get("AUTO_CREATE", "false") {
	case "true":
		id, err := ParseID(get("WORKSPACE_ID", ""))
		if err != nil || c.RequiredGroup == "" || !slices.Contains(c.Scopes, "email") {
			return errors.New("OIDC auto-creation requires a workspace ID, required group and email scope")
		}
		c.Workspace = &id
	case "false":
	default:
		return errors.New("OWLEE_OIDC_AUTO_CREATE must be true or false")
	}
	config.OIDC = c
	return nil
}

func (c *Config) OIDCOnly() bool { return c.OIDC != nil && c.OIDC.Only }

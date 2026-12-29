package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coollabsio/owlee/internal/app"
	"github.com/coollabsio/owlee/internal/platform"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// This marker cannot be parsed as a password hash. Email recovery also
// excludes these accounts, including when the provider is turned off.
const oidcPassword = "!oidc"

func localOnly(a *app.App, next app.Handler) app.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		if a.Config.OIDCOnly() {
			return app.Forbidden("Local registration and recovery are disabled.")
		}
		return next(w, r)
	}
}

func oidcReturnPath(path string) string {
	u, err := url.ParseRequestURI(path)
	if err != nil || len(path) > 2048 || !strings.HasPrefix(path, "/") || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n\t") || strings.HasPrefix(u.Path, "/api/") {
		return "/"
	}
	return path
}

func oidcRoute(a *app.App, callback bool) app.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		c := a.Config.OIDC
		setup := r.Method == http.MethodPost
		if c == nil || (!setup && r.Method != http.MethodGet) {
			return app.NotFound()
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if err := limitAuthIP(a, r); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		ctx = oidc.ClientContext(ctx, a.HTTP.Direct)
		ready, err := isComplete(ctx, a.DB)
		if err != nil {
			return err
		}
		var setupHash string
		if setup {
			if ready {
				return app.SetupUnavailable()
			}
			var body struct {
				_     struct{} `body:"OIDCSetupBody"`
				Token string   `json:"token"`
			}
			if err := app.DecodeJSON(r, &body); err != nil {
				return err
			}
			valid, err := setupTokenValid(ctx, a.DB, body.Token, platform.Now())
			if err != nil {
				return err
			}
			if !valid {
				return app.InvalidSetupToken()
			}
			setupHash = platform.HashToken(body.Token)
		} else if !callback && !ready {
			return app.SetupUnavailable()
		}
		fail := func() error {
			if setup {
				return app.BadRequest("Could not start OpenID Connect. Check the provider configuration.")
			}
			target := "/login?oidc_error=1"
			if !ready || setupHash != "" {
				target = "/setup?oidc_error=1"
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
			return nil
		}
		cookie := &http.Cookie{
			Name: a.CookieName() + "_oidc", Path: "/", Secure: a.Config.SecureCookies(),
			HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 300,
		}
		var nonce, path, verifier string
		q := r.URL.Query()
		if callback {
			browser, err := r.Cookie(cookie.Name)
			if err != nil || q.Get("code") == "" || q.Get("state") == "" || q.Has("error") {
				return fail()
			}
			verifier, setupHash, _ = strings.Cut(browser.Value, ".")
			// Consume atomically, even when two callbacks arrive on different servers.
			err = a.DB.QueryRowContext(ctx, "DELETE FROM oidc_logins WHERE state_hash=$1 AND browser_hash=$2 AND expires_at>$3 RETURNING nonce,return_path",
				platform.HashToken(q.Get("state")), platform.HashToken(browser.Value+c.Policy()), platform.Now().Millis()).Scan(&nonce, &path)
			if errors.Is(err, sql.ErrNoRows) {
				return fail()
			}
			if err != nil {
				return err
			}
			cookie.MaxAge = -1
			http.SetCookie(w, cookie)
			if (setupHash != "") == ready {
				return fail()
			}
		}
		provider, err := oidc.NewProvider(ctx, c.Issuer)
		if err != nil {
			return fail()
		}
		endpoint := provider.Endpoint()
		var metadata struct {
			Keys string `json:"jwks_uri"`
		}
		if provider.Claims(&metadata) != nil || !strings.HasPrefix(metadata.Keys, "https://") ||
			!strings.HasPrefix(endpoint.AuthURL, "https://") || !strings.HasPrefix(endpoint.TokenURL, "https://") {
			return fail()
		}
		client := oauth2.Config{
			ClientID: c.ClientID, ClientSecret: c.Secret, Endpoint: endpoint, Scopes: c.Scopes,
			RedirectURL: a.Config.PublicOrigin + "/api/auth/oidc/callback",
		}
		if !callback {
			state := platform.GenerateToken()
			nonce = platform.GenerateToken()
			verifier = oauth2.GenerateVerifier()
			cookie.Value = verifier
			// Bind the setup proof to the same one-use browser cookie as PKCE.
			// Only the verifier is sent to the provider.
			if setup {
				cookie.Value += "." + setupHash
			}
			now := platform.Now().Millis()
			if _, err := a.DB.ExecContext(ctx, "DELETE FROM oidc_logins WHERE expires_at<=$1", now); err != nil {
				return err
			}
			if _, err := a.DB.ExecContext(ctx, "INSERT INTO oidc_logins (state_hash,browser_hash,nonce,return_path,expires_at) VALUES ($1,$2,$3,$4,$5)",
				platform.HashToken(state), platform.HashToken(cookie.Value+c.Policy()), nonce, oidcReturnPath(q.Get("from")), now+300000); err != nil {
				return err
			}
			http.SetCookie(w, cookie)
			location := client.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
			if setup {
				app.WriteJSON(w, http.StatusOK, map[string]string{"url": location})
			} else {
				http.Redirect(w, r, location, http.StatusSeeOther)
			}
			return nil
		}
		token, err := client.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(verifier))
		if err != nil {
			return fail()
		}
		raw, _ := token.Extra("id_token").(string)
		id, err := provider.VerifierContext(ctx, &oidc.Config{ClientID: c.ClientID}).Verify(ctx, raw)
		if err != nil || id.Nonce != nonce || id.Subject == "" {
			return fail()
		}
		var claims map[string]json.RawMessage
		if id.Claims(&claims) != nil {
			return fail()
		}
		if azp, ok := claims["azp"]; ok || len(id.Audience) > 1 {
			var party string
			if json.Unmarshal(azp, &party) != nil || party != c.ClientID {
				return fail()
			}
		}
		if c.RequiredGroup != "" {
			var groups []string
			if json.Unmarshal(claims[c.GroupsClaim], &groups) != nil || !slices.Contains(groups, c.RequiredGroup) {
				return fail()
			}
		}
		if setupHash != "" {
			owner, err := oidcAccountFields(claims)
			if err != nil {
				return fail()
			}
			now := platform.Now()
			user, session, err := completeSetup(ctx, a.DB, newOwner{
				tokenHash: setupHash, email: owner.email, normalizedEmail: owner.normalized, displayName: owner.displayName,
				passwordHash: oidcPassword, oidc: &ownerIdentity{config: c, subject: id.Subject},
			}, now)
			if err != nil {
				return fail()
			}
			auditUser(ctx, a, user.ID, "auth.setup_completed", user.ID, now)
			w.Header().Add("Set-Cookie", sessionCookie(a, session, int64(c.TTL/time.Second)))
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return nil
		}
		user, err := oidcUser(ctx, a, id, claims)
		if err != nil || user == nil || user.Disabled {
			return fail()
		}
		now := platform.Now()
		if err := a.IssueOIDCSession(w, r, user, now); err != nil {
			return err
		}
		auditUser(ctx, a, user.ID, "auth.oidc_login", user.ID, now)
		http.Redirect(w, r, path, http.StatusSeeOther)
		return nil
	}
}

func oidcAccountFields(claims map[string]json.RawMessage) (fields, error) {
	var email string
	var verified bool
	if json.Unmarshal(claims["email_verified"], &verified) != nil || !verified || json.Unmarshal(claims["email"], &email) != nil {
		return fields{}, errors.New("OIDC requires a verified email")
	}
	return accountFields(email, nil)
}

func oidcUser(ctx context.Context, a *app.App, id *oidc.IDToken, claims map[string]json.RawMessage) (*app.User, error) {
	var uid string
	err := a.DB.QueryRowContext(ctx, "SELECT user_id FROM oidc_identities WHERE issuer=$1 AND subject=$2", id.Issuer, id.Subject).Scan(&uid)
	if err == nil {
		userID, err := platform.ParseID(uid)
		if err != nil {
			return nil, err
		}
		return app.UserByID(ctx, a.DB, userID)
	}
	workspace := a.Config.OIDC.Workspace
	if !errors.Is(err, sql.ErrNoRows) || workspace == nil {
		return nil, err
	}
	fields, err := oidcAccountFields(claims)
	if err != nil {
		return nil, err
	}
	// Unique email and subject constraints reject collisions without attaching
	// a new identity to an existing account or leaving a partial membership.
	tx, err := a.DB.BeginImmediate(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	userID := platform.NewID()
	now := platform.Now()
	if err := insertUser(ctx, tx, userID, fields.email, fields.normalized, fields.displayName, oidcPassword, now); err != nil {
		return nil, err
	}
	if err := insertMembership(ctx, tx, *workspace, userID, app.RoleMember, now); err != nil {
		return nil, err
	}
	if err := insertIdentity(ctx, tx, userID, id.Issuer, id.Subject); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	auditUser(ctx, a, userID, "auth.oidc_created", userID, now)
	return app.UserByID(ctx, a.DB, userID)
}

func insertIdentity(ctx context.Context, db platform.Querier, user platform.ID, issuer, subject string) error {
	_, err := db.ExecContext(ctx, "INSERT INTO oidc_identities (issuer,subject,user_id) VALUES ($1,$2,$3)", issuer, subject, user.String())
	return err
}

// LinkOIDC is reserved for the local administrator CLI.
func LinkOIDC(ctx context.Context, a *app.App, user *app.User, subject string) error {
	if a.Config.OIDC == nil || strings.TrimSpace(subject) == "" {
		return errors.New("configure OIDC and supply the provider subject")
	}
	root, err := app.RootUserID(ctx, a.DB)
	if err != nil {
		return err
	}
	if root == nil || *root == user.ID || user.Disabled {
		return errors.New("only active non-root accounts may be linked")
	}
	return insertIdentity(ctx, a.DB, user.ID, a.Config.OIDC.Issuer, subject)
}

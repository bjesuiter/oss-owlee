package accounts_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coollabsio/owlee/internal/accounts"
	"github.com/coollabsio/owlee/internal/app"
	"github.com/coollabsio/owlee/internal/apptest"
	"github.com/coollabsio/owlee/internal/platform"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

func TestOIDC(t *testing.T) {
	const failure = "/login?oidc_error=1"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	apptest.Each(t, func(t *testing.T, env *apptest.Env) {
		authOpen(t, env)
		local := env.EditorSession(t)
		workspace := local.WorkspaceID
		email := authEmail("oidc")
		var issuer string
		mux := http.NewServeMux()
		provider := httptest.NewTLSServer(mux)
		defer provider.Close()
		issuer = provider.URL
		mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys"})
		})
		mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey}}})
		})
		mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
			code := strings.Split(r.FormValue("code"), ":")
			if len(code) != 3 || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != code[1] {
				http.Error(w, "invalid code", 400)
				return
			}
			claims := map[string]any{"iss": issuer, "sub": "alice", "aud": "client", "nonce": code[0], "exp": time.Now().Unix() + 600, "email": email, "email_verified": true, "groups": []string{"operators"}}
			switch code[2] {
			case "nonce", "iss", "aud", "azp":
				claims[code[2]] = "other"
			case "expired":
				claims["exp"] = 1
			case "unverified":
				claims["email_verified"] = false
			case "collision":
				claims["email"] = "root@coollabs.io"
			case "missing":
				delete(claims, "groups")
			case "denied":
				claims["groups"] = []string{"operators-extra"}
			case "renamed":
				claims["email"] = "changed@example.org"
			}
			raw, err := jwt.Signed(signer).Claims(claims).Serialize()
			if err != nil {
				t.Error(err)
			}
			if code[2] == "signature" {
				raw += "invalid"
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"access_token": "unused", "id_token": raw})
		})
		env.App.HTTP.Direct = provider.Client()
		env.App.Limits.LoginIP = app.PerMinute(100, 100)
		env.App.Config.OIDC = &platform.OIDCConfig{Only: true, Name: "Test", Issuer: issuer, ClientID: "client", Secret: "test", Scopes: []string{"openid", "email", "groups"}, RequiredGroup: "operators", GroupsClaim: "groups", Workspace: &workspace, TTL: 8 * time.Hour}
		if env.App.DB.Backend() == platform.SQLite {
			t.Run("owner setup", func(t *testing.T) {
				fresh := apptest.New(t)
				config := *env.App.Config.OIDC
				config.Workspace = nil
				fresh.App.Config.OIDC = &config
				fresh.App.HTTP.Direct = provider.Client()
				fresh.App.Limits.LoginIP = app.PerMinute(100, 100)
				testOIDCOwner(t, fresh, email)
			})
		}
		start := func(from, variant string) (string, string) {
			t.Helper()
			req, err := http.NewRequest("GET", env.URL+"/api/auth/oidc/start?from="+url.QueryEscape(from), nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := http.DefaultTransport.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			loc, err := res.Location()
			if err != nil || res.StatusCode != 303 || loc.Path != "/authorize" {
				t.Fatalf("start: %v %v", res.Status, loc)
			}
			q := loc.Query()
			if q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" {
				t.Fatal("missing PKCE or nonce")
			}
			code := q.Get("nonce") + ":" + q.Get("code_challenge") + ":" + variant
			cookie := res.Cookies()[0]
			return "/api/auth/oidc/callback?state=" + q.Get("state") + "&code=" + code, cookie.Name + "=" + cookie.Value
		}
		finish := func(path, cookie string, want string) string {
			t.Helper()
			req, _ := http.NewRequest("GET", env.URL+path, nil)
			req.Header.Set("Cookie", cookie)
			res, err := http.DefaultTransport.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != 303 || res.Header.Get("Location") != want {
				t.Fatalf("callback %s %q, want %q", res.Status, res.Header.Get("Location"), want)
			}
			for _, c := range res.Cookies() {
				if c.Name == env.App.CookieName() {
					if want == failure || c.MaxAge != 28800 || !c.HttpOnly {
						t.Fatal("unexpected session")
					}
					return c.Name + "=" + c.Value
				}
			}
			if want != failure {
				t.Fatal("missing session")
			}
			return ""
		}
		for _, variant := range []string{"nonce", "iss", "aud", "azp", "expired", "signature", "unverified", "collision", "missing", "denied"} {
			path, cookie := start("/", variant)
			finish(path, cookie, failure)
		}
		path, cookie := start("/", "valid")
		authExec(t, env, "UPDATE oidc_logins SET expires_at=0")
		finish(path, cookie, failure)
		path, cookie = start("/monitors?tab=checks", "valid")
		finish(path, "", failure)
		session := finish(path, cookie, "/monitors?tab=checks")
		finish(path, cookie, failure)
		me := authCall(t, env, "GET", "/api/auth/me", nil, session)
		authStatus(t, me, 200, "signed in")
		if authAt(me.body, "workspaces", 0, "role") != "member" || authAt(me.body, "root") != false {
			t.Fatalf("unexpected rights: %s", me.raw)
		}
		authStatus(t, authCall(t, env, "POST", "/api/auth/logout", nil, session), 204, "logout")
		authStatus(t, authCall(t, env, "GET", "/api/auth/me", nil, session), 401, "revoked")
		path, cookie = start("//outside.example", "renamed")
		session = finish(path, cookie, "/")
		if authAt(authCall(t, env, "GET", "/api/auth/me", nil, session).body, "email") != email {
			t.Fatal("identity changed")
		}
		authExec(t, env, "UPDATE sessions SET absolute_expires_at = 0 WHERE token_hash=$1", platform.HashToken(strings.SplitN(session, "=", 2)[1]))
		authStatus(t, authMe(t, env, session), 401, "expired OIDC session")
		path, cookie = start("/", "valid")
		session = finish(path, cookie, "/")
		env.App.Config.OIDC.RequiredGroup = "different"
		authStatus(t, authCall(t, env, "GET", "/api/auth/me", nil, session), 401, "policy changed")
		authStatus(t, authCall(t, env, "GET", "/api/auth/me", nil, local.Cookie), 401, "previous local session")
		user, err := app.UserByEmail(t.Context(), env.App.DB, email)
		if err != nil || user == nil {
			t.Fatal("missing account")
		}
		if err := accounts.DisableAccount(t.Context(), env.App, user.ID, true, platform.Now()); err != nil {
			t.Fatal(err)
		}
		env.App.Config.OIDC.RequiredGroup = "operators"
		path, cookie = start("/", "valid")
		finish(path, cookie, failure)
	})
}

func TestOIDCLocalAccess(t *testing.T) {
	env := apptest.New(t)
	install := authSetup(t, env)
	email := authEmail("linked")
	if authAt(authMe(t, env, install.root).body, "oidc_enabled") != nil {
		t.Fatal("unexpected OIDC flag in local mode")
	}
	_, session := authRegister(t, env, email)
	env.App.Config.OIDC = &platform.OIDCConfig{Only: true, Issuer: "https://unavailable.invalid", Name: "Test"}
	env.App.Limits.LoginIP = app.PerMinute(100, 100)
	authStatus(t, authMe(t, env, session), 401, "expired local access")
	authStatus(t, authCall(t, env, "POST", "/api/invitations/"+platform.NewID().String()+"/register", map[string]string{}, ""), 403, "invited registration")
	rootMe := authMe(t, env, install.root)
	authStatus(t, rootMe, 200, "root stays signed in")
	if authAt(rootMe.body, "oidc_enabled") != true {
		t.Fatal("unexpected OIDC flag in oidc mode")
	}
	authStatus(t, authLogin(t, env, "root@coollabs.io", authPassword), 200, "root recovery")
	authStatus(t, authLogin(t, env, email, authPassword), 401, "local member")
	for _, path := range []string{"register", "register/complete", "recovery", "recovery/complete"} {
		authStatus(t, authCall(t, env, "POST", "/api/auth/"+path, map[string]string{}, ""), 403, path)
	}
	user, err := app.UserByEmail(t.Context(), env.App.DB, email)
	if err != nil || user == nil {
		t.Fatal("missing user")
	}
	if err := accounts.LinkOIDC(t.Context(), env.App, user, "subject"); err != nil {
		t.Fatal(err)
	}
	if err := accounts.LinkOIDC(t.Context(), env.App, user, "other"); err == nil {
		t.Fatal("replaced existing identity")
	}
	root, err := app.UserByEmail(t.Context(), env.App.DB, "root@coollabs.io")
	if err != nil || root == nil {
		t.Fatal("missing root")
	}
	if err := accounts.LinkOIDC(t.Context(), env.App, root, "root"); err == nil {
		t.Fatal("linked root")
	}
	env.App.Config.OIDC.Only = false
	authStatus(t, authLogin(t, env, email, authPassword), 200, "mixed sign-in")
	if authAt(authMe(t, env, install.root).body, "oidc_enabled") != true {
		t.Fatal("unexpected OIDC flag in mixed mode")
	}
}

func testOIDCOwner(t *testing.T, env *apptest.Env, email string) {
	ctx := t.Context()
	token, err := accounts.RotateSetupToken(ctx, env.App.DB, platform.Now())
	if err != nil {
		t.Fatal(err)
	}
	begin := func(value string) authHit {
		return authCall(t, env, "POST", "/api/setup/oidc", map[string]string{"token": value}, "", "Origin", env.App.Config.PublicOrigin)
	}
	authStatus(t, begin("invalid"), 401, "setup link required")
	authStatus(t, authCall(t, env, "GET", "/api/auth/oidc/start", nil, ""), 409, "ordinary login cannot claim setup")
	callback := func(variant string, rotate bool) authHit {
		t.Helper()
		started := begin(token)
		authStatus(t, started, 200, "start owner setup")
		if strings.Contains(started.raw, token) || strings.Contains(started.raw, platform.HashToken(token)) {
			t.Fatal("setup proof leaked to provider")
		}
		u, err := url.Parse(authString(t, authAt(started.body, "url")))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		code := q.Get("nonce") + ":" + q.Get("code_challenge") + ":" + variant
		cookie, _, _ := strings.Cut(started.setCookie[0], ";")
		if rotate {
			token, err = accounts.RotateSetupToken(ctx, env.App.DB, platform.Now())
			if err != nil {
				t.Fatal(err)
			}
		}
		return authCall(t, env, "GET", "/api/auth/oidc/callback?state="+q.Get("state")+"&code="+code, nil, cookie)
	}
	for _, variant := range []string{"unverified", "denied", "rotated"} {
		hit := callback(variant, variant == "rotated")
		if hit.cookie != "" || authCount(t, env, "SELECT COUNT(*) FROM users") != 0 {
			t.Fatal("invalid owner accepted", variant)
		}
	}
	hit := callback("valid", false)
	authStatus(t, hit, 303, "OIDC owner setup")
	me := authMe(t, env, hit.cookie)
	authStatus(t, me, 200, "OIDC root session")
	authEqual(t, authAt(me.body, "root"), true, "installation root")
	authEqual(t, authAt(me.body, "workspaces", 0, "role"), "owner", "workspace owner")
	authEqual(t, authAt(me.body, "email"), email, "provider email")
	authStatus(t, begin(token), 409, "cannot repeat setup")
	authStatus(t, authLogin(t, env, email, authPassword), 401, "no local password")
	root, err := app.UserByEmail(ctx, env.App.DB, email)
	if err != nil || root == nil {
		t.Fatal("missing owner")
	}
	if err := accounts.ResetPassword(ctx, env.App, root.ID, authPassword, platform.Now()); err != nil {
		t.Fatal(err)
	}
	authStatus(t, authLogin(t, env, email, authPassword), 200, "local access after CLI recovery")
}

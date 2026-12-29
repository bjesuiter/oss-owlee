# Dashboard sign-in with OpenID Connect

Owlee supports one confidential OpenID Connect client. The default `OWLEE_AUTH_MODE=local` needs no provider. Use `mixed` to offer both password and provider sign-in during migration. Use `oidc` to show only the provider button at `/login` and reserve password sign-in for the local root account at `/login/local`.

## Set up the installation

1. Back up the database before upgrading. Keep the one-time setup link in the server logs private. To use OIDC for the first owner, configure the provider before opening the setup link. Leave automatic creation off until the first workspace exists.
2. Register a confidential client with your provider. Enable authorization code flow and PKCE S256. Set the exact redirect URI to `<OWLEE_PUBLIC_ORIGIN>/api/auth/oidc/callback`. Use HTTPS in production. Both browsers and the Owlee host need working DNS and certificate trust for the provider.
3. For Pocket ID, restrict the client to the `operators` group. Check that the ID token includes the group name in the `groups` array and, for new accounts, a verified email. Provider consent and passkey prompts depend on provider policy.
4. Configure the server and restart. After a restart, use the new setup link from the logs.

```dotenv
OWLEE_AUTH_MODE=oidc
OWLEE_OIDC_PROVIDER_NAME=Pocket ID
OWLEE_OIDC_ISSUER=https://id.example.org
OWLEE_OIDC_CLIENT_ID=owlee
OWLEE_OIDC_CLIENT_SECRET_FILE=/run/secrets/oidc_client_secret
OWLEE_OIDC_SCOPES=openid profile email groups
OWLEE_OIDC_GROUPS_CLAIM=groups
OWLEE_OIDC_REQUIRED_GROUP=operators
OWLEE_OIDC_SESSION_TTL=8h
```

The issuer must match discovery exactly. Supply either a secret file or `OWLEE_OIDC_CLIENT_SECRET`. The button reads **Sign in with Pocket ID** in this example and **Sign in with SSO** when `OWLEE_OIDC_PROVIDER_NAME` is unset. The scopes, claim name and session lifetime above are the defaults. For providers without groups, omit the group requirement and use explicit links only. A configured group is checked on every sign-in. Missing or declined group claims deny access.

## Choose the first owner

On the setup page, **Local account** creates a root account with a password. Save it offline. **OIDC identity** is disabled until a provider is configured in `mixed` or `oidc` mode. Choose it to make the identity you sign in with the installation root and first workspace owner. Check which provider account is active before continuing. This identity needs a verified email and must meet any configured group requirement.

Both options require the one-time setup link. Owlee validates the link again after the provider redirects back. If sign-in fails, reopen the current link. Setup creates the owner even when `OWLEE_OIDC_AUTO_CREATE=false` (the default). Later sign-ins with this identity use its saved issuer and subject. An OIDC owner starts without a local password. Keep access to the host for recovery.

## Give access

For an existing account, verify its owner and copy the exact client-specific `sub` from the provider. Run the CLI with the same configuration as the server. Stop Owlee first on SQLite.

```sh
owlee user link-oidc --email operator@example.org --subject '<sub>'
```

The issuer and subject identify one account. Linking preserves roles and local credentials. The CLI cannot link root or disabled accounts. Changing an email address at the provider does not change the local account. Owlee never links by email.

For new users set `OWLEE_OIDC_AUTO_CREATE=true` and `OWLEE_OIDC_WORKSPACE_ID` to the desired workspace ID from the root account's `GET /api/auth/me` response. This requires a group restriction and a verified, unused email. New accounts get the member role in that workspace and no local password. Membership changes in Owlee persist on subsequent sign-ins.

## Sessions and recovery

The browser reads `GET /api/meta` to display the available sign-in options. Only selecting the provider button starts sign-in at `GET /api/auth/oidc/start`. Only the callback consumes the short-lived browser-bound login. Keep query strings out of proxy logs. Owlee retains no provider tokens. Logging out ends the Owlee session and leaves the provider session active.

A group removal takes effect at the next sign-in. Sessions last at most eight hours by default. To revoke access immediately, disable the account in Owlee and review personal API tokens separately. API tokens, public pages and ingestion routes retain their existing authentication rules. Switching to `oidc` blocks existing non-root password sessions, registration and email recovery. Switching back to `mixed` or `local` can restore still-valid local sessions.

If the provider is offline and root has no password, first set one from the host. To set or reset the root password, use `owlee user set-password --email <root-email>` on the host. Stop Owlee first on SQLite. This ends the account's sessions and preserves the OIDC link. Restart Owlee and sign in at `/login/local`. If configuration prevents startup, restore a known-good configuration. In an isolated LAN, host the provider locally and consider `OWLEE_UPDATE_CHECK=false` and `OWLEE_CONNECTIVITY_TARGETS=off`.

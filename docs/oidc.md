# Dashboard sign-in with OpenID Connect

Owlee supports one confidential OpenID Connect client. The default `OWLEE_AUTH_MODE=local` needs no provider. Use `mixed` to offer both password and provider sign-in during migration. Use `oidc` to redirect operators automatically and reserve password sign-in for the local root account.

## Set up the installation

1. Back up the database before upgrading. Keep the one-time setup link in the server logs private. On a new installation, use it to create the local root and first workspace. Save the root password offline.
2. Register a confidential client with your provider. Enable authorization code flow and PKCE S256. Set the exact redirect URI to `<OWLEE_PUBLIC_ORIGIN>/api/auth/oidc/callback`. Use HTTPS in production. Both browsers and the Owlee host need working DNS and certificate trust for the provider.
3. For Pocket ID, restrict the client to the `operators` group. Check that the ID token includes the group name in the `groups` array and, for new accounts, a verified email. Provider consent and passkey prompts depend on provider policy.
4. Configure the server and restart. This example allows only explicitly linked accounts until you enable automatic creation.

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

The issuer must match discovery exactly. Supply either a secret file or `OWLEE_OIDC_CLIENT_SECRET`. The label defaults to OpenID Connect. The scopes, claim name and session lifetime above are the defaults. For providers without groups, omit the group requirement and use explicit links only. A configured group is checked on every sign-in. Missing or declined group claims deny access.

## Give access

For an existing account, verify its owner and copy the exact client-specific `sub` from the provider. Run the CLI with the same configuration as the server. Stop Owlee first on SQLite.

```sh
owlee user link-oidc --email operator@example.org --subject '<sub>'
```

The issuer and subject identify one account. Linking preserves roles and local credentials. Root and disabled accounts cannot be linked. Changing an email address at the provider does not change the local account. Owlee never links by email.

For new users set `OWLEE_OIDC_AUTO_CREATE=true` and `OWLEE_OIDC_WORKSPACE_ID` to the desired workspace ID from the root account's `GET /api/auth/me` response. This requires a group restriction and a verified, unused email. New accounts get the member role in that workspace and no local password. Membership changes in Owlee persist on subsequent sign-ins.

## Sessions and recovery

The browser reads `GET /api/meta` and starts sign-in at `GET /api/auth/oidc/start`. Only the callback consumes the short-lived browser-bound login. Keep query strings out of proxy logs. Owlee retains no provider tokens. Logging out ends the Owlee session and leaves the provider session active.

A group removal takes effect at the next sign-in. Sessions last at most eight hours by default. To revoke access immediately, disable the account in Owlee and review personal API tokens separately. API tokens, public pages and ingestion routes retain their existing authentication rules. Switching to `oidc` blocks existing non-root password sessions, registration and email recovery. Switching back to `mixed` or `local` can restore still-valid local sessions.

If the provider is offline, open `/login/local` and sign in as root. To reset the root password, use `owlee user set-password --email <root-email>` from the host. This ends the account's sessions. If configuration prevents startup, restore a known-good configuration. In an isolated LAN, host the provider locally and consider `OWLEE_UPDATE_CHECK=false` and `OWLEE_CONNECTIVITY_TARGETS=off`.

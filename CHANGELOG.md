# Changelog

`scripts/release.sh` writes the change files of `.changes/` into this file, see [RELEASE.md](RELEASE.md). The release
workflow takes the notes of a GitHub release from the section of its version.

## [Unreleased]

## [v0.1.0-fork.1] - 2026-12-29

### Added

- Certificate expiry check for `https://` monitors ([#94](https://github.com/coollabsio/owlee/issues/94))
  - The `Certificate expiry` setting makes the check fail when fewer days than the setting are left before the TLS certificate expires, so Owlee opens an incident and notifies the channels. The API assertion type is `certificate`. Agent checks set it with `certificate_days`
- `Delete link` on the page of a short link, so a link can go without its link host ([#113](https://github.com/coollabsio/owlee/issues/113))
  - The link and its click history are deleted. Its URL then returns 404
- Heartbeat monitors that wait for a ping or a Sentry cron check-in ([#86](https://github.com/coollabsio/owlee/issues/86), [#98](https://github.com/coollabsio/owlee/issues/98))
  - A job calls its ping URL when it ends, with its exit code as `?status=`. A ping that is late for its interval or crontab, or that reports a failure, opens an incident, and the next good ping resolves it. With `Accept cron check-ins` on an error app, Sentry `check_in` items create and update the heartbeat monitors of its project
- New interface (alpha) that you can turn on in `Profile` > `Appearance` > `Interface`
  - The new interface is a Svelte rewrite of the same pages and functions, to make Owlee faster. It is in alpha, so some pages can still have bugs or small differences. The classic interface stays the default, and you can switch back on the same page at any time
- Notification channel for ntfy, with a server URL, a topic, and an optional access token ([#104](https://github.com/coollabsio/owlee/issues/104))
  - The channel publishes to `ntfy.sh` or a self-hosted server with a title, a priority from the event, and a link that opens the issue or monitor. `Send test` shows a wrong access token, topic access rules, or server URL in the delivery error
- Optional OpenID Connect sign-in for the dashboard
  - The first owner can choose a local account or an OIDC identity during setup
  - Operators can link existing accounts or provision workspace members from a verified group
- `Repeat` option for maintenance windows, to run a window every day or every week ([#114](https://github.com/coollabsio/owlee/issues/114))
  - A repeating window runs again 24 hours or 7 days after each start, for as long as its first run, so its local start time moves by one hour when daylight saving time changes. The `Maintenance` page, the status page and the API show the current or next run. A repeating window must end before it starts again
- Telegram notification channel, with a bot token, a chat ID, and an optional message thread ID for forum topics ([#85](https://github.com/coollabsio/owlee/issues/85))
  - The channel sends the same text as Slack and Discord through the Telegram Bot API. `Send test` shows a wrong bot token, a wrong chat ID, or a bot that is not in the chat in the delivery error

### Fixed

- Broken link to create a token with `Feature flags read` on the `Feature flags` card
- Dropped log and event ingests with `storage_failed` on SQLite while hourly retention ran on a large database ([#92](https://github.com/coollabsio/owlee/issues/92))
  - Retention deletes, the free page vacuum and the statistics refresh take turns with ingest writes, in small steps
- Failed source map uploads with `Release not found` from sentry-cli 2.x and the Sentry bundler plugins ([#107](https://github.com/coollabsio/owlee/issues/107))
  - sentry-cli uploads the source maps as one bundle, with or without a release
- Ignored an invalid `OWLEE_GEOIP_PATH` database without a log message
  - Owlee logs a warning with the reason at startup, and analytics has no locations from the file
- Kept the old monitor name, often the host, on status pages after a rename of the monitor ([#110](https://github.com/coollabsio/owlee/issues/110))
  - A rename of a monitor also renames its component on each status page
- Lost the exception and stack trace of events from the Go SDK (sentry-go), so every issue was titled `Error` ([#99](https://github.com/coollabsio/owlee/issues/99))
  - Owlee reads `exception` and `threads` as a bare list too, as the Sentry event protocol allows
- Overlapping search and time range controls on `Logs` and `Traces`
  - The controls wrap onto separate rows when the available space is too narrow
- Showed no setup URL in the logs after a restart before the owner account existed [#108](https://github.com/coollabsio/owlee/issues/108)
  - Until the owner account exists, each start prints a new setup URL and the previous URL stops working. Restart Owlee to get a new URL
- Stayed on the sign-in page after a successful sign-in when the return address started with `/\`
- Uptime bars showed a day as down when one check failed that day [#101](https://github.com/coollabsio/owlee/issues/101)
  - A day is red only when every check failed, and today only while the monitor is down. A day with some failed checks is a yellow `partial` outage

### Maintenance

- Added Linux ARM64 and AMD64 release images for the fork on Seamark
  - The fork publishes versioned images under `seamark.cr/codemonument.com/oss-owlee`

## [v0.1.0] - 2026-12-15

### Added

- A check builder, Docker, Compose and systemd setup snippets, and a live connection status to the `New agent` dialog
  - The dialog builds the agent config from the checks you enter and shows when the agent connects. Passwords stay a `<password>` placeholder that you replace on the host
- A monthly reminder for installation admins to sponsor Owlee
  - A card in the bottom corner links to GitHub Sponsors and other ways to support. Any choice hides it until the next calendar month in that browser
- Uptime monitoring, status pages, error tracking, logs, traces, web analytics and short links in one self-hosted binary
  - HTTP and TCP monitors, and agents that check Postgres, MySQL, Redis, HTTP and TCP targets in private networks. Repeated failures open an incident, and a later success resolves it
  - Public status pages with components, 90-day uptime bars, incidents and maintenance windows. A status page can have its own hostname, such as `status.example.com`, when a verified domain of the workspace covers it
  - Notifications by email, signed webhooks, Slack and Discord
  - Error tracking for the official Sentry SDKs, with source maps, ProGuard and R8 mappings for Android, session replay, spike protection and inbound filters
  - OpenTelemetry (OTLP/HTTP) logs with search and live tail, and traces with a span view
  - Cookieless web analytics with Core Web Vitals, and short links on your own verified domains
  - Custom hostnames work with Caddy on-demand TLS through `GET /api/tls-allowed`, or with Traefik through the HTTP provider endpoint `GET /api/traefik` (`OWLEE_TRAEFIK_TOKEN`, `OWLEE_TRAEFIK_UPSTREAM`)
  - A PostHog-compatible intake at `/api/posthog`: PostHog SDKs for web, mobile apps and servers send events to an analytics site, and their errors, logs and posthog-js recordings to the error app and telemetry source that the site names. `POST /decide` checks a project token with `401` for an unknown token, also at the root of the host for clients that drop the host's path
  - Feature flags for PostHog SDKs at `/api/posthog/flags`, with release conditions on person properties, a rollout percentage, variants and JSON payloads, managed in the API, MCP and the site's `Settings` tab. Flags use PostHog's bucketing, so SDKs get the same values as from PostHog, and server SDKs can poll `/api/posthog/flags/definitions` with a `flags:read` token to evaluate locally [#76](https://github.com/coollabsio/owlee/issues/76)
  - Workspaces, invitations, an audit log, API tokens with `read`, `write`, `delete` and `admin` access per product, an MCP server whose three tools search and run the API operations, and an OpenAPI description
  - SQLite by default, or Postgres. `owlee backup` copies the database while Owlee runs. An S3 bucket in `Admin > Storage` or in `OWLEE_S3_*` can hold replays and source maps
  - `Admin > Users` shows the accounts with their workspaces and last activity
  - An update notice tells installation admins about a new release. Owlee asks the coolLabs CDN at most once a day, and `OWLEE_UPDATE_CHECK=false` turns the check off

### Changed

- Help text under page and card titles to an info icon next to the title
  - The text opens on hover, keyboard focus or a tap. Counts, dates and other facts about the item stay under the title

[?12l[?25h

# Banyan operations

This runbook covers the failure paths that need an operator decision. Exact build, first-run, proxy, backup, and restore commands live in [`.ai/DEVELOPMENT.md`](../.ai/DEVELOPMENT.md).

## Configuration

Banyan reads its configuration only from environment variables that start with `BANYAN_`. Banyan refuses to start when it finds an unknown `BANYAN_` variable. Banyan ignores variables that start with `BANYAN_DEV_` or `BANYAN_TEST_`: scripts and tests use them. The CLI flags `--database`, `--attachments`, `--backups`, `--attachment-max-file-bytes` and `--attachment-max-request-bytes` override the related variables.

- `banyan config check` validates the configuration and prints `configuration is valid`, then a `warning:` line for each risky setting (a trusted proxy network of `/0`, a metrics listener that is not loopback). Warnings do not change the exit code.
- `banyan config show` prints the effective configuration as `BANYAN_…=value` lines. Secrets show as `[REDACTED]`. The password in the database URL is redacted.
- Banyan writes its log to standard output: JSON lines in production, compact text in development (`BANYAN_ENV=development`, with colors unless `NO_COLOR` is set). The variable `RUST_LOG` sets the level: `trace`, `debug`, `info` (default), `warn`, `error` or `off`. A directive for an Banyan module, such as `banyan_server=debug`, sets the level of the whole server (all log lines come from Banyan code). Directives for other modules, such as `tower_http=debug`, change nothing. `RUST_LOG` is not an `BANYAN_` variable, so Banyan does not refuse it.

| Variable | Default | Notes |
|---|---|---|
| `BANYAN_ENV` | none | Required: `development` or `production`. Banyan does not start without it. Production requires an HTTPS public origin and at least one trusted proxy. Development is loopback-only. |
| `BANYAN_BIND` | `127.0.0.1` | `0.0.0.0` works for containers and Tailscale interfaces. Firewall the port. |
| `BANYAN_PORT` | `8080` | |
| `BANYAN_PUBLIC_ORIGIN` | `http://<bind>:<port>` | The exact external origin. Production requires `https://`. |
| `BANYAN_TRUSTED_PROXIES` | none | Comma-separated CIDRs of the reverse proxies, for example `127.0.0.1/32,::1/128`. Production requires at least one, also in the image. Banyan reads the client IP and `https` from forwarding headers only on connections from these networks. In the image, add `127.0.0.1/32`: the container healthcheck connects from loopback. Do not trust `0.0.0.0/0` or `::/0`: anyone who reaches the port could then fake their IP address (and get around rate limits) and HTTPS. Banyan logs a warning at startup for such a network. |
| `BANYAN_SHUTDOWN_DELAY_SECONDS` | `0` | 0 to 300. Use it behind a load balancer: after SIGTERM, `/health/ready` reports 503 and the server continues to serve for this time. |
| `BANYAN_DATABASE_PATH` | `data/banyan.sqlite` | The SQLite database file. Keep the database, attachment directory and backup directory separate. |
| `BANYAN_DATABASE_MAX_CONNECTIONS` | `5` | 1 to 500. The size of the database pool. |
| `BANYAN_ATTACHMENTS_PATH` | `data/attachments` | |
| `BANYAN_BACKUPS_PATH` | `backups` | Must be outside the attachment directory. |
| `BANYAN_JOBS_CONCURRENCY` | `4` | |
| `BANYAN_UPLOAD_MAX_FILE_BYTES` | `26214400` (25 MiB) | |
| `BANYAN_UPLOAD_MAX_REQUEST_BYTES` | `104857600` (100 MiB) | |
| `BANYAN_METRICS_LISTEN` | none (metrics off) | A private listener, for example `127.0.0.1:9090`. `/metrics` has no authentication: never send it through the public site. Banyan logs a warning at startup when the address is not loopback; then only the monitoring network may reach it. |
| `BANYAN_RATE_LIMIT_*` | see notes | Request limits and email caps. See [Request limits and email caps](#request-limits-and-email-caps). |
| `BANYAN_MAIL_*` | mail off | The SMTP listener that receives mail. See [Mail](#mail). |
| `BANYAN_APP_KEY` | none | **Required.** The key for saved secrets: base64 of 32 random bytes. |
| `BANYAN_APP_KEY_FILE` | none | The path of a file that contains the app key, instead of `BANYAN_APP_KEY`. Do not set both. |
| `BANYAN_CLOUD` | `false` | `true` turns on Stripe billing for Banyan Cloud and requires the three Stripe variables below. See [Billing (Banyan Cloud)](#billing-banyan-cloud). |
| `BANYAN_STRIPE_SECRET_KEY` | none | The Stripe secret key (`sk_live_…`, or `sk_test_…` for test mode). Only with `BANYAN_CLOUD=true`. |
| `BANYAN_STRIPE_SECRET_KEY_FILE` | none | The path of a file that contains the Stripe secret key, instead of `BANYAN_STRIPE_SECRET_KEY`. Do not set both. |
| `BANYAN_STRIPE_WEBHOOK_SECRET` | none | The signing secret (`whsec_…`) of the Stripe webhook endpoint. Only with `BANYAN_CLOUD=true`. |
| `BANYAN_STRIPE_WEBHOOK_SECRET_FILE` | none | The path of a file that contains the webhook signing secret, instead of `BANYAN_STRIPE_WEBHOOK_SECRET`. Do not set both. |
| `BANYAN_STRIPE_PRICES` | none | The plans, in display order: `plan:price_id` pairs separated by commas, for example `team:price_1Abc,business:price_2Def`. Plan keys are 1 to 32 lowercase letters, digits or hyphens, and keys and prices must be unique. Only with `BANYAN_CLOUD=true`. |
| `BANYAN_TRIAL_DAYS` | `7` | How many days a workspace without a subscription stays writable. The trial belongs to the owner account: it starts with the account's first workspace, and later workspaces of that account share its end. When an account is deleted or changes its email, Banyan keeps a SHA-256 of the old mailbox with the trial start (table `used_trials`), so a new account with that mailbox continues the trial. A whole number from 0 to 365. `0` means no trial: a new workspace is read-only until it subscribes. Only with `BANYAN_CLOUD=true`. |
| `BANYAN_TRIAL_TASKS` | `50` | The most tasks (not counting the trash) a workspace holds during its trial. A whole number, 0 or more. Only with `BANYAN_CLOUD=true`. |
| `BANYAN_TRIAL_PAGES` | `20` | The most pages (not counting the trash) a workspace holds during its trial. A whole number, 0 or more. Only with `BANYAN_CLOUD=true`. |
| `BANYAN_TRIAL_MEMBERS` | `3` | The most members, pending invitations included, a workspace holds during its trial. A whole number, 1 or more (the owner counts). Only with `BANYAN_CLOUD=true`. |
| `BANYAN_PUSH_RELAY_URL` | `https://push.banyan.invalid` | The push relay that sends native iOS push notifications to the Banyan app. `off` stops native iOS push. See [iOS push notifications](#ios-push-notifications). |
| `BANYAN_FCM_SERVICE_ACCOUNT` | none (Android pushes off) | The JSON key of a Google service account of the Firebase project, for native Android push notifications. See [Android push notifications (FCM)](#android-push-notifications-fcm). |
| `BANYAN_FCM_SERVICE_ACCOUNT_FILE` | none | The path of a file that contains the service account key, instead of `BANYAN_FCM_SERVICE_ACCOUNT`. Do not set both. |

Create the app key once with `openssl rand -base64 32` and keep a copy outside the server. Banyan does not start without it. See [Email, registration and the app key](#email-registration-and-the-app-key).

## Custom pages

Workspace owners and admins can add web pages (dashboards, internal tools) to the sidebar in **Settings → Custom
pages**. A page opens at `/pages/<address>` in a sandboxed iframe, without `allow-top-navigation` and without a
referrer. A path or query after `/pages/<address>/` is added to the page URL, so a link to one report works in chat;
the origin never changes.

1. As the root user, choose which sites pages may use in **Admin → General → Custom pages**:
   - **Any https site** (the default, for example on a hosted Banyan): each workspace admin adds the sites they need.
   - **Only these sites**: pages must be on one of the `https://` origins that you list, one per line. Banyan refuses
     `http://`, paths and wildcards. The list has no size limit.
   - **Off**: no custom pages show, and none can be added. The pages stay for later.

   No mode allows Banyan's own origin. Every server uses a change at once; no restart is needed.
   `BANYAN_FRAME_ORIGINS` sets the choice instead (`any`, `off`, or a comma-separated list of origins), and Admin then
   shows it read-only.
2. Make each site allow Banyan as a parent: `Content-Security-Policy: frame-ancestors https://banyan.example.com`, and
   no `X-Frame-Options: DENY` or `SAMEORIGIN`. When the site refuses, the page stays empty; the page header has
   **Open in new tab**.
3. Browsers block third-party cookies, so a framed site on another domain often cannot keep its own sign-in. Put the
   site on a subdomain of Banyan's domain (the same site, for example `grafana.banyan.example.com`), or use a page that
   needs no sign-in.

A page whose origin you later remove from the list stays in the workspace's list, but Banyan does not frame it.

The app's HTML document allows in its `frame-src` only the origins of the pages that the signed-in user sees, in all
their workspaces (at most 2 KB of origins: the oldest membership first). Thus the policy never goes into a header, a
user does not learn the sites of other workspaces, and a workspace cannot make the header too large for a proxy. A
workspace has at most 50 pages. A tab that was open before a page was added asks for a reload to show it.
Backups keep the pages with the rest of the database. A full workspace export has them in `workspace.json`, and an
Banyan import adds them (**Custom pages** in its list) unless the workspace already uses the same address.
The mobile app opens custom pages in the in-app browser.

## Instance settings from environment variables

The root user saves outgoing email, S3 storage, sign-in providers, open registration and automatic backups in Admin. A declarative deployment (Kubernetes, GitOps, Docker Compose) can set them with the variables below instead. When a variable is set, it replaces the saved value, and Admin shows the setting read-only with the name of the variable. Admin answers a change of it with `409 set_by_environment`. Banyan does not write these values to the database: when you remove a variable, Banyan uses the saved value again after a restart. A setting without a variable keeps the value saved in Admin.

The variables of one group are set together. For example, `BANYAN_SMTP_HOST` needs `BANYAN_SMTP_FROM`. Banyan refuses to start when a group is not complete, and `banyan config check` shows the error. Each secret also has a `_FILE` variable that names a file with the secret, as `BANYAN_APP_KEY_FILE` does. Do not set both. `banyan config show` prints the set variables, with each secret as `[REDACTED]`.

| Variable | Default | Notes |
|---|---|---|
| `BANYAN_SMTP_HOST` | none | The mail server. Sets all of **Admin → System email**. Requires `BANYAN_SMTP_FROM`. |
| `BANYAN_SMTP_SECURITY` | `starttls` | `tls`, `starttls` or `none`. Use `none` only for a relay on the same host or private network. |
| `BANYAN_SMTP_PORT` | `465` for `tls`, `587` for `starttls`, `25` for `none` | |
| `BANYAN_SMTP_USERNAME` | none | |
| `BANYAN_SMTP_PASSWORD`, `BANYAN_SMTP_PASSWORD_FILE` | none | |
| `BANYAN_SMTP_FROM` | none | The sender address, for example `banyan@example.com`. |
| `BANYAN_SMTP_FROM_NAME` | none | The sender name, at most 120 characters. |
| `BANYAN_S3_ENDPOINT` | none | The bucket of **Admin → Storage**, for example `https://s3.eu-central-1.amazonaws.com`. Requires `BANYAN_S3_BUCKET`, `BANYAN_S3_ACCESS_KEY_ID` and `BANYAN_S3_SECRET_ACCESS_KEY`. |
| `BANYAN_S3_BUCKET` | none | 3 to 63 characters. |
| `BANYAN_S3_REGION` | `us-east-1` | |
| `BANYAN_S3_PREFIX` | none (bucket root) | The key prefix, for example `banyan`. |
| `BANYAN_S3_ACCESS_KEY_ID` | none | |
| `BANYAN_S3_SECRET_ACCESS_KEY`, `BANYAN_S3_SECRET_ACCESS_KEY_FILE` | none | |
| `BANYAN_S3_PATH_STYLE` | `false` | `true` for `endpoint/bucket/key` URLs (MinIO and most self-hosted servers). |
| `BANYAN_S3_ATTACHMENTS` | saved value | `true` or `false`: attachments in S3. `true` requires the `BANYAN_S3_*` bucket. |
| `BANYAN_S3_BACKUPS` | saved value | `true` or `false`: backups in S3. `true` requires the `BANYAN_S3_*` bucket. |
| `BANYAN_AUTOMATIC_BACKUPS` | saved value | `off`, `hourly` or `daily`. |
| `BANYAN_S3_KEEP_DELETED_DAYS` | saved value (40) | 1 to 365: the days a deleted or replaced attachment file stays in S3 before Banyan deletes it. Backups do not contain S3 files, so a restore from a backup older than this can miss files. |
| `BANYAN_IMAGE_PROXY_FETCHES` | saved value (32) | 1 to 256: the outside images (in mail, messages, pages and link cards) that one server loads at once through Banyan. More wait, up to 10 seconds; one user has at most 6 at once. Each image can use up to 5 MB of memory while it loads. Admin → Limits sets it when the variable is not set, and every server applies a change within a minute. |
| `BANYAN_OPEN_REGISTRATION` | saved value | `true` or `false`. `true` requires `BANYAN_SMTP_*` or a provider variable below. On Banyan Cloud, it requires `BANYAN_SMTP_*`. |
| `BANYAN_GOOGLE_CLIENT_ID`, `BANYAN_GOOGLE_CLIENT_SECRET`, `BANYAN_GOOGLE_CLIENT_SECRET_FILE` | none | The Google OAuth client. Set the ID and the secret together. See [Sign in with Google and GitHub](#sign-in-with-google-and-github). |
| `BANYAN_GITHUB_CLIENT_ID`, `BANYAN_GITHUB_CLIENT_SECRET`, `BANYAN_GITHUB_CLIENT_SECRET_FILE` | none | The GitHub OAuth client. Set the ID and the secret together. |
| `BANYAN_FRAME_ORIGINS` | saved value (`any`) | Which sites custom pages may use: `any` (any https site), `off`, or comma-separated `https://` origins, for example `https://grafana.example.com,https://deploys.example.com`. Replaces **Admin → General → Custom pages**. No path, wildcard or Banyan's own origin. See [Custom pages](#custom-pages). |
| `BANYAN_OIDC_ISSUER` | saved provider | The issuer URL of an OpenID Connect provider, for example `https://auth.example.com/application/o/banyan/`. Requires `BANYAN_OIDC_CLIENT_ID` and `BANYAN_OIDC_CLIENT_SECRET`. See [Sign in with OpenID Connect](#sign-in-with-openid-connect). |
| `BANYAN_OIDC_CLIENT_ID`, `BANYAN_OIDC_CLIENT_SECRET`, `BANYAN_OIDC_CLIENT_SECRET_FILE` | none | The client that the provider issued to Banyan. |
| `BANYAN_OIDC_DISPLAY_NAME` | `SSO` | The name on the sign-in button ("Continue with SSO"), at most 50 characters. |
| `BANYAN_OIDC_PROVISION` | saved value (`false`) | `true` or `false`. `true`: a first OpenID Connect sign-in creates an account, also when open registration is off. It has no effect without an OpenID Connect provider. See [Create accounts at the first sign-in](#create-accounts-at-the-first-sign-in). |
| `BANYAN_KLIPY_API_KEY`, `BANYAN_KLIPY_API_KEY_FILE` | saved value (none) | The [KLIPY](https://klipy.com) API key that lets chat members send GIFs and stickers. Banyan searches KLIPY for the browser, which never sees the key. Without the variable, the root user can save a key in Admin. |

Banyan does not test the `BANYAN_S3_*` bucket at startup, as Admin does when it saves one. An unreachable bucket shows up as a move error on **Admin → Storage** and as failed backups. Banyan refuses to start when a workspace's own bucket overlaps the `BANYAN_S3_*` bucket.

### Changing the bucket that holds the attachment files

Banyan records the location (endpoint, bucket and prefix, not the keys) of the bucket that holds the attachment files: when attachments go to S3, from Admin or from `BANYAN_S3_*`. The mover clears the record when attachments are off and no file is left in that bucket. Upgrading to migration `20261111122359_files_bucket` records the bucket saved in Admin, if there is one. An empty one is cleared within 10 minutes.

At startup, Banyan compares the record with the bucket it is about to use (`BANYAN_S3_*`, else Admin → Storage). When they are different, Banyan starts only if it can prove that the recorded bucket has no attachment files:

- When the recorded bucket is the one saved in Admin, Banyan lists `blobs/` in it with the saved keys. An empty bucket is forgotten, and Banyan starts.
- Otherwise (the recorded bucket came from earlier `BANYAN_S3_*` values, whose keys Banyan never saves), or when the bucket cannot be reached, Banyan refuses to start. The error names the recorded bucket.

To change or remove the `BANYAN_S3_*` bucket while it holds the attachment files, do these steps:

1. Set `BANYAN_S3_ATTACHMENTS=false` and restart Banyan.
2. Wait until **Admin → Storage** shows no files left to move.
3. Change or remove the `BANYAN_S3_*` variables, and restart Banyan.

When the files in the recorded bucket are no longer needed (for example, the bucket was deleted), stop Banyan and run `banyan attachments forget-bucket --yes`. Banyan then forgets the bucket and does not read its files again. The audit log records `instance.files_bucket_forgotten`.

## Startup fails before HTTP binds

Banyan deliberately binds last. Read the first error and keep the process stopped.

1. Run `banyan config check`.
2. Run `banyan config show` and verify paths, origin, bind address, and trusted proxies. The database file must remain outside attachment and backup storage. Secrets remain redacted.
3. Run `banyan migrate status`.
4. Verify the newest backup with `banyan backup verify <id>`.
5. Fix ownership or capacity on the database, attachment, and backup paths.
6. Start Banyan again. Never delete SQLite WAL files while the process runs.

## Integrity or readiness fails

`/health/ready` returns 503 when a required check fails. Its database check is only a `SELECT 1`, so the public endpoint stays cheap to call. Banyan runs SQLite's quick check at startup, and a durable weekly full SQLite integrity and foreign-key check. A failed or interrupted full check stops normal HTTP traffic and exits the process; an unfinished integrity job forces another full check before a restart can bind. Remove the instance from proxy traffic and preserve the current data directory.

Do not attempt automatic repair. Verify a known-good backup, restore it with the documented stopped-server procedure, and retain the damaged copy for investigation. `/health/live` may remain 200 because it reports process liveness, not data safety.

## A background service fails

Retention, reconciliation, scheduler, or integrity supervision failure cancels normal serving. Weekly integrity checks and retention use durable schedules, so an overdue run is materialized immediately after restart. Scheduled backups (job kind `backup.scheduled`) also use a durable schedule. They are off by default. Turn them on in **Admin → Storage** (hourly or daily) or with `BANYAN_AUTOMATIC_BACKUPS`. You can still make a manual backup at any time, with **Create backup now** on the Admin Backups page or with `banyan backup create`. Each backup is verified before it is published, and goes to S3 when backups in S3 are on. A failed scheduled backup does not stop the server. It opens an admin alert, and the next good backup closes it. When a supervision failure stops the server, the process stops accepting HTTP and tells workers to stop claiming jobs immediately, then bounds the combined drain to 30 seconds. Fix the reported database or storage condition, verify backups, and restart. Durable job leases recover after expiry; do not edit the jobs table.

## Restore rollback or ownership error

Before it replaces anything, `banyan backup restore <id>` backs up the current data (in S3 when backups go there) and prints the ID of that backup: restore that ID to undo the restore. If the current database cannot be backed up, nothing is restored; copy the data by hand, then add `--no-safety-backup`.

Restore refuses an active database ownership lock (the `<database>.lock` file next to the database; do not delete it while Banyan runs). Stop every Banyan process that uses that file. If restore reports rollback failure, do not start Banyan. Preserve the target and rollback paths named by the error and recover from a separate verified snapshot.

## Lost or expired setup token

Run `banyan setup-token rotate` (stop Banyan first). Share the new setup URL directly with the installation owner; the account created there becomes the root user. Rotation invalidates the unused old token. Once setup completes, setup cannot run again.

## Root user and Admin area

The account created at setup is the root user. **Admin** in the sidebar (`/admin`) has accounts (suspend, reinstate, password recovery links, email changes), the global audit log with CSV export, backups, and instance settings (email, registration).

The root user can make other accounts **instance admins** (Admin → Users → Manage → Make admin). Admins see the same Admin area, but they cannot suspend or reset the root account or another admin, and they cannot choose admins. Nobody can suspend, reset or demote the root account. Removing an admin takes their Admin access away at once.

## Choosing the root user from the server

When nobody can fix the root user in the web app (the root account is suspended, the wrong account became root after an upgrade, or the root person left), use the CLI on the server. Like `recovery-link`, it needs Banyan stopped, because a running Banyan owns the database file:

```sh
banyan root show
banyan root set --email new-root@example.com
```

`root set` makes the account root, gives it Admin access and reinstates it if it was suspended. The previous root user stays an instance admin; remove that in Admin → Users if needed. The change is in the audit log as `instance.root_changed`. On upgrade, Banyan makes the oldest account with Admin access the root user, which is the account created at setup.

## Opening a SQL shell

`banyan db` opens the database in an interactive `sqlite3` shell. Changes that you make in the shell skip all of Banyan's checks: make a backup first.

## Email, registration and the app key

Banyan sends email only for invitations, open-registration sign-up links, password reset links and email changes. The root user saves the SMTP server in **Admin → Settings → Email** and checks it with **Send test email**. Without a mail server, invitations are shared as links and password recovery works as described below. Banyan Cloud is different: it always needs a mail server (see [Billing](#billing-banyan-cloud)).

Registration is closed after setup: people join only by invitation. The root user can turn on **Open registration** in **Admin → Settings** once a mail server or a [sign-in provider](#sign-in-with-google-and-github) is saved. On Banyan Cloud, only a mail server counts. A new person then enters their email, opens the emailed link (60 minutes, one use) and chooses a name and password. Removing the mail server closes registration.

A person changes their email in **Account → Profile** (needs a mail server). Banyan asks for the current password (or a sign-in in the last 10 minutes for an account without one) and emails a one-use link, valid for 60 minutes, to the new address. The email changes only when the link is opened: the address is verified, every other session of the account is signed out, open password reset links stop working, and the old address gets a notice ("Your Banyan email was changed") that names the new address. Like registration, the request never tells whether another account has the new address: Banyan then sends nothing. If someone takes the address before the link is opened, the link answers `409 email_taken`. On Banyan Cloud, the Stripe customer of each workspace the person owns gets the new address (job `billing.stripe_customer_email`), so receipts follow the owner.

Without a mail server, Profile tells the person to ask an administrator. An admin opens **Admin → Users → Manage → Change email**, which works with or without a mail server. The new address is set at once and marked verified, and no confirmation email is sent, so confirm who is asking first. The person is signed out everywhere, and pending email change and password reset links stop working. If a mail server is saved, the old address gets the same notice. On Banyan Cloud this action needs a mail server (`409 smtp_required`), and both addresses get an email: the old one the notice, the new one "An Banyan administrator set this address as the email of your account". An admin can change their own email there too and stays signed in on the current device. The same rules as the other account actions apply: nobody can change the root account's email except the root user, and only the root user can change another admin's. A taken address answers `409 email_taken`, a deleted account `409 account_deleted`. The audit log records `account.email_changed` with the admin as the actor.

A person can also delete their account in **Account → Profile**, after typing their email and their password (or a fresh sign-in). Banyan refuses while they own a workspace outside the trash (`409 owns_workspaces`, delete those first) and for the root user (`409 root_account`). The account row stays so tasks, comments and messages keep their author, but it is anonymized: the name becomes "Deleted user", the email becomes `deleted-<id>@deleted.invalid` (so the address can register again), and the password, second factors, passkeys, connected accounts, sessions, OAuth grants, personal API tokens, push subscriptions and registered phones, avatar, profile fields and memberships are removed. **Admin → Users** shows it as **Deleted**; it can never be reinstated (`409 account_deleted`). The audit log has `account.deleted`.

Saved secrets (the SMTP password, GitHub App keys, Notion and Asana import tokens, Linear import API keys, Trello import API keys and tokens) are encrypted with the app key. `BANYAN_APP_KEY` (base64 of 32 random bytes, from `openssl rand -base64 32`) is required. Banyan does not create a key. Keep a copy outside the server and its backups: a database restored without the same key cannot read its saved secrets, and the root user must enter them again. Users with two-factor authentication must set it up again.

**Backups are encrypted with the app key.** Each new backup (manual, automatic and pre-migration, local and in S3) has its own random key, sealed with the app key in the backup's `manifest.json`; the database and every attachment file are encrypted. Without the app key a backup cannot be restored: `banyan backup restore` stops with "backup … is encrypted" when `BANYAN_APP_KEY` is not set, and with "encrypted with a different app key" when it is another key, before it changes anything. `banyan backup verify` checks the stored files and needs no key. So keep a copy of the app key outside the server and outside its backups, for example in a password manager. Backups made by older versions are not encrypted and still restore.

Older versions created an `app.key` file beside the SQLite database. If that file still exists, Banyan starts only when `BANYAN_APP_KEY` holds the same key. Set `BANYAN_APP_KEY` to the contents of the file, start Banyan, and then you can delete the file.

## iOS push notifications

Browsers get Web Push without any setup. The iOS app gets native notifications on every Banyan server, also on a self-hosted server, with no setup. The server sends them through the push relay at `https://push.banyan.invalid`. The relay holds the banyan APNs key and sends each push to Apple (APNs).

The app registers with the relay. The relay gives the app a sealed device value and a device key, and the app gives them to the server (`POST /api/v1/push/apns`). The server cannot read the device token in the sealed value. It keeps one row per device key. Thus a phone is one row, and the row moves to the person who signs in on the phone last.

**Privacy:** the title and the body of each notification go through the banyan relay to Apple. They can be a chat message, a task title or a sender name. The relay does not store them and does not log them. To stop this, set `BANYAN_PUSH_RELAY_URL=off`. Then the app's registration answers `503 push_not_configured`, and Web Push works as before. People on an iPhone can then get notifications from Banyan in Safari: add it to the Home Screen (iOS 16.4 or later), and turn on notifications there.

A phone gets pushes like a browser: only while the session that registered it is valid, and not while the person is active in an open tab or in the app (its live connection). Revoking or deleting the session stops them. When the relay answers `410 device_gone` (APNs does not take the token) or `400 bad_request` (the relay's seal key changed), the server removes the phone. The app registers it again when it starts. When the relay is busy (`503`) or does not answer in 10 seconds, the server sends once more. Other refusals (for example `429` for too many pushes, or `502` for an APNs refusal) are logged as `APNs push not sent` and keep the phone.

### Your own app build

The banyan relay sends only to the Banyan app from the App Store. If you ship your own build of the app (another bundle ID), run your own relay with your own APNs key, build the app with your relay URL, and set `BANYAN_PUSH_RELAY_URL` on the server to that URL.

The relay is a command of the same binary and image: `banyan push-relay`. It opens no database and needs no volume. Run one replica, because it keeps its rate limits in memory. Its variables:

| Variable | Required | Description |
| --- | --- | --- |
| `BANYAN_PUSH_RELAY_SEAL_KEY` | yes | Base64 of 32 random bytes, for example from `openssl rand -base64 32`. If you change it, every phone must register again. |
| `BANYAN_APNS_KEY` or `BANYAN_APNS_KEY_FILE` | yes | The text of the APNs auth key (`AuthKey_<key id>.p8`, PEM), or the path of the file. In the Apple developer account, open **Certificates, Identifiers & Profiles → Keys** and create a key with **Apple Push Notifications service (APNs)**. |
| `BANYAN_APNS_KEY_ID` | yes | The 10-character key ID of the APNs key. |
| `BANYAN_APNS_TEAM_ID` | yes | The 10-character team ID of the Apple developer account. |
| `BANYAN_APNS_TOPIC` | no | The bundle ID of your app. Default: `vn.banyan.app`. |
| `BANYAN_PUSH_RELAY_ADDR` | no | The listen address. Default: `:8080`. |
| `BANYAN_PUSH_RELAY_TRUST_PROXY` | no | `1`: take the client IP address from the last `X-Forwarded-For` entry, for the registration limit. Set it only behind a reverse proxy. |
| `BANYAN_PUSH_RELAY_CLIENT_IP_HEADER` | no | The header that has the client IP address, for example `CF-Connecting-IP` behind Cloudflare. |

The Banyan server ignores the `BANYAN_APNS_*` variables. If they are set on the server, `banyan serve` and `banyan config check` show a warning.

## Android push notifications (FCM)

The Android app gets notifications through Firebase Cloud Messaging (FCM HTTP v1) only when the server has a service account key of the Firebase project. The server sends to FCM directly. It does not use the Expo push service.

The app and the server must use the same Firebase project: the app gets its token from the project in its `google-services.json` (see "Android push (FCM)" in `apps/mobile/README.md`). On a self-hosted server with the Banyan app from Google Play, native push does not work: only banyan' Firebase project can send to that app, and the push relay does not send to Android yet. Android users can still turn on notifications in Banyan in Chrome (Web Push).

1. In the [Firebase console](https://console.firebase.google.com/), open the project, then **Project settings → Service accounts**. Click **Generate new private key** and download the JSON file. Keep it secret: it gives access to the project.
2. Set `BANYAN_FCM_SERVICE_ACCOUNT_FILE` to the path of that file (or `BANYAN_FCM_SERVICE_ACCOUNT` to its text). The server reads the project ID from the file.
3. Restart Banyan. `banyan config show` shows `BANYAN_FCM_SERVICE_ACCOUNT=[REDACTED]`. Banyan does not start when the file is not a service account key (it needs `project_id`, `client_email` and an RSA `private_key`). The error message does not show the key.

The server signs a JWT with the key and gets an OAuth 2 access token from Google (scope `firebase.messaging`). It keeps the token until shortly before it expires. Without a service account, the app's registration (`POST /api/v1/push/fcm`) answers `503 push_not_configured`, and Web Push works as before.

An Android phone gets pushes as an iPhone does: only while the session that registered it is valid, and not while the person is active in an open tab or in the app. FCM answers for a token that is no longer valid (`UNREGISTERED`, `INVALID_ARGUMENT` for the token, `SENDER_ID_MISMATCH`) remove the phone. The app registers it again when it starts. Other refusals (for example `403 PERMISSION_DENIED` when the service account cannot send) are logged as `FCM push not sent` and keep the phone.

## Sign in with Google and GitHub

People can sign in with a Google or GitHub account when the root user configures the provider. A provider that is not configured does not show on the sign-in pages.

Each provider needs an OAuth client. Register this callback URL at the provider. Replace `{BANYAN_PUBLIC_ORIGIN}` with the public origin of the server:

- Google: `{BANYAN_PUBLIC_ORIGIN}/api/v1/auth/providers/google/callback`
- GitHub: `{BANYAN_PUBLIC_ORIGIN}/api/v1/auth/providers/github/callback`

To create the Google client:

1. Open the Google Cloud console and select or create a project.
2. Go to **APIs & Services → OAuth consent screen**. Configure the app name and the support email. Add the scopes `openid`, `email` and `profile`.
3. Go to **APIs & Services → Credentials → Create credentials → OAuth client ID**.
4. Select **Web application**. Add the Google callback URL to **Authorized redirect URIs**.
5. Copy the client ID and the client secret.

To create the GitHub client:

1. Open GitHub **Settings → Developer settings → OAuth Apps → New OAuth App**. For an organization, use the organization settings.
2. Set **Homepage URL** to the public origin. Set **Authorization callback URL** to the GitHub callback URL.
3. Register the app. Generate a client secret.
4. Copy the client ID and the client secret.

Then open **Admin → Sign-in providers**. Enter the client ID and the client secret, and save. Banyan encrypts the secret with the app key. To change only the client ID, leave the secret empty: Banyan keeps the saved secret. **Remove** stops the provider. Accounts keep their connections, so if you save the provider again, these accounts can sign in with it again.

Banyan uses these rules:

- Banyan finds an account by the provider account ID, not by the email. A changed provider email does not change the account.
- A first sign-in connects to the Banyan account with the same email only if the provider verified that email. Google must report the email as verified. GitHub must have a verified primary email.
- If no account has that email, Banyan creates an account only when **Open registration** is on. Open registration does not need a mail server when a sign-in provider is configured (Banyan Cloud still needs one). A new account has no password. The person can add one in the profile settings within 10 minutes of a sign-in.
- An account with two-factor authentication must still enter its code after the provider sign-in.
- People connect and disconnect providers in their security settings. Banyan does not let a person remove the last sign-in method (password, passkey or provider).

## Sign in with OpenID Connect

People can sign in with your own identity provider, for example Authentik, Keycloak, Authelia, Zitadel or Pocket ID. Banyan supports one OpenID Connect provider. Save it in **Admin → Sign-in providers → OpenID Connect**, or set it with the `BANYAN_OIDC_*` variables. When the variables are set, they replace the saved provider, and Admin shows it read-only.

1. At the identity provider, create a confidential client (an OAuth2/OpenID Connect application with a client secret) that uses the authorization code flow.
2. Add this redirect URI: `{BANYAN_PUBLIC_ORIGIN}/api/v1/auth/providers/oidc/callback`.
3. Allow the scopes `openid`, `email` and `profile`.
4. In **Admin → Sign-in providers → OpenID Connect**, enter the issuer, the client ID and the client secret, and optionally a display name. Then click **Save OpenID Connect**. Or set `BANYAN_OIDC_ISSUER`, `BANYAN_OIDC_CLIENT_ID` and `BANYAN_OIDC_CLIENT_SECRET` (or `BANYAN_OIDC_CLIENT_SECRET_FILE`), optionally `BANYAN_OIDC_DISPLAY_NAME`, and restart Banyan.

The issuer must be the `issuer` value of the provider's `{issuer}/.well-known/openid-configuration` document; Banyan refuses a document that names another issuer. Banyan reads this document at each sign-in, so it gets the endpoints of the provider, and a provider that is not available at startup does not stop Banyan. The provider must have a userinfo endpoint. Banyan sends the client secret with HTTP Basic authentication (`client_secret_basic`). It uses `client_secret_post` only when the provider does not support Basic.

The rules of [Sign in with Google and GitHub](#sign-in-with-google-and-github) apply, with these details:

- Banyan identifies an account by the issuer and the `sub` claim together. If you change the issuer, the existing connections do not apply. At the next sign-in, people connect again with a verified email.
- A first sign-in connects to an existing account only when the provider sends `email_verified` as `true`. Some providers send `false` until you configure email verification. Then Banyan refuses the first sign-in because the email is not verified.
- A security confirmation asks the provider for a new sign-in (`prompt=login`, `max_age=0`). A normal sign-in uses the provider's session, so people who are signed in to the provider continue without a new sign-in.

### Create accounts at the first sign-in

By default, a first sign-in creates an account only when open registration is on, and open registration also lets people sign up with an emailed link. To let only your identity provider create accounts, turn on **Create accounts at first sign-in** in **Admin → Sign-in providers → OpenID Connect**, or set `BANYAN_OIDC_PROVISION=true`. When the variable is set, Admin shows the setting read-only.

- A first OpenID Connect sign-in with a verified email then creates an account, also when open registration is off.
- Email sign-up, Google and GitHub do not change: they still need open registration.
- Anyone who can sign in at the identity provider gets an account. If the provider lets people sign up themselves, this is the same as open registration. Limit who can use the Banyan client at the provider.

### Native app redirects

The mobile app receives the result at `banyan://auth/callback`. Banyan accepts no other redirect in production. For Expo Go in development, set `BANYAN_DEV_NATIVE_REDIRECTS` to the exact Expo URLs, separated by commas, for example `exp://100.64.0.5:8082/--/auth/callback`. Banyan compares each URL exactly. Banyan does not start when `BANYAN_ENV=production` and this variable is set.

The mobile app also signs in with a passkey through this redirect. A passkey belongs to the web address of the server, so the app opens the server's page `/login/app` in the system browser. The page asks for the passkey and sends the browser back to the app with a one-time code. Only the app that started the sign-in can use the code. The page signs nobody in to the browser.

## Background job limits

Two settings control how many background jobs run at the same time:

- **Per server:** `BANYAN_JOBS_CONCURRENCY` (default 4) is the number of jobs one server runs at the same time. It sets the size of the server, so a change needs a restart.
- **Per job kind:** in **Admin → Background jobs**, the root user sets two limits for each job kind that customers start (Notion scans, Notion imports, Asana scans, Asana imports, Linear scans, Linear imports, Trello scans, Trello imports, Obsidian scans, Obsidian imports, Banyan fetches, Banyan imports and workspace exports; job kinds `notion.scan`, `notion.import`, `asana.scan`, `asana.import`, `linear.scan`, `linear.import`, `trello.scan`, `trello.import`, `obsidian.scan`, `obsidian.import`, `banyan.fetch`, `banyan.import`, `workspace.export`):
  - **All servers:** the number of jobs of the kind that run at the same time on all servers together. Default: 2.
  - **Per workspace:** the number of jobs of the kind that one workspace runs at the same time while a different workspace has a job of the kind waiting. Default: 1. When no other workspace waits, one workspace can use all the slots of the kind. Thus, one customer cannot stop the imports of the other customers.

  An empty field means no limit. **Reset to defaults** puts the values from the code back in the form. Save to apply them.

The limits are in the `job_limits` table. Each server reads the table each time it starts a job, so a change applies to all servers at the next job start. A restart is not necessary. A job that already runs continues. A saved value that is the same as the default removes the row of the kind, so a later change of the default in the code applies to it. Each save writes `instance.job_limits_updated` to the audit log. The API is `GET` and `PUT /api/v1/admin/jobs/limits` (root user only).

The maintenance jobs (retention, integrity check, scheduled backup, import cleanup) always run one at a time. The import cleanup (job kind `notion.cleanup`) expires and fails stale Notion, Asana, Linear, Trello, Obsidian and Banyan imports, and deletes the archives of finished Obsidian and Banyan imports. You cannot change their limit.

A Linear import sends the member's personal API key as `Authorization: <key>` to `https://api.linear.app/graphql`, and to `https://uploads.linear.app` to download uploaded files; the key is never sent to another host (a redirect elsewhere is followed without it). Linear allows 2,500 requests and 3,000,000 complexity points per hour for each key. The import spaces its requests (about 0.6 per second), waits when the rate-limit headers say the hourly budget is nearly spent, and waits for `Retry-After` when Linear answers `RATELIMITED`; a wait longer than five minutes makes the job retry later. A large team can take more than an hour.

A Trello import sends the member's API key and token in the header `Authorization: OAuth oauth_consumer_key="<key>", oauth_token="<token>"`, never in a URL, to `https://api.trello.com/1`, and to `https://trello.com` to download uploaded attachments from their `/download/` URL; neither is sent to another host (the redirect to the file store is followed without them). Trello allows 100 requests per 10 seconds for each token and 300 for each key. The import spaces its requests (8 per second), waits for the window when the `x-rate-limit-api-*-remaining` headers run low, and waits for `Retry-After` (or 10 seconds) on a `429`; a wait longer than five minutes makes the job retry later. A file download that Trello refuses (`401` or `403`, which some Enterprise workspaces enforce) is counted in the report and does not fail the import.

An Obsidian import receives the vault as one `.zip` upload (`POST /api/v1/workspaces/{workspace_id}/imports/obsidian`, multipart field `file`). The upload is streamed to the server's disk and then stored like a workspace export: in the workspace's own bucket, in the installation bucket when attachments go there, or on the server's disk under the backups directory (`imports/{workspace_id}/{import_id}.zip`), so any server can run the jobs. The archive is deleted when the import completes, fails, is cancelled or expires (24 hours after the scan if it was not started); the hourly import cleanup retries a deletion that failed. The archive is never extracted to disk. These limits apply, and an archive over one of them fails with a message for the member:

| Limit | Value |
|---|---|
| Upload size | `uploads.max_request_bytes` (default 100 MB) |
| Entries in the archive | 10,000 |
| Uncompressed size of all files | 1 GB |
| Compression ratio of one file over 1 MiB | 100 to 1 (zip-bomb guard) |
| Paths | No `..`, no absolute path, no symbolic link, no password protection |

A file larger than `uploads.max_file_bytes` is skipped and counted in the report. Linked files are attached as page files, with the same checks as uploads.

## Move a workspace to another Banyan server

Use these steps on web or mobile for Banyan Cloud to self-hosted and between self-hosted servers.

1. Update both servers. Create a destination workspace. Invite the same email addresses in **Settings → Members**. Wait for members to join before the import. Check their roles and project access separately.
2. Pause edits during the final move. On the source, open **Settings → Export** and start a workspace export. Download the ZIP. Keep it private. On the destination, open **Settings → Import → Banyan** and choose the ZIP. For a public HTTPS source, you can instead enter its address and a dedicated workspace export token there. Revoke the token after the transfer.
3. Review the missing members and file warnings. The preview shows the first 200 unmatched email addresses at scan time. Banyan checks membership again when the job runs. Choose projects, teamspaces, pages and chats. Start the import.
4. Ask each member to use **Personal export** on the source for private content the workspace export omitted. Each member uploads their own ZIP to their account on the destination. A personal export token also works. Guests cannot export.
5. Check the first 200 failures in the report, including missing, oversized or rejected files. Check sample file downloads, task assignments, trash, saved views, page history and database cells before you retire the source. Keep a backup. Configure mail and integrations separately and issue new tokens. A workspace transfer does not provision accounts or copy mailboxes, sign-in credentials or integration secrets.

**What changes during the move**

- A database uses a new table view. Standard columns keep their types. Banyan matches columns by ID, even if they have the same name. Generated IDs keep their prefix and number as text. Relations, computed fields, buttons and file columns become display text where available. Banyan does not run the source formulas or buttons. The archive still contains the CSV. For an older ZIP without column definitions, export again from an updated server.
- When you select projects, Banyan also imports the exporter's visible saved task views. It reports views with unresolved filter references. It imports old page versions under the importing account. A repeat import adds changed page text to history and keeps the local page. Other existing records keep their local edits. This is a one-time migration with repeatable imports, not continuous synchronization.
- Trashed tasks of selected live projects enter the destination trash for a new 30-day retention period. Check restored tasks for links to source files and parent tasks.
- The archive limit defaults to 5 GiB. For disk storage, set `BANYAN_UPLOAD_MAX_REQUEST_BYTES` above that value to raise it. This setting also affects regular uploads. Check reverse proxy limits and available space. S3 storage still requires a single PUT for each ZIP.

**How the transfer works**

Every record the import creates is remembered in `banyan_import_links` (target workspace, source workspace id from the manifest, scope, kind, source id), so importing the same source again (a URL fetch or a ZIP upload, in any order) reuses what exists and adds only what is new: teamspaces are matched by name, public channels by name, everything else by its id in the source. A full import that selects a project also brings the task field gallery: a source field joins the field that has the same name (ignoring case) and kind here, which gains the options it lacks (matched by name), else it becomes a new field, named `Name (2)` and so on when a field of another kind has the name. A project gets the source project's fields after its own, and each task keeps its values (a value that the field does not accept is left out). At most 200 fields and 100 options per field are read. The scope keeps imports apart: full imports share one scope, and each member's personal imports have their own, because the archive (and so every source id in it) is under the importer's control. A personal import never writes into anything a full import created (such a channel or page is counted as existing and skipped), and a full import never reuses what a personal import created. So a private channel or DM that a member imports before the admin exists twice afterward: the member's copy and the admin's. Two members who both import a shared private channel or DM each get their own copy. In a personal import every message and comment is written by the importer with a bold name and time header, and only the importer's own reactions are kept. Members are matched by email: a task's creator and assignees, a comment's or message's author and a reaction's user. A person without an account here is listed in the report; their tasks keep a "Created by" or "Assignees" line, and their comments and messages are written by the importer with a bold name and time header. A DM whose participants (the importer among them) all exist becomes a real DM, otherwise a private channel named after the people. Imported messages are history: they fire no notification, mention, push, bot, webhook or live event, and every member's read marker ends at the last message. A full import never holds other members' private pages, private channels or DMs; the report says so (`members_must_import_private`) so the admin can ask each member to run a personal import with their own token or personal ZIP.

 (5 minutes without a heartbeat). If a server stops suddenly, its jobs hold their slots until their leases expire.

### Limits

- **Rate limits** (`BANYAN_RATE_LIMIT_*`, see [Request limits and email caps](#request-limits-and-email-caps)): the authentication, recovery/registration and invitation limits hold for the cluster. The upload, chat, general and public API/MCP limits and the co-editing connection limits count on each server: with N servers the effective limit is N times the setting. A database write for each of those requests would put every request of the cluster through the one writer (see **Write throughput**), so they stay in memory. Add a request limit at the load balancer if you need a cluster-wide one. The sign-in lockout and the email caps are shared.
- **Event order:** the events of one server's writes keep their commit order. Two writes to the same workspace on two servers in the same moment can reach clients in the other order; the next event or a reload corrects the view.
- **A server that stops without a beat:** its members show as online for up to 20 s more.
- **Page lock:** a lock or unlock closes the page's sockets on every server; an edit that another server receives in the same moment can still be saved.

### Limits per account and workspace

The root user and the instance admins set two limits in **Admin → Limits → Workspaces**. Workspace owners and workspace admins cannot change them (403 `installation_admin_required`). They apply to every installation, also SQLite. Empty or 0 is unlimited. A lower limit refuses only new work: nothing that exists is removed.

- **Workspaces per account** (default 10): how many workspaces one account may own, not counting workspaces in the trash. Creating a workspace, restoring one from the trash and transferring ownership to an account at the limit fail with 409 `workspace_limit_reached`. The root user and the instance admins are not limited.
- **Storage per workspace** (default 1 GB): the bytes of files one workspace stores. This includes task and comment attachments, page and chat files, custom emoji and stickers. A file is counted once per workspace, however often it is attached. Profile pictures belong to the account and do not count. An upload that would go over the quota fails with 413 `storage_quota_exceeded` before Banyan stores the file. Members see the use and the quota in **Settings → General**.

Both checks run in the serialized write transaction, so they hold for concurrent requests on every server. Banyan calculates storage use from the stored files (`attachment_blobs`), so existing data counts at once. A deleted file stops counting when Banyan removes it from storage: about a day after its last reference goes. Files of trashed tasks, pages and messages count until the trash is emptied or purged.

1 GB is enough for a small team: it holds 40 files at the largest upload size (25 MB). With 10 workspaces per account, it limits one open-registration account to 10 GB. Raise the quota for customers who need more. Installations that kept the old 5 GB default got 1 GB with migration 0059; a quota the admin chose stays.

## Billing (Banyan Cloud)

With `BANYAN_CLOUD=true`, every workspace needs a Stripe subscription to stay writable after its trial (7 days by default, `BANYAN_TRIAL_DAYS`). Each workspace pays one flat price for its plan; the plan is the Stripe price in `BANYAN_STRIPE_PRICES`. There is no free plan. A self-hosted server (`BANYAN_CLOUD` not set) has no billing routes, no billing page and no read-only check.

- **Access.** A workspace whose subscription is `active`, `trialing` or `past_due` (Stripe still retries the card) has full access. Without one, a workspace is on a trial for `BANYAN_TRIAL_DAYS` days (default 7) from its creation: it is writable, but holds at most `BANYAN_TRIAL_TASKS` tasks (default 50) and `BANYAN_TRIAL_PAGES` pages (default 20), not counting the trash, and `BANYAN_TRIAL_MEMBERS` members (default 3, pending invitations count). A change applies to every workspace without a subscription at the next restart, including ones already on a trial. Anything that would add tasks or pages past a limit fails with 402 `trial_limit_reached`: creating them, restoring them from the trash, and copying pages (a copy with sub-pages counts every page it copies); these are counted inside the write's transaction, so concurrent creates cannot pass a limit. An invitation past the members limit also fails with 402 `trial_limit_reached`. At the tasks limit, a GitHub `issues` or `pull_request` webhook that would create or restore a task is answered with 202 and dropped, and a Discord event gets 402 `trial_limit_reached`. A Notion or Obsidian import stops at the pages limit with a message, and an Asana, Linear or Trello import at the tasks limit. After the trial, without a subscription or with any other status (`canceled`, `unpaid`, `paused`, `incomplete`…), the workspace is read-only: members can read and search everything, and owners and admins can still export the whole workspace (see [Workspace export](#workspace-export)), but a member's write fails with 402 `workspace_read_only` (anyone else gets the usual 401 or 404). Co-editing sockets still show documents and drop edits; a socket that was editing when the workspace became read-only closes, on every server, and the editor reconnects read-only. Writes that stay open: subscribing (**Settings → Billing**), starting a workspace export, deleting or restoring the workspace, removing members or leaving, revoking invitations, creating and revoking API tokens, disconnecting GitHub, cancelling a Notion, Asana, Linear, Trello or Obsidian import, and the reader's own read markers and list preferences. Integrations do not write: a GitHub `issues` or `pull_request` webhook is answered with 202 and dropped (installation events still update the connected repositories), a Discord event gets 402 `workspace_read_only`, and a running Notion, Asana, Linear, Trello or Obsidian import fails with a read-only message.
- **Subscribing.** The workspace owner chooses a plan in **Settings → Billing**. Banyan creates a Stripe customer for the workspace and sends the owner to Stripe Checkout. Afterwards the owner opens the Stripe Billing Portal from the same page to change the card, the plan, or cancel. Other members see the status only.
- **Duplicate checkouts.** Before it opens a new Checkout for a workspace that already has a Stripe customer, Banyan asks Stripe for the customer's subscriptions. If one is `active`, `trialing` or `past_due`, the checkout fails with 409 `subscription_active` and Banyan queues a `billing.stripe_sync` job for that subscription, so a missed or late webhook cannot lead to a second subscription. Otherwise Banyan expires the customer's open Checkout Sessions first, so an older Checkout tab cannot subscribe the workspace again.
- **Deleting a workspace.** When the owner moves a workspace with a subscription to the trash, Banyan cancels the subscription at Stripe at once, with no proration credit and no final invoice. The delete queues a `billing.stripe_cancel` job in the same transaction, with the subscription id in its payload, so the cancel still runs after a Stripe outage (it retries with backoff for about two days) and after the workspace is purged. A subscription that Stripe has already cancelled, or no longer knows, counts as done. After the cancel, the job queues `billing.stripe_sync`, which stores the `canceled` status. The workspace stays in the trash for 30 days. Restoring it does not resume billing: after its trial, the restored workspace is read-only until the owner subscribes again.
- **Banyan Cloud needs a mail server.** Save one in **Admin → Settings → Email** right after setup. The mail settings live in the database, so the server starts without them, but until one is saved email change, invitations by email, password reset and sign-up do not work. Meanwhile the server logs a warning at startup, and installation admins see a red banner in the web and mobile apps that links to Admin → System email. Customers see nothing. Removing the mail server fails with 409 `smtp_required` (save a different one instead), and **Open registration** needs it even when a sign-in provider is configured (409 `email_not_configured`).
- **Admin actions on customer accounts are never silent.** In **Admin → Users**, Change email, the password reset and Reset two-factor need the mail server (`409 smtp_required`, and the apps turn the actions off with the reason) and email the person: both addresses for an email change, the reset link to the account's address, and a notice for a two-factor reset. The admin never sees a password reset link: the action is **Send password reset email** and answers `202` with `sent_to` instead of `url`. A failed send does not undo the action; the server logs a warning.
- **Ownership transfer.** Banyan Cloud does not support ownership transfer yet: the request fails with 409 `transfer_unavailable`, and the clients hide the action. A self-hosted server keeps it.
- **Webhook.** In the Stripe Dashboard (Workbench → Webhooks), add a destination with the **Snapshot** payload for `https://<public origin>/api/v1/billing/stripe/webhook` and these events: `checkout.session.completed`, `customer.subscription.created`, `customer.subscription.updated`, `customer.subscription.deleted`. Put its signing secret in `BANYAN_STRIPE_WEBHOOK_SECRET`. Banyan checks the signature (at most 5 minutes old), records each event once, and queues a `billing.stripe_sync` job that reads the subscription again from Stripe. Events that arrive late, twice or out of order therefore all end in Stripe's current state. A failed job retries with backoff for several hours; see **Admin → Background jobs**.
- **Billing Portal.** Turn on the customer portal in the Stripe Dashboard (Settings → Billing → Customer portal) in each mode you use. Without a saved portal configuration, Stripe refuses to open the portal and Banyan answers 502 `stripe_unavailable`.
- **Your own workspace.** The root user's first workspace needs no subscription: it always has full access, with no trial and no limits. Banyan marks it when the root user creates it (at setup, or later if the root user had none). On an installation that existed before this rule, the upgrade marks the oldest workspace the root user owns, including one in the trash. Other workspaces of the root user pay like any other workspace. Changing the root user (`banyan root set`) does not move the mark.
- **Products and prices.** `STRIPE_SECRET_KEY=sk_… scripts/stripe-setup.sh` creates the Banyan product with a monthly and an annual price per workspace, and the default Billing Portal configuration (customers can switch between monthly and annual, update their card, and cancel), and prints `BANYAN_STRIPE_PRICES`. Run it once in each mode: the price ids differ, and a second run creates nothing new. With `BANYAN_WEBHOOK_URL` set, it also creates the webhook and prints its signing secret.
- **Local testing.** Use test-mode keys (`sk_test_…`) and forward events with the Stripe CLI: `stripe listen --forward-to http://127.0.0.1:8080/api/v1/billing/stripe/webhook`. The CLI prints the signing secret (`whsec_…`) to put in `BANYAN_STRIPE_WEBHOOK_SECRET`. Pay with the test card `4242 4242 4242 4242`.
- **API version.** Banyan sends `Stripe-Version: 2026-09-30.endive` with each request. Webhook events use the endpoint's own API version; Banyan only reads ids from them, so that version does not matter.

## Workspace export

A workspace owner or admin exports the whole workspace in **Settings → Export** (`POST /api/v1/workspaces/{id}/exports`). The export is for data portability and for customers who leave, so it also works on a read-only workspace. A `workspace.export` background job writes one ZIP file. Only one export per requester and mode is queued or running at a time; a second start fails with 409 `export_in_progress`. The job kind has the usual limits in **Admin → Background jobs** (default: 2 on all servers, 1 per workspace while another waits).

- **Who sees what.** The export uses the view of the member who starts it. It contains every task (also tasks in the trash), every live teamspace page, every public chat channel, the member's own private pages, and the private channels and direct messages that the member is in. Other members' private pages, private channels and direct messages are not in it. The job checks the permission again when it runs.
- **Download.** `GET /api/v1/workspaces/{id}/exports` lists the caller’s unexpired exports. Only the requester can download the ZIP with `GET …/exports/{export_id}/download`. Add `?mode=personal` to the create, list and download routes for a personal export. The default mode is `full`. Banyan writes `workspace.export_created` and `workspace.export_downloaded` to the audit log.
- **Storage.** The job writes the ZIP to a temporary file under the backups directory (`BANYAN_BACKUPS_PATH`), then stores it as `exports/{workspace_id}/{export_id}.zip` where new attachments of the workspace go: the workspace's own bucket, else the bucket of **Admin → Storage** when attachments are in S3, else `<backups>/exports/` on the server's disk. On Banyan Cloud (attachments in S3) every server can serve the download. Backups do not include exports. The server needs free disk space for one ZIP while an export runs. A ZIP in S3 is one PUT, so it can be at most 5 GiB.
- **Expiry.** An export is deleted with its ZIP 7 days after it is ready, by the daily retention job. An export that is still queued or running after 24 hours is marked failed. A failed export is removed after 7 days.
- **Archive layout.** Each ZIP has a `README.txt` that describes it. JSON field names are snake_case and stable; times are RFC 3339 in UTC.

| Path | Content |
|---|---|
| `workspace.json` | Name, creation time, who exported it, members (name, email, role), teamspaces, projects with their statuses, labels, milestones, cycles and `fields` (the task fields the project shows, in order), and `task_fields` (the task field gallery: id, name, kind, select options with id, name and color) |
| `tasks/<KEY>-<number>.json` | One task: title, Markdown description, status, priority, dates, creator, assignees, labels, relations, comments, attachments, activity (its audit events), `field_values` (`{field_id, value}`; a select value is an option id), `deleted` for the trash |
| `pages/<Teamspace>/<Page>.md`, `pages/Private/<Page>.md` | Each live page as Markdown (the same converter as the page export); sub-pages in `<Page>/`, page files in `<Page>/assets/` |
| `pages/…/*.blocknote.json` | Page content, file references, database column definitions or row cells and version IDs |
| `history/<page-id>/<version-id>.json` | A page version with its timestamp, title, icon and content |
| `pages/comments.json` | The comment threads of the exported pages |
| `chat/<channel>.json`, `chat/DM - <names>.json` | One conversation: members, messages with reactions, files and thread replies |
| `files/<file-id>/<name>` | Each file of a task, comment or chat message, once; the JSON refers to it by `path` |

Not in the export: pages in the trash, mail, notifications, API tokens, integration settings, custom emoji and stickers. A file that is missing from storage is listed at the end of `README.txt` and the export continues.

## Object storage (S3), backups and a lost server

The root user saves an S3-compatible bucket (AWS S3, Cloudflare R2, MinIO, …) in **Admin → Storage**. Banyan writes, reads and deletes a test object before it saves the bucket. The secret key is encrypted with the app key. Then three settings apply:

- **Files in S3**: all uploaded files (task and comment attachments, doc and chat files, custom emoji, stickers, mail attachments, profile pictures). New files go to the bucket, and existing files move there in the background (the page shows how many are left). Turning it off moves them back to this server. Uploads are still staged on the local disk first. The bucket can be removed only when no attachment file is left in it.
- **Backups in S3**: each new backup is uploaded to `backups/snapshots/{id}/` in the bucket (manifest last) and removed from this server. The Backups page lists local and S3 backups; download and restore fetch an S3 backup into `<backups>/downloads/` and verify its checksums first. Pre-migration backups stay local.
- **Automatic backups**: off (the default), every hour or every day. `BANYAN_AUTOMATIC_BACKUPS` can set it instead. After each new backup, manual or automatic, retention keeps the backups of the last 24 hours (up to 24), the newest backup of each of the last 7 days, and the newest of each of the last 4 weeks, local and in S3. Pre-migration backups are not part of retention.

With attachments in S3, a backup holds the database (and the files still on this server), not the bucket's files. So Banyan does not delete an unused file from the bucket at once: it keeps it 40 days, longer than any kept backup, so a restored older database still finds its files.

The `banyan backup` commands use the `BANYAN_S3_*` bucket, or else the bucket saved in Admin → Storage, and decrypt its secret with `BANYAN_APP_KEY`. On a server that still has its database, stop the servers and restore:

```sh
banyan backup list            # the last column says local or s3
banyan backup restore <id>
```

When the database is lost too (an SQLite server is gone), restore on a new server and give the bucket in environment variables. They come before the saved bucket:

```sh
export BANYAN_BACKUP_S3_ENDPOINT=https://s3.eu-central-1.amazonaws.com BANYAN_BACKUP_S3_BUCKET=banyan-files \
  BANYAN_BACKUP_S3_ACCESS_KEY_ID=… BANYAN_BACKUP_S3_SECRET_ACCESS_KEY=…   # optional: _REGION, _PREFIX, _PATH_STYLE=true
banyan backup list            # the last column says local or s3
banyan backup restore <id>
```

Set the same `BANYAN_APP_KEY` on the new server before you start Banyan: without it, Banyan cannot read the saved S3 secret and does not start while a bucket is saved. Data written after the last backup is lost, so choose the schedule by how much data you can lose.

### Restore one page or one task

To get back one page or one task, you do not need to stop the server or restore the whole database. An instance admin opens a backup, picks a workspace and an item, and Banyan copies the item into the live workspace as a new item. Nothing else in the live database changes. The API is `GET /api/v1/admin/backups/{id}/workspaces`, `GET …/workspaces/{workspace_id}/items?kind=page|task&q=` and `POST …/workspaces/{workspace_id}/restore`.

- Banyan verifies the backup's checksums first. It checks each backup at most once in 10 minutes per server. A backup in S3 is fetched into `<backups>/downloads/` as for a download.
- Banyan reads the snapshot and never writes to it: the SQLite file opens read-only.
- The workspace must still exist and must not be in the trash.
- A page gets the title "<title> (restored)". With sub-pages, the copy keeps their structure and titles. It goes under its old parent when that page is live in the same space, else to the top level of its teamspace. If the teamspace is gone, the restore fails (`teamspace_missing`). A private page goes back only to its owner's private space, and only while the owner is a member.
- A task gets the title "<title> (restored)" and a new number in its old project. If the project is gone or in the trash, the restore fails (`project_missing`). The status and labels are matched by name in the live project; without a match the task gets the first status and no label. Assignees who left the workspace are dropped.
- Files are shared with the live workspace when it still has the same bytes. Otherwise Banyan uploads them again from the backup's `attachments/` folder, or from the blob store (S3 keeps unused files for 40 days). The response counts the files it could not find in `missing_files`. Restored files count toward the storage quota.
- Not restored: comments, page versions, favorites, visits, task relations, sub-tasks and activity.
- Each restore writes the audit event `backup.item_restored` with the backup id, the kind, the old id and the new id.

### A workspace's own bucket

Workspace owners and admins can connect their own bucket in **Settings → File storage** (permission `storage.manage`). The workspace's attachment files (`blobs/{workspace_id}/…` under the bucket's prefix) then go to that bucket, whatever Admin → Storage says. Backups stay with the installation.

- The endpoint must be `https` on a public internet address. Banyan refuses local and private addresses, also when a host name resolves to one, so a workspace cannot make the server reach its own network. A team with a MinIO on a private network cannot use it here; the root user can use it in Admin → Storage instead.
- Banyan tests the bucket like the installation's bucket. The installation's bucket and a workspace's bucket must not overlap: on the same endpoint and bucket, neither prefix can be equal to the other or inside it (`banyan` and `banyan/files` overlap, and the empty prefix overlaps every prefix). Banyan refuses such a save in both places (422 `invalid_storage_settings`), also against a removed bucket whose files still move back. Banyan compares the endpoint host and port, so it cannot see two names for one server (for example, `localhost` and `127.0.0.1`). Do not use two names for one bucket.
- After the save, existing files move from this server's disk and the installation's bucket to the workspace's bucket in the background, as when the root user turns on attachments in S3. The page says "Checking which files to move…" until the first pass counted them, then shows how many are left. Files stay readable during the move.
- **Remove** sends new files to the installation's storage again. The files in the workspace's bucket move back and are deleted from it. When none are left, the bucket disappears from the settings. To change the endpoint, bucket or prefix, remove the bucket first and wait for that.
- As with the installation's bucket, Banyan keeps an unused file in the workspace's bucket for 40 days. If the bucket fails (for example, revoked keys), other workspaces are not affected: reads try the other tiers, and cleanup skips that bucket until it works again.
- Files in a workspace's bucket still count toward the workspace's storage quota.
- When a workspace is deleted for good, its files in its own bucket stay there.
## Mail

Banyan is its own mail server: it receives mail for the verified domains of the workspaces and sends mail from them. Mail for the verified domains of the workspaces arrives in one of two ways: at Banyan's own SMTP listener, or through a mail provider that sends each message to Banyan over HTTPS (no port 25 on this server; see [Receive through a provider](#receive-through-a-provider)). Members read it in **Mail**, and write, reply and forward there (see [Sending](#sending)).

### Settings

| Variable | Default | Notes |
|---|---|---|
| `BANYAN_MAIL_ENABLED` | `false` | Starts the listener. |
| `BANYAN_MAIL_HOSTNAME` | none | The mail host name, for example `mx.example.com`. Optional: you can also set it in **Admin → Mail**. When set, it wins and the field in **Admin → Mail** is read only. See [Mail host name](#mail-host-name). |
| `BANYAN_MAIL_SMTP_BIND` / `BANYAN_MAIL_SMTP_PORT` | `0.0.0.0` / `2525` | The listener address. |
| `BANYAN_MAIL_MODE` | `relay` | `relay` or `direct`. See [Modes](#modes). |
| `BANYAN_MAIL_RELAY_CIDRS` | none | Relay mode: required. The relay's addresses. Banyan refuses `/0` and any range that contains the Docker gateway `172.17.0.1`. |
| `BANYAN_MAIL_RELAY_AUTHSERV_ID` | none | Relay mode: required. The `authserv-id` of the relay's `Authentication-Results` header. |
| `BANYAN_MAIL_PROXY_CIDRS` | none | Sources (a TCP load balancer) that can send a PROXY protocol v2 header. Banyan then uses the client address from the header. |
| `BANYAN_MAIL_TLS_CERT` / `BANYAN_MAIL_TLS_KEY` | none | PEM files, set both or neither. When set, they win over the certificate from **Admin → Mail**. See [Certificate](#certificate). |
| `BANYAN_MAIL_ACME_DIRECTORY` | Let's Encrypt | The ACME directory for the certificate from **Admin → Mail**. The default is `https://acme-v02.api.letsencrypt.org/directory`. Must be `https`. |
| `BANYAN_MAIL_ACME_ROOT_CA` | none | A PEM file with an extra trusted root for the ACME directory, for a private CA. |
| `BANYAN_MAIL_MAX_MESSAGE_BYTES` | `52428800` (50 MB) | The raw size limit, at least 1 MiB. 50 MB holds about 37 MB of attachments. |
| `BANYAN_MAIL_DNS_RESOLVER` | system | A resolver address (`ip:port`) for the SPF, DKIM, DMARC and domain checks. |
| `BANYAN_MAIL_CONTENT_ORIGIN` | public origin | An optional separate origin for mail HTML and its images. When set, only this host serves them; the public origin answers 404. Point it at the same server and keep the original `Host` header in the proxy. |

### Mail host name

The mail host name is the name in the SMTP greeting, the EHLO name for direct sending, the MX target of every domain and the name the certificate must cover. Set it with `BANYAN_MAIL_HOSTNAME`, or in the **Mail** card of **Admin → Mail**. Every server of a cluster takes a name saved in **Admin → Mail** within a minute, without a restart.

Until a name is set, the listener greets with the host of the public origin, the domain pages show no MX target, and you cannot get a certificate or make a `direct` route. The **Health** dialog shows the missing name.

When you change the name, Banyan drops a certificate request for the old name. With Cloudflare connected, Cloudflare must accept the new name's TXT record first. Then update the MX and SPF records of every domain, the A record and the PTR record, and get a new certificate. Senders can keep the old MX in their DNS cache for its TTL. The audit log records each change.

Mail is off by default. The root user turns it on with the **Mail** switch in **Admin → Mail**. Until then, no one sees the Mail app, its menu items, its shortcuts or **Settings → Mail**, and the workspace mail API answers `403 mail_disabled`. When the switch is on, workspace admins add domains and mailboxes in **Settings → Mail**. If you turn it off again, mail for the domains that were added before still arrives, and it shows again when you turn Mail on.

### Modes

- **Relay (default):** a mail service you trust (a spam filter or a mail gateway) receives the mail and sends it to Banyan. Only `BANYAN_MAIL_RELAY_CIDRS` can connect; other clients get `554 5.7.1`. Banyan does not check SPF, DKIM and DMARC itself: it uses only the relay's `Authentication-Results` header with `BANYAN_MAIL_RELAY_AUTHSERV_ID` and removes the others. A message without that header gets no results, and Banyan logs a warning. Use relay mode when the server cannot receive on port 25.
- **Direct:** the MX record points to Banyan, and Banyan checks SPF, DKIM and DMARC itself. The certificate must cover the [mail host name](#mail-host-name).

In both modes Banyan removes incoming `Authentication-Results` headers with its own ID and adds its own. A DMARC failure does not refuse a message: Banyan puts it in Spam.

Many cloud providers block port 25 (inbound, outbound or both), or open it only on request. Ask your provider, use relay mode, or receive through a provider.

### Receive through a provider

The domain's MX points to a mail provider, and the provider sends each message to `https://<public origin>/api/v1/mail/inbound/<kind>/<id>`. This server needs no listener, no port 25, no certificate and no PTR record for it. The public origin must be reachable from the internet.

- **Instance providers:** the root user adds them in **Admin → Mail → Providers** (**Add provider → Incoming**). Every workspace can route a domain to them.
- **Workspace providers:** owners and admins add their own in **Settings → Mail → Providers**, with their own provider account. The root user can turn this off (**Workspaces can add their own providers**). Off stops new ones; existing ones keep receiving. Banyan Cloud keeps it off and receives all mail at its own MX.
- In **Settings → Mail → Domains**, pick where each domain's mail arrives. The MX record on the page then shows the provider's hosts, and the domain check expects them. The verification TXT record stays required.
- Add the domain at the provider yourself; Banyan shows the steps for each provider after you add it. Banyan makes the secrets of Cloudflare and Postmark and shows them once. **New secret** on the provider makes new ones: the old ones stop working at once, so set the new ones on the Worker or in Postmark right away.
- Each request must carry the provider's signature or credentials. Banyan refuses requests older than 5 minutes and Mailgun tokens it has seen.
- Banyan checks DKIM and DMARC itself and takes SPF from the provider (its `Received-SPF` header, or the verdict of PostShiba or SES).
- Mail for an address that no mailbox has: Cloudflare bounces it to the sender. The other providers have already accepted it, so Banyan lists it under **Settings → Mail → Failed messages → Not delivered** for 30 days, without its body.

| Provider | MX | At the provider | Notes |
|---|---|---|---|
| PostShiba (recommended) | `inbound.postshiba.com` | A sending domain, and an inbox on it: **Root domain** (or a subdomain, which you then add to Banyan), address `*`, webhook URL Banyan's URL, format **PostShiba JSON**. Enter the inbox's signing secret and an API key of a team admin. | Banyan reads the raw message with the API key while the webhook waits (PostShiba keeps it until the webhook succeeds). Receiving is free at PostShiba. |
| Cloudflare Email Routing | `route1/2/3.mx.cloudflare.net` (Cloudflare adds them) | An Email Worker with Banyan's script; variables `BANYAN_WEBHOOK_URL` and the secret `BANYAN_SIGNING_SECRET`; the catch-all rule sends to the Worker. | Messages up to 25 MiB. The Worker runs while the sender is connected, so unknown addresses bounce and Banyan errors make the sender retry. |
| Postmark | `inbound.postmarkapp.com` | Inbound webhook URL with Banyan's credentials in it, and **Include raw email content in JSON payload** on. | Postmark retries until Banyan stores the message. |
| Mailgun | `mxa.mailgun.org`, `mxb.mailgun.org` (EU: `mxa/mxb.eu.mailgun.org`) | A receiving route that matches `.*@<domain>` and forwards to Banyan's URL (it ends in `/mime`); the HTTP webhook signing key. | |
| Resend | the host Resend shows (enter it in the provider) | A webhook for `email.received`; its signing secret and an API key that can read received emails. | Resend keeps its own copy of each message; Banyan cannot delete it. |
| Amazon SES | `inbound-smtp.<region>.amazonaws.com` | A receipt rule that stores the message in an S3 bucket and notifies an SNS topic with an HTTPS subscription to Banyan's URL. Enter the region, bucket, prefix and topic ARN. | Banyan confirms the subscription, refuses other topics, and deletes each message from the bucket once stored. The IAM user needs `s3:GetObject` and `s3:DeleteObject` on the bucket. As a backstop, add a bucket lifecycle rule that deletes objects after a few days. |

### Sending

Members send, reply and forward from **Mail**. The message leaves from an address of a mailbox they belong to, on a verified domain. Banyan signs it with the DKIM key of the domain and sends it through a **send route**. Managers add routes in **Settings → Mail → Providers** (**Add provider → Outgoing**). The root user adds routes for the whole instance in **Admin → Mail → Providers**, and makes one the default with **Set as default** on its row.

A domain uses its own route when it has one, else the instance default. A workspace can add its own routes only while the root user leaves **Workspaces can add their own providers** on (the same switch as for receiving). Off stops new ones; existing ones keep sending. Banyan Cloud keeps it off.

| Kind | How Banyan sends | At the provider | Records at the domain |
|---|---|---|---|
| `direct` | Banyan looks up the MX of each recipient domain and sends on port 25 (STARTTLS when offered). | Nothing. See [Direct sending](#direct-sending). | SPF `v=spf1 a:<mail host name> mx ~all` |
| `smtp` | Any relay, with TLS or STARTTLS (no plain text, except on a root route to a private address). | The relay's host, port and login. | SPF with the include or IPs you enter on the route |
| `postshiba` | The PostShiba SMTP service (port 587, STARTTLS). | A sending domain and an API key. | The return path CNAME and the DKIM records that PostShiba shows; SPF with its include |
| `postmark` | `smtp.postmarkapp.com` (port 587). | A server token and a message stream. | The return path CNAME `pm-bounces`, Postmark's DKIM; SPF `include:spf.mtasv.net` |
| `resend` | `smtp.resend.com` (port 587). | An API key. | The `send.<domain>` records and Resend's DKIM; SPF `include:amazonses.com` |
| `mailgun` | The Mailgun HTTP API (US, EU or AU). | The API key, the sending domain and the region. | Mailgun's DKIM and return path records; SPF `include:mailgun.org` |
| `ses` | The Amazon SES API (SigV4), 50 recipients each call. | An IAM user that can send, the region, and an SNS topic ARN for events. | Easy DKIM CNAMEs and the custom MAIL FROM records; SPF `include:amazonses.com` |
| `cloudflare` (Beta) | The Cloudflare Email Sending API, 50 recipients each call. | An account ID and an API token. Needs Workers Paid. | The records that Cloudflare shows; return path `cf-bounce.<domain>` |

Each route page and the domain page show the exact records. Banyan also signs with its own DKIM key (`o<year><letters>._domainkey.<domain>`, for example `o2026a`), next to the provider's. Banyan's key is the one DMARC aligns on. Slice 1's fixed SPF record is gone: the SPF row of the domain follows its route. A provider keeps its own secrets only as Banyan seals them with the app key.

Banyan never turns on open or click tracking, and it turns it off at the providers that have it. Banyan does not read or store reads.

#### Send readiness

A domain can send when all are true: the domain is verified, its inbound mail is live (the MX check passes), its DKIM key is **active** (the DNS record matches), and a send route is set. If not, **Send** answers `409 send_not_ready` with a reason (`domain_unverified`, `inbound_not_live`, `dkim_inactive`, `no_route`, `mailbox_suspended`), and the domain page lists what to fix. Messages waiting for a DKIM key that is not active yet go out when the key becomes active (a sweep runs every 5 minutes).

**Send test** on a route sends a message to an address you type and shows the result of each step (DNS, connect, login, send). It does not count in the limits.

#### Direct sending

Direct sending needs these:

- The [mail host name](#mail-host-name) is set. Banyan uses it as the EHLO name. Without it, you cannot make a `direct` route.
- The A or AAAA record of that name points to the address that Banyan sends from, and the PTR (reverse DNS) record of that address is the same name. Many receivers refuse mail without it.
- The hosting provider allows outgoing port 25. Many do not.
- In a cluster, every server must send from the same public IP address (for example through one NAT gateway). Otherwise SPF fails on some messages.

Direct delivery refuses recipient servers with a private, loopback, link-local or Banyan's own address. A `smtp` route made by a workspace refuses such hosts too; only a route of the root user can use one (for example Mailpit at `127.0.0.1` in development).

#### Undo send and scheduled send

**Send** does not send at once. The server holds the message for the **undo delay** of the member (0, 5, 10, 20 or 30 seconds; the default is 10) and shows **Undo**. The member can also pick a send time. The hold lives on the server: closing the browser or the computer does not stop the send. During the hold, the draft is locked (`409 draft_sending`) until the member clicks **Undo**. A message that is held or scheduled shows in **Outbox** and **Scheduled**. At its time, Banyan checks the domain and the mailbox again: a message whose domain or mailbox is no longer ready (for example suspended since a scheduled send) waits in **Outbox** with the reason and goes once they are ready again. When a member leaves the workspace, their held and scheduled messages are not sent (their drafts go with them); messages already released are still delivered, and their delivery status stays visible to the mailbox's members.

#### Retries

Banyan tries each recipient again after a temporary failure (a 4xx reply or a network error). The steps are 1 minute, 5 minutes, 15 minutes, 30 minutes, 1 hour, 2 hours, 4 hours, 8 hours, 12 hours, then 24 hours three times. After 4 hours the recipient shows **Delayed**. After 5 days without success, the recipient is **not delivered** ("Gave up after 5 days"). A problem with the route itself (a wrong password, a refused login, a provider outage) does not count as a bounce: the message waits and the route shows its last error. Banyan sends from a message at least once: in rare cases, such as a crash at the moment the next server accepts the message, a recipient can get it twice.

#### Bounces and complaints

- **Direct and smtp routes:** Banyan uses the envelope sender `bounce+<token>@<domain>`. The token names one recipient and is valid for 7 days. A returned message (DSN) goes to this address: the SMTP listener or the provider intake accepts it only with a valid token, parses it (RFC 3464) and does not file it into a mailbox. `bounce` is a reserved local part: nobody can make a mailbox or alias with it. For this, the MX of the domain must reach Banyan.
- **Provider routes:** the provider sends bounce, complaint and delivery events to Banyan (see below).
- A bounce marks the recipient **not delivered**. The thread moves to the Inbox as unread, and the message shows "Not delivered to <address>" with the reason and **Retry**. After a Retry, older DSNs and provider events for that recipient are ignored.
- **Suppression:** Banyan adds an address to the suppression list of the workspace after a hard bounce that means the address is bad (`5.1.x`, `5.2.1`, or a `550`, `551` or `553` reply without an enhanced status) and after a spam complaint. It does not suppress for blocks that are not about the address (`5.7.x` policy or spam, `5.3.x`, `5.6.x`, a message too large) or for temporary failures. The composer warns before the send; **Send anyway** sends to the other recipients, and the server skips the suppressed address (it shows **Suppressed**). Only **Retry** on that recipient removes the entry and sends again. Managers see and remove entries in **Settings → Mail → Suppressions**.
- Banyan never sends a bounce message of its own to a remote sender. Bounces show in Banyan only.

#### Provider events

Each provider route has an events URL, shown on the route page: `https://<public origin>/api/v1/mail/events/<kind>/<route id>`. Set it at the provider. Banyan refuses an event without a valid signature or credentials, and an event older than 5 minutes (SES: 2 hours, because SNS repeats a message with its first signature). An unknown or old event answers `200` and is ignored.

| Kind | What to set at the provider | How Banyan checks it |
|---|---|---|
| PostShiba | The events webhook URL and its signing secret. | HMAC-SHA256 over `<timestamp>.<body>`. |
| Mailgun | A webhook for bounces, complaints and delivered with the URL; the HTTP webhook signing key. | HMAC-SHA256 over `<timestamp><token>`, within 5 minutes. Banyan does not remember the tokens of events (it does for inbound mail), so a captured event can be sent again within those 5 minutes; applying an event twice changes nothing. |
| Resend | A webhook for `email.delivered`, `email.bounced`, `email.complained` and `email.delivery_delayed`; its signing secret. | Svix signature (`svix-id`, `svix-timestamp`, `svix-signature`). |
| Amazon SES | A configuration set with an SNS topic for bounce, complaint and delivery, and an HTTPS subscription to the URL. Enter the topic ARN on the route. | SNS signature (version 2), and the topic must be the ARN on the route. Until the ARN is set, events answer `401`. |
| Postmark | A bounce and a spam complaint webhook with the URL. Banyan makes a login and a password and shows them once; use them as the webhook's HTTP Basic auth. | HTTP Basic auth. Postmark does not sign. |
| Cloudflare | Cloudflare gives events through a queue. Deploy the Worker from the route page, bind it to the queue, and set the variable `BANYAN_EVENTS_URL` and the secret `BANYAN_EVENT_SECRET` (Banyan makes it and shows it once). | The Worker signs each batch with HMAC-SHA256. It uses `BANYAN_EVENT_SECRET`, or `BANYAN_SIGNING_SECRET` when the route was made from a Cloudflare receiving provider. |

#### Limits and tiers

Banyan counts each recipient (Bcc too) when the message is released, in a sliding window. A message over a limit is not refused: it waits in **Outbox** with the reason and goes when the window allows it. The one exception is a message with more recipients than the tier allows: that is refused.

| Tier | Each member | Each workspace | Recipients in one message |
|---|---|---|---|
| `new` | 30 per hour, 100 per day | 60 per hour, 200 per day | 50 |
| `standard` | 500 per hour, 2,000 per day | 2,000 per hour, 10,000 per day | 100 |
| `custom` | set by the root user | set by the root user | set by the root user |

- **Banyan Cloud** starts every workspace at `new`. **Self-hosted** starts at `standard`. The root user changes the numbers of `new` and `standard` in **Admin → Limits → Email** (**Tier limits**).
- A daily job moves a `new` workspace to `standard` when its first release was at least 14 days ago, it was never paused, its hard bounce rate is under 2 % and its complaint rate is under 0.1 %.
- **Pause:** after each bounce or complaint, Banyan looks at the last 7 days. With at least 100 recipients and a hard bounce rate over 5 % or a complaint rate over 0.3 %, Banyan pauses the sending of the workspace. A new Send answers `409 sending_paused`, and messages already released wait in **Outbox** as **Paused**. Owners and admins see a banner. Only the root user resumes sending, in **Admin → Limits → Email** (**Sending by workspace**, **Resume**). After a resume, the rates count only recipients released after it, so the bounces that paused the workspace do not pause it again at once. A resumed workspace is not promoted. Vacation replies never count toward the rates, and their bounces do not move the thread to the Inbox.
- A message has a size limit that depends on the route (encoded size): Postmark 10 MB, Mailgun 25 MB, Cloudflare 25 MiB, SES 40 MB, direct, smtp and PostShiba 25 MB. A route page can set a lower number.

#### Large files as links

When the files make a message too large, the composer offers **Send as a link** for the largest files. The file stays in Banyan storage, and the message gets a block with the name, size and expiry date. The link is `https://<content origin>/mail/f/<token>`, so set `BANYAN_MAIL_CONTENT_ORIGIN` when you use a separate origin. The token is 32 random bytes; Banyan stores only its SHA-256. A link expires after 30 days (**Settings → Mail → Sending**, 1 to 365 days) or when the sender revokes it on the sent message. The download is always an attachment, never shown in the browser, and it is rate limited for each address and for each link. Banyan deletes an expired link when the purge job runs, and a revoked link after one day.

#### Vacation reply

A mailbox can have a vacation reply (**Settings → Mail → Mail preferences**: dates, subject, text, and optionally only for contacts). Banyan replies only when all are true: the message is in the Inbox (not Spam), DMARC did not fail, the envelope sender is authenticated (SPF passed for its domain, or DMARC passed with that same domain as the From domain, or it was sent from a mailbox of this Banyan), the sender is not empty (`<>`), the message has no `Auto-Submitted` header other than `no`, no `Precedence: bulk`, `list` or `junk`, and no `List-Id` or `List-Unsubscribe`, the mailbox address is in To or Cc, the sender is not a mailbox of the same workspace, and the mailbox did not reply to this sender in the last 7 days. The reply has `Auto-Submitted: auto-replied` and goes through the normal send path, so it is signed and counted in the limits.

#### Purge

The `mail.purge` job runs every day. It deletes:

- threads in Trash after 30 days (as before) and the messages and receipts nothing refers to;
- cancelled (undone) outbound messages after 1 day;
- expired file links, and revoked links 1 day after the revoke;
- vacation reply records after 7 days;
- the delivery rows of each recipient 90 days after the send. A summary of the delivery stays on the message, so the thread still shows "Delivered" or "Not delivered", but **Retry** is no longer possible.

#### DKIM key rotation

On the domain page, managers click **Rotate key**. Banyan makes a new key with the next selector and shows its TXT record. Publish it. When the record matches (the domain check runs every 10 minutes while a key waits), the new key becomes **active** and the old one **retiring**, which still signs nothing but is kept for 7 days, so mail in transit can still be checked. Then it is retired and its private key is deleted. Remove the old record from DNS then; the page tells you. Only one key waits at a time.

#### Not checked with real services

- PostShiba has an HTTP inject for raw messages. Banyan does not use it, because it may run a template engine over the content. Banyan sends through PostShiba SMTP. Ask PostShiba whether inject sends a raw message unchanged.
- The Postmark and Resend routes send a raw message through SMTP. Their handling of tracking headers and raw content is not in their docs, and no real account has checked it.
- Cloudflare Email Sending is in beta. The route is marked **Beta**.
- No delivery to Gmail or Outlook has been checked for any route.

### Port 25 and the client address

The container runs without capabilities, so the listener uses port 2525. The Compose file maps host port 25 to it (`ports: ['25:2525']`, commented out in [`deploy/compose.yaml`](../deploy/compose.yaml)).

Banyan must see the real client address: relay mode, SPF and the connection limits use it. Docker keeps the address of IPv4 clients. An IPv6 client of a container that has no IPv6 address goes through `docker-proxy`, and Banyan sees the Docker gateway address. Connections from the host itself to a published port also come from the gateway, and so do messages that Banyan sends to its own domains (for example a test message sent from Banyan to its own MX); you can ignore those.

If the mail hostname has an AAAA record, do one of these:

- **Turn on IPv6 on Banyan's Docker network** (recommended). In Compose, give the network `enable_ipv6: true` and an IPv6 subnet (for example a ULA `/64`), then recreate the network. Docker 27 and later turn on `ip6tables` by default; on an older Docker, also set `"ip6tables": true` in `/etc/docker/daemon.json`. On Coolify, recreate the `coolify` network with IPv6: see [Applications See the Docker Gateway IP Instead of the Client IP](https://coolify.io/docs/troubleshoot/applications/wrong-client-ip). With IPv6 on, Docker opens published ports for IPv6 past UFW, as it does for IPv4.
- **Run the Banyan service with `network_mode: host`.** Docker then ignores `ports:`, so Banyan listens on host port 2525: redirect port 25 to it on the host (an nftables or iptables `REDIRECT` for IPv4 and IPv6 keeps the client address). The HTTP port 8080 is then open on every host interface, so firewall it, and point the reverse proxy at the host (`host.docker.internal:8080`), with its address in `BANYAN_TRUSTED_PROXIES`.
- **Remove the AAAA record** of the mail hostname. Senders then use IPv4.

Do not set `"userland-proxy": false` in `/etc/docker/daemon.json`: without `docker-proxy`, IPv6 clients cannot reach a container that has no IPv6 address, for every container on the host.

Banyan logs a warning and the health card shows an error when clients connect from a Docker bridge address. Behind a TCP load balancer, turn on PROXY protocol v2 on the balancer and set `BANYAN_MAIL_PROXY_CIDRS` to its addresses.

### Certificate

The listener offers STARTTLS only when it has a certificate for the [mail host name](#mail-host-name). Direct mode needs one. You can get it in **Admin → Mail**, or give Banyan certificate files.

**From Admin → Mail (Let's Encrypt).** In the **Certificate** card, click **Get certificate**. Banyan asks Let's Encrypt for a certificate with the HTTP check (HTTP-01):

1. Point an A (and AAAA) record of the mail host name to the server.
2. Let port 80 of the mail host name reach the reverse proxy.
3. Send `http://<mail host name>/.well-known/acme-challenge/*` to Banyan, and keep the `Host` header.

Banyan answers this one path over plain HTTP, also in production. The check takes up to one minute. If it fails, the card shows the error.

When port 80 cannot reach Banyan, click **Use a DNS record** (DNS-01). The card shows a TXT record at `_acme-challenge.<mail host name>`. Add it at your DNS provider, then click **Verify**. Banyan looks up the record first and asks Let's Encrypt only when the record is there. You must add a new TXT record for each renewal with DNS.

Behind Coolify or another Traefik with Let's Encrypt, the HTTP check cannot work: Traefik answers every request to `/.well-known/acme-challenge/` on port 80 itself (with an empty 404 for tokens that are not its own), and a route to Banyan cannot win against it. Connect Cloudflare, or use a DNS record.

**Through Cloudflare (automatic DNS-01).** When the zone of the mail host name is on Cloudflare, Banyan can add and delete the TXT record itself. It then needs neither port 80 nor an A record for the check, and the renewal runs without an admin.

1. In Cloudflare, open **My Profile → API Tokens** and create a token with the permission **Zone → DNS → Edit**, for the zone of the mail host name only.
2. Copy the **Zone ID** from the zone's **Overview** page.
3. In the **Certificate** card, click **Connect Cloudflare**, and enter the zone ID and the token. Banyan lists the TXT records at `_acme-challenge.<mail host name>` with the token first, and stores the token only when Cloudflare answers. Banyan seals the token with `BANYAN_APP_KEY` and never shows it again. The audit log records each change.
4. Click **Get certificate**. Banyan creates the TXT record, waits until the zone's name servers show it (up to two minutes), lets Let's Encrypt check it, and deletes the record again, also when a step fails. If the deletion fails, Banyan keeps the record's ID and tries again on the next request and in the daily job.

**Remove** in the card deletes the token. The renewal then uses the HTTP check again.

Banyan stores the certificate in the database and seals its key with `BANYAN_APP_KEY`. The listener loads it without a restart. Each server checks for a new certificate every 60 seconds, so every server of a cluster loads it within a minute. A daily job renews the certificate (through Cloudflare when it is connected, else with the HTTP check) after 2/3 of its lifetime, or 30 days before it expires, whichever comes first, but not before half of its lifetime. If the renewal fails, the card shows the error and you can use a DNS record.

**From files.** Set `BANYAN_MAIL_TLS_CERT` and `BANYAN_MAIL_TLS_KEY` to a certificate for the mail host name (for example from certbot) and mount it read-only. The files win: the **Certificate** card is then read only. UID 65532 must be able to read both files. Banyan checks the files every 60 seconds and loads them again when they change, without a restart.

In both cases, if a new certificate cannot be loaded, Banyan keeps the last good certificate. Banyan logs a warning 7 days before the certificate expires.

### DNS records

**Settings → Mail → Domains** shows each record with a copy button and its status:

| Record | Name | Value | Need |
|---|---|---|---|
| TXT | `_banyan-verify.<domain>` | `banyan-verify=<token>` | Required. Proves that the workspace owns the domain. |
| MX | `<domain>` | `10 <mail host name>` | Required in direct mode. In relay mode, the MX points to the relay, and Banyan accepts any MX. |
| TXT | `<selector>._domainkey.<domain>` | `v=DKIM1; k=rsa; p=…` | Required for sending. Banyan signs every message with it, and a key becomes active only when the record matches. The value is longer than 255 bytes: zone files need it as several strings, and the page shows them. |
| TXT | `<domain>` | `v=spf1 a:<mail host name> mx ~all` for a direct route; a provider route adds its `include:` | Recommended. The value follows the send route of the domain. Routes of a provider also need its return path and DKIM records; the page shows them. |
| TXT | `_dmarc.<domain>` | `v=DMARC1; p=none` | Recommended. |

The domain check runs every 10 minutes for a pending domain (for 72 hours) and once a day for a verified domain. **Check now** runs it at once. The check asks the domain's own name servers and the resolver (`BANYAN_MAIL_DNS_RESOLVER` or the system's) at the same time. When the name servers have the record, Banyan uses their answer, so an old negative answer in the resolver's cache does not hide a new record. Otherwise Banyan uses the resolver's answer (for example, for a CNAME to another zone, or when a firewall blocks port 53).

- **Pending → verified:** the verify record has the token.
- **Verified → suspended:** the verify record is gone. A suspended domain receives mail for 7 days, then refuses it. When the record is back, the domain is verified again.
- A DNS timeout shows `unknown` and changes nothing.

A domain belongs to one workspace. Banyan refuses a domain when it, a parent domain or a subdomain belongs to a different workspace. An instance admin can move a domain without mailboxes to a different workspace.

Also set the PTR (reverse DNS) record of the server's public address to the mail host name. Your hosting provider sets it.

### Health card and test message

**Admin → Mail** shows a health card: the listener runs, the certificate covers the hostname and when it expires, the real client address, and the PTR of each address of the hostname. Each failed item shows a short fix.

To test the whole path, click **Test message**. The card shows a one-time address `check-<random>@<verified domain>`, valid for 1 hour. Send a mail to it from an outside account (for example Gmail). When the mail arrives, the card shows the client address, the TLS version, and the SPF, DKIM and DMARC results. The test message does not go to a mailbox. This checks MX, port 25, TLS and the checks without an external service.

### Failed messages

Banyan stores each accepted message first and then files it into the mailboxes in a background job. If that job fails on its last attempt, the message is **failed**. **Settings → Mail → Failed messages** lists failed messages, and messages that wait for more than one hour without a job, with the sender, the size and the error. Fix the cause, then click **Retry**.

### Data at rest and backups

Banyan encrypts each stored message with a key for each workspace, and seals the DKIM keys with the app key. The database holds the headers and the message text without encryption, for search. Protect the database at rest yourself: use disk encryption.

Backups contain the mail and are encrypted with the app key. See [Email, registration and the app key](#email-registration-and-the-app-key).

## Large images

The web client makes a JPEG, PNG or WebP of 512 KiB or more smaller before upload: at most 2560 px on the long edge, re-encoded as WebP. GIF, SVG and animated images stay as they are.

To do the same to images that were uploaded before, the root user clicks **Compress images** in **Admin → Storage**. It runs in the background while Banyan serves, for files on this server and in S3, and the page shows its progress. Each file keeps its task, page and chat references; the file names change to `.webp`. The originals are replaced: make a backup first if you want to keep them. The old file is released like any unused file, so in S3 it stays 40 days for older backups. Running it again does not change the result.

While Banyan is stopped, the same works from the command line for files on this server (files in S3 are skipped):

```sh
banyan attachments compress --dry-run   # reports the savings, changes nothing
banyan attachments compress
```

## Password recovery without SMTP

The root user opens **Admin → Users**, selects **Manage → Create password recovery link** for the account and shares the 30-minute link through an authenticated channel. The root user changes their own password in Profile instead.

If the person also lost access to their email address, first change it in **Manage → Change email** (see [Email, registration and the app key](#email-registration-and-the-app-key)), then create the recovery link. Changing the email deletes recovery links created before it.

On Banyan Cloud the admin never gets the link. **Manage → Send password reset email** emails it to the account's address (same 30 minutes, the email says an administrator started it), and the request answers `202` with `sent_to` and no `url`. It needs the mail server (`409 smtp_required`), like Change email and Reset two-factor. A person who lost access to their address gets the email changed first, which also emails the new address.

If the root user lost their own password, use (on SQLite, after you stop Banyan) `banyan recovery-link --email <email> --origin <https-origin>`. Never log a link. Unknown or suspended accounts do not receive a link.

## Security checks after proxy changes

- An HTTPS request through a trusted proxy must receive HSTS.
- A login response must use `__Host-banyan_session` with `Secure`, `HttpOnly`, `SameSite=Lax`, and no `Domain`.
- Requests from untrusted peers cannot supply trusted request IDs or forwarded transport.
- A trusted proxy's `X-Request-Id` is used only when it is 1–128 characters of `A-Z a-z 0-9 - . _ : /`. Banyan
  generates a new ID for any other value; it does not reject the request.
- Unsafe API calls with a missing or different `Origin` must return `origin_forbidden`.
- Unknown `/api/*` paths must return `application/problem+json`, never SPA HTML.
- `/api` itself and wrong methods on known API routes must return Problem Details.
- Production mode requires an HTTPS public origin and at least one explicitly trusted proxy. Requests without a verified HTTPS transport are rejected. Development mode is loopback-only.
- Tune the `BANYAN_RATE_LIMIT_*` variables only after observing the endpoint-class defaults (see [Request limits and email caps](#request-limits-and-email-caps)). Limit responses are correlated `429` Problem Details with `Retry-After`; IPv6 clients are grouped by `/64`. The in-memory limiter keeps at most 16,384 entries; when it is full it forgets the entry with the fewest requests, so a flood of new addresses never locks out new clients and does not reset a client at its limit.
- If metrics are enabled, the configured private `/metrics` listener must be reachable only by the monitoring network and must not appear on the public listener.

## Request limits and email caps

Set them with `BANYAN_RATE_LIMIT_<KEY>`, the key in upper case (for example `BANYAN_RATE_LIMIT_GENERAL_PER_MINUTE`).

| Key | Default | What it limits |
|---|---|---|
| `authentication_per_minute` | 30 | Sign-in, sessions, setup and OAuth requests. Cluster-wide. |
| `recovery_per_minute` | 10 | Password reset and open registration requests. Cluster-wide. |
| `invitation_per_minute` | 60 | Invitation requests. Cluster-wide. |
| `upload_per_minute` | 120 | Attachment and chat file uploads. Per server. |
| `general_per_minute` | 600 | Every other API request (chat: 3 times this). The public API (`/api/public/…`) and MCP (`/mcp`) have their own budget with this limit, apart from the web app's. Per server. |
| `workspace_multiplier` | 10 | A workspace may make this many times each limit above. |
| `account_email_cooldown_seconds` | 60 | Time between two registration, password reset or email change emails to one address. |
| `account_emails_per_day` | 5 | Registration, password reset and email change emails to one address in 24 hours. |
| `invitation_emails_per_workspace_per_day` | 100 | Invitation emails of one workspace in 24 hours. |
| `invitation_emails_per_inviter_per_day` | 50 | Invitation emails one person sends in 24 hours, in all workspaces. |

- **Who a request counts against:** first its client IP address, then its credential (the session cookie or the `Authorization` header: a session, an API token, an MCP token), then, for a request with a credential, the workspace in its path (`/api/v1/workspaces/{id}/…` or `/api/public/v1/workspaces/{id}/…`). The first one over its limit refuses the request with `429 rate_limit_exceeded`, and the ones after it do not count it. So a client without a credential cannot use up a workspace's budget, and one address can use at most its own limit of it. The workspace is charged only for a response below 400, because an error does not show that the credential was accepted: a made-up cookie or token gets `405` or `400` before it is checked. So a client cannot use up a workspace's budget without a valid credential of the workspace. Each class has its own budgets, so public API and MCP traffic cannot use up the web app's.
- **Account emails:** registration, password reset and email change links to one address share the cooldown and the daily cap, on every server. Over the cap, Banyan sends nothing and gives the usual `202` answer, so the answer does not tell whether an account exists. Requests for which no email goes out (an unknown address for a reset, an existing account for registration or an email change) do not count. The notice to the old address after an email change has no cap.
- **Invitation emails:** an email invitation over a cap is taken back and answered with `429 invitation_email_limit` and `Retry-After`. Invitation links (`"delivery": "manual"`) have no cap. The subject is always "You have been invited to Banyan"; the body names the workspace on one line, in quotes, without control or direction characters, and at most 60 characters long. The inviter's name is not in the email.
- Values: the per-minute limits 1 to 1,000,000; `workspace_multiplier` 1 to 1000; the cooldown 0 to 86,400 seconds; the daily caps 1 to 100,000.
- **Fixed HTTP limits:** a client must send a request's headers within 30 seconds, or Banyan closes the connection. A request that has no response after 60 seconds gets `408 request_timeout`; WebSockets, uploads, downloads, exports and the Admin routes have no such limit. A request body may be at most 2 MiB, except a `multipart/form-data` upload, which may be up to `BANYAN_UPLOAD_MAX_REQUEST_BYTES`. Give the reverse proxy timeouts at least this long.

## Monitoring and operational ownership

Existing endpoints:

- `GET /health/live` — process liveness
- `GET /health/ready` — serving readiness; treat 503 as take-out-of-proxy
- Optional private `GET /metrics` when `BANYAN_METRICS_LISTEN` is set

Alerting should live in the operator's existing monitor (systemd, Caddy, Prometheus, host disk checks). Do not scrape `/metrics` through the public origin.

Suggested thresholds:

- Readiness 503 for more than 2 minutes → page the primary
- Backup directory missing a verified snapshot newer than 36 hours → page the primary
- Filesystem for database/attachments/backups above 85% → ticket the fallback owner

Ownership template (fill with real names before rollout):

| Area | Primary | Fallback |
|---|---|---|
| Account recovery / invitations | | |
| Backups and restore rehearsal | | |
| Upgrades and rollback | | |
| Incident response | | |


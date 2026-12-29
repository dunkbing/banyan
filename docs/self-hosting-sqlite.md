# Self-hosting with one Docker container (SQLite)

This guide runs Banyan as one container with `docker run`, without Compose. Banyan keeps its data in SQLite, inside a
Docker volume. You put your own HTTPS reverse proxy (Caddy, nginx, Traefik) in front of it.

## Requirements

- A Linux server with Docker.
- A DNS name (for example `banyan.example.com`) that points to the server.
- An HTTPS reverse proxy on the server. Banyan in production accepts only HTTPS requests from a trusted proxy.

## 1. Make the settings file

```sh
sudo mkdir -p /etc/banyan
sudo tee /etc/banyan/banyan.env >/dev/null <<EOF
BANYAN_PUBLIC_ORIGIN=https://banyan.example.com
BANYAN_TRUSTED_PROXIES=127.0.0.1/32,172.17.0.1/32
BANYAN_APP_KEY=$(openssl rand -base64 32)
EOF
sudo chmod 600 /etc/banyan/banyan.env
```

| Variable | Value |
|---|---|
| `BANYAN_PUBLIC_ORIGIN` | The exact `https://` URL that users open. |
| `BANYAN_TRUSTED_PROXIES` | `127.0.0.1/32` for the image healthcheck, plus the Docker bridge gateway: a proxy on the host reaches the published port from this address. `172.17.0.1` is the default. Check yours with `docker network inspect bridge -f '{{(index .IPAM.Config 0).Gateway}}'`. |
| `BANYAN_APP_KEY` | Banyan encrypts saved secrets (SMTP password, S3 secret, GitHub App keys, 2FA) with it. Keep a copy of `/etc/banyan/banyan.env` off the server: without the key, Banyan cannot read these secrets. |

The image already sets `BANYAN_ENV=production`, `BANYAN_BIND=0.0.0.0`, the SQLite path
`/var/lib/banyan/banyan.sqlite`, attachments in `/var/lib/banyan/attachments` and backups in `/var/backups/banyan`.

Put more `BANYAN_*` variables in the same file, one per line, for example outgoing mail:

```sh
BANYAN_SMTP_HOST=smtp.example.com
BANYAN_SMTP_USERNAME=banyan@example.com
BANYAN_SMTP_PASSWORD=change-me
BANYAN_SMTP_FROM=banyan@example.com
```

Banyan refuses to start when it finds an unknown `BANYAN_*` variable. For all variables, see
[Configuration](operations.md#configuration) and
[Instance settings from environment variables](operations.md#instance-settings-from-environment-variables).

## 2. Start Banyan

```sh
docker run -d --name banyan --restart unless-stopped \
  --read-only --tmpfs /tmp:size=64m --cap-drop ALL --security-opt no-new-privileges \
  --env-file /etc/banyan/banyan.env \
  -p 127.0.0.1:8080:8080 \
  -v banyan-data:/var/lib/banyan \
  -v banyan-backups:/var/backups/banyan \
  banyan:latest
```

- `-p 127.0.0.1:8080:8080` publishes the port only on loopback, so only the proxy on this server can reach it. Do not
  publish it on all addresses: the gateway address is trusted, so anyone who reaches the port could fake their
  address and HTTPS.
- The named volumes keep the database, attachments and backups. Use named volumes, not host directories: the
  container runs as UID 65532 and must own the files.
- Image tags: `latest`, a minor version such as `0.4`, or an exact version such as `0.4.1`.

Check that the container is healthy:

```sh
docker ps --filter name=banyan --format '{{.Status}}'
```

## 3. Set up the reverse proxy

The proxy must send `X-Forwarded-For` and `X-Forwarded-Proto` and forward WebSocket upgrades. Caddy does all of
this. A `Caddyfile` on the host:

```
banyan.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

## 4. Create the root account

```sh
docker logs banyan 2>&1 | grep 'setup URL'
```

Keep the URL secret. Open it and create the root account (the only account that can open Admin). Banyan then asks for
your first workspace and project. If the URL is lost, stop Banyan and run
`docker run --rm --env-file /etc/banyan/banyan.env -v banyan-data:/var/lib/banyan banyan:latest setup-token rotate`,
then start it again.

## Backups

Make backups in **Admin → Backups**, or turn on automatic backups in **Admin → Storage**. They are in the
`banyan-backups` volume, on the same disk: copy them off the server, or send backups to S3.

The CLI can make a backup only while Banyan is stopped, because the running server owns the SQLite file:

```sh
docker stop banyan
docker run --rm --read-only --tmpfs /tmp --env-file /etc/banyan/banyan.env \
  -v banyan-data:/var/lib/banyan -v banyan-backups:/var/backups/banyan \
  banyan:latest backup create
docker start banyan
```

`docker exec banyan /banyan backup list` lists the backups while Banyan runs.

## Upgrade

1. Make a backup and check that it is complete.
2. Pull the new image, then replace the container with the same `docker run` command as in step 2:

   ```sh
   docker pull banyan:latest
   docker stop banyan && docker rm banyan
   docker run -d --name banyan ...   # the same command as in step 2
   ```

Banyan runs the database migrations at startup. An older image cannot open a newer database, so keep the old image tag
and its backup until the new version works. Never run two Banyan containers on one SQLite volume.

## Useful commands

| Command | Does |
|---|---|
| `docker logs -f banyan` | Shows the log. |
| `docker exec banyan /banyan config check` | Checks the configuration. |
| `docker exec banyan /banyan config show` | Shows the effective configuration, secrets redacted. |
| `docker exec -it banyan /banyan db` | Opens a SQLite shell. Make a backup first. |

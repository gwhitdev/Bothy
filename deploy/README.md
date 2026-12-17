# Sample deployment

This puts the Trips example on one Linux server. Caddy gets the HTTPS certificate and renews it.

You need:

- a server with Docker and Compose, and 1 GB of memory or more for the build
- a domain name with a DNS record that points to the server
- ports 80 and 443 open

## Start

```sh
git clone https://github.com/gwhitdev/Bothy && cd Bothy/deploy
cp .env.example .env      # Then put your domain name in .env.
docker compose up -d --build
docker compose logs app   # Shows the admin password. It shows one time.
```

Open your domain, sign in as `admin`, and change the password on your account page. The old password stays in the log, so change it before you share the server.

To deploy the documentation website, set `APP=./docs` in `.env`.

The app log shows `listen=:8080`. That port is inside Docker, and only Caddy can reach it. Do not open port 8080. Open `https://` and your domain.

## Try it on your own computer

Set `DOMAIN=localhost` in `.env`, start it, and open <https://localhost>. Caddy makes its own certificate, so the browser can show a warning one time.

## If the page does not open

1. Open `https://` and the domain in `.env`, not the IP address of the server. Caddy sends an empty page to each other name.
2. Run `docker compose ps`. The `app` and `caddy` services must show `running`.
3. Run `docker compose logs caddy`. An error about the certificate means that the DNS record does not point to this server yet, or that ports 80 and 443 are closed.
4. Open ports 80 and 443 in the firewall of the server and of the cloud provider. For example: `sudo ufw allow 80,443/tcp`.
5. If you changed `DOMAIN`, run `docker compose up -d` again. The app answers only to the name in `DOMAIN`.

## Update

```sh
git pull && docker compose up -d --build
```

The app stops for some seconds. The data stays.

## Back up

```sh
docker compose exec app /app backup /data/copy.db
docker compose cp app:/data/copy.db "./trips-$(date +%F).db"
```

The backup command does not replace a file. Before the next backup, remove `copy.db`:

```sh
docker run --rm -v bothy_data:/data alpine rm /data/copy.db
```

Keep the copies on a different computer.

## Restore

```sh
docker compose stop app
docker run --rm -v bothy_data:/data -v "$PWD:/from:ro" alpine sh -c \
  'rm -f /data/app.db-wal /data/app.db-shm && cp /from/trips-2026-12-16.db /data/app.db && chown 65532:65532 /data/app.db'
docker compose start app
```

## Remove

`docker compose down` stops the app and keeps the data. `docker compose down -v` also deletes the data.

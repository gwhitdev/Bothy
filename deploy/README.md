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

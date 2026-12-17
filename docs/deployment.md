# Deployment

- [Introduction](#introduction)
- [Server Requirements](#server-requirements)
- [Docker and Caddy](#docker-and-caddy)
- [Without Docker](#without-docker)
- [HTTPS](#https)
- [Health Check](#health-check)
- [Updates](#updates)
- [Checklist](#checklist)

## Introduction

A Bothy app is one program that contains its assets. You need a server, a folder for the data and a proxy that gives HTTPS.

## Server Requirements

- Linux, with a disk that stays after a restart
- one instance of the app

> [!WARNING]
> Do not use a host that deletes the disk on each deployment, or that starts more than one copy. SQLite needs one lasting disk on one server. Do not put the data folder on a network drive.

## Docker and Caddy

The `deploy` folder has a full sample. Caddy gets the HTTPS certificate and renews it.

```sh
git clone https://github.com/gwhitdev/Bothy && cd Bothy/deploy
cp .env.example .env
docker compose up -d --build
docker compose logs app
```

Put your domain name in `.env` before you start. Set `APP` to the folder of your app. The log shows the password of the first admin one time.

Then open `https://` and your domain. The app listens on port 8080 inside Docker only, so do not open that port. To try the sample on your own computer, set `DOMAIN=localhost` and open <https://localhost>.

The guide in `deploy/README.md` also tells you how to update, back up and restore.

## Without Docker

Build the program on the same type of system as the server:

```sh
go build -trimpath -ldflags="-s -w" -o trips ./examples/trips
```

Copy it to the server, and make a `systemd` service:

```ini
[Service]
ExecStart=/opt/trips/trips
Environment=BOTHY_HOSTS=trips.example.com
Environment=BOTHY_PROXY=1
Environment=BOTHY_DATA=/var/lib/trips
DynamicUser=yes
StateDirectory=trips
Restart=always

[Install]
WantedBy=multi-user.target
```

The log shows the address to open after `open=`. Then put Caddy in front of it. This is the full `Caddyfile`:

```txt
trips.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

## HTTPS

Sign-in needs HTTPS on each host except `localhost`. The session cookie does not go through plain HTTP.

The proxy must send the original `Host` header. Caddy does this. For nginx, add `proxy_set_header Host $host;` and `proxy_set_header X-Forwarded-For $remote_addr;`.

## Health Check

`/healthz` returns `ok`. It accepts each host name, so a load balancer can use an IP address.

## Updates

Stop the old program before the new one starts. The app waits up to 15 seconds for the data folder, so a short overlap is safe. It completes the requests that run when it gets `SIGTERM`.

## Checklist

1. Set `BOTHY_HOSTS`.
2. Set `BOTHY_PROXY=1` only if clients cannot reach the app directly.
3. Change the password of the first admin.
4. Run `app describe` and read the policy of each page and action.
5. Make a [backup](database.md#backups) each day, and try to restore one.

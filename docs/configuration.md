# Configuration

- [Introduction](#introduction)
- [Environment Variables](#environment-variables)
    - [Host Names](#host-names)
    - [The Secret](#the-secret)
    - [Behind a Proxy](#behind-a-proxy)
- [Configuration in Code](#configuration-in-code)
- [The App](#the-app)
- [Commands](#commands)

## Introduction

A Bothy app has no configuration file. `bothy.New` reads its settings from the environment. Each setting has a default that is safe on your own computer.

## Environment Variables

| Variable | Use | Default |
|---|---|---|
| `BOTHY_ADDR` | The address of the server | `127.0.0.1:8080` |
| `PORT` | The port on all addresses. `BOTHY_ADDR` has priority | |
| `BOTHY_DATA` | The folder for the database and the secret | `data` |
| `BOTHY_HOSTS` | The host names that the app answers to, with commas | |
| `BOTHY_SECRET` | The key that signs sessions, 32 characters or more | Made on the first start |
| `BOTHY_PROXY` | Set it to `1` behind a proxy | |
| `BOTHY_DEV` | Set it to `1` to read [templates](templates.md#changing-templates-while-you-work) again for each page | |

### Host Names

Set `BOTHY_HOSTS` in production. The app then refuses a request for a different host name.

If you do not set it, an app on a local address answers to local names only. This protects a development server from DNS rebinding.

### The Secret

If you do not set `BOTHY_SECRET`, Bothy makes a key and keeps it in the data folder. A new key ends all sessions.

### Behind a Proxy

Behind a proxy, all requests come from the address of the proxy. Set `BOTHY_PROXY=1` to read the client address from the `X-Forwarded-For` header. The rate limits use this address.

> [!WARNING]
> Set `BOTHY_PROXY` only if a client cannot reach the app without the proxy. If a client can, it can send a false address.

## Configuration in Code

Use `NewWith` to give the settings in code. It does not read the environment. This is useful in [tests](testing.md).

```go
app := bothy.NewWith(bothy.Config{
	Name:    "Trips",
	Addr:    ":9000",
	DataDir: "/var/lib/trips",
	Hosts:   []string{"trips.example.com"},
})
```

## The App

Set the fields of `App` before you call `Run`:

```go
app.Style = `:root { --main: light-dark(#5b2a86, #d3b1f2) }`
app.Start = func() { fmt.Println("Runs one time, before the first request") }
```

| Field | Use |
|---|---|
| `Nav` | More content for the header |
| `Style` | CSS after the base style |
| `Script` | [JavaScript](javascript.md) for the app |
| `Funcs` | Functions for [templates](templates.md#your-own-functions) |
| `SignInPath` | The page for people who are not signed in |
| `Users`, `Tokens` | [Authentication](authentication.md#custom-authentication) |
| `Start` | Code that runs before the first request |
| `Log` | The [logger](errors.md#logging) |

The menu in the header is not a field. Call [`app.Menu`](pages.md#the-menu) with the handles of the pages.

## Commands

| Command | Use |
|---|---|
| `app` | Start the server |
| `app describe` | Print all pages and actions as JSON, with the file and line that declared each one |
| `app backup file.db` | Copy the database while the app runs |

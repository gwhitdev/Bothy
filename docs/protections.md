# Protections

- [Introduction](#introduction)
- [SQL Injection](#sql-injection)
- [Cross-Site Scripting](#cross-site-scripting)
    - [Content Security Policy](#content-security-policy)
- [Cross-Site Requests](#cross-site-requests)
- [Access to the Rows of Other Users](#access-to-the-rows-of-other-users)
- [Changed Form Values](#changed-form-values)
- [Passwords](#passwords)
- [Rate Limits](#rate-limits)
- [Private Data](#private-data)
- [What You Must Do](#what-you-must-do)

## Introduction

This page lists the attacks that Bothy protects against, and the work that stays with you.

> [!WARNING]
> Bothy is at version 0. Nobody independent has examined its security. Do not use it for sensitive data yet.

## SQL Injection

The SQL must be a constant in your program. This compiles:

```go
trips.Where(c, "name = ?", c.Query("name"))
```

This does not compile, because Go does not accept a string variable there:

```txt
trips.Where(c, "name = '" + c.Query("name") + "'")
```

## Cross-Site Scripting

All text in HTML is escaped. See [Escaping](html.md#escaping).

### Content Security Policy

Bothy sends a strict policy with each page. The browser runs scripts only from your own app. Inline scripts, inline styles and `eval` do not work. A different site cannot show your app in a frame.

## Cross-Site Requests

A form on a different site cannot run an action. Bothy examines the `Sec-Fetch-Site` and `Origin` headers, and the cookie has `SameSite=Lax`. You do not add a token to a form.

## Access to the Rows of Other Users

A table with an [owner](authorization.md#owned-rows) shows each user only their own rows. Bothy refuses SQL on such a table, unless the SQL has `:me`.

## Changed Form Values

Bothy signs the values from [`Fix`](actions.md#fixed-values) and calculates [`computed`](reactive-forms.md#calculating-values) fields on the server. A user cannot change them in the form.

## Passwords

Bothy keeps a hash (PBKDF2 with SHA-256, 600,000 rounds). The sign-in action permits 10 tries in a minute from one address.

## Rate Limits

One address can send 120 requests that change data in 10 seconds. `bothy.Limit` gives an action its own limit. The counts are in memory, so a restart clears them.

## Private Data

Put `private:""` on a table field that must not be in the JSON of a row:

```go
type Guest struct {
	Name  string
	Phone string `private:""`
}
```

This applies to a `bothy.Row`. It does not apply to your own structs or to `bothy.Query`.

## What You Must Do

- Put `owner` on each table with private rows, and review each use of `:me` and `AllOwners`.
- Use `AskHuman` for an action that deletes, pays, sends or publishes.
- Set `BOTHY_HOSTS`, and use HTTPS.
- Make backups. The database file is not encrypted.

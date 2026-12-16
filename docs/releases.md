# Release Notes

- [Version Policy](#version-policy)
- [Version 0](#version-0)
    - [Known Limits](#known-limits)

## Version Policy

Bothy is at version 0. A function can change its name or its behavior between two releases. Each such change is in this file.

Before you update an app, read this page and make a [backup](database.md#backups).

## Version 0

The first public version includes:

- actions that work as a form, a JSON API and an MCP tool
- SQLite with automatic changes to tables
- live pages
- the `ui` package and data grids
- accounts, sessions and API tokens
- a sample deployment with Docker and Caddy

### Known Limits

- Bothy runs on one server.
- There is no file upload, no email and no password reset by email.
- There is no OAuth for MCP clients. They use a bearer token.
- Nobody independent has examined the security.

# API and AI Agents

- [Introduction](#introduction)
- [Tokens](#tokens)
- [The JSON API](#the-json-api)
- [The MCP Server](#the-mcp-server)
- [Human Approval](#human-approval)
- [Coding Agents](#coding-agents)

## Introduction

Each [action](actions.md) is also an API call and an MCP tool, unless it has `HumansOnly()`. The same policy and checks apply.

## Tokens

A program sends a bearer token. With [accounts](authentication.md), a user makes a token on the account page. The program can then do what that user can do.

Without a token, a program can use only the `Public` actions. A program cannot use a session cookie.

## The JSON API

Send a `POST` request with JSON to `/api/` and the name of the action:

```sh
curl https://trips.example.com/api/add_trip \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "Ogwen", "leaves": "2027-02-12", "status": "Idea"}'
```

```json
{ "result": { "id": "PMGZ4L4RUYNLSH2OHXL7CHYI75", "created": "2026-12-16T20:50:52Z", "name": "Ogwen" } }
```

| Status | Meaning |
|---|---|
| 200 | The result is in `result` |
| 202 | A person must approve the call |
| 401 | There is no token, or it is not valid |
| 403 | The user is not permitted |
| 422 | The input is not correct. See `fields` |
| 429 | Too many calls |

`/openapi.json` describes the actions that the token can use.

## The MCP Server

The address is `/mcp`. It uses Streamable HTTP. The configuration of a client usually looks like this:

```json
{
  "mcpServers": {
    "trips": {
      "type": "http",
      "url": "https://trips.example.com/mcp",
      "headers": { "Authorization": "Bearer bothy_..." }
    }
  }
}
```

The agent sees only the tools that its user is permitted to use. Bothy does not support OAuth, so a client that accepts only OAuth cannot connect.

## Human Approval

An agent can make a mistake, or follow an instruction in a text that it reads. `AskHuman` stops a dangerous call until a person approves it.

```go
type TripID struct{ ID string }

func removeAction() {
	bothy.Action(app, "remove_trip", "Remove a trip.", bothy.SignedIn,
		func(c *bothy.Ctx, in TripID) (bothy.Row[Trip], error) { return trips.Remove(c, in.ID) },
		bothy.AskHuman(func(c *bothy.Ctx, in TripID) string {
			trip, ok := trips.Get(c, in.ID)
			if !ok {
				return "Remove a trip that does not exist now."
			}
			return "Remove “" + trip.Data.Name + "” from the plan."
		}))
}
```

1. The agent calls the tool. It gets an approval ID, and nothing changes.
2. The user sees a banner on each open page of the app.
3. The user reads your sentence, then approves or refuses.
4. Bothy checks the policy again and runs the action one time, with the same input.
5. The agent calls `check_approval` to get the result.

A token cannot approve a call. The same user must do it in the browser. A person who uses the form does not see this step.

> [!NOTE]
> Your sentence is the protection. Show the name of the item, not only its ID.

An approval stops after one hour, or when the app restarts.

## Coding Agents

`AGENTS.md` in the repository teaches a coding agent how to write a Bothy app. `app describe` prints all pages, actions and policies, so an agent can check its own work.

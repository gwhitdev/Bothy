# Request Lifecycle

- [Introduction](#introduction)
- [The Start](#the-start)
- [Checks for Each Request](#checks-for-each-request)
- [The Life of a Page](#the-life-of-a-page)
- [The Life of an Action](#the-life-of-an-action)
- [The Context](#the-context)

## Introduction

There are two types of request. A page reads data. An action can change data. This page shows what Bothy does for each one.

## The Start

`bothy.New` locks the data folder and opens SQLite. Your code then declares tables, actions and pages. Bothy examines each declaration. If one is wrong, the app stops with a message.

`app.Run` runs the `Start` function and starts the jobs. Then it accepts requests.

## Checks for Each Request

1. The host name must be correct.
2. A request that can change data must come from the same site.
3. A client can send 120 such requests in 10 seconds.
4. The body can have 1 MB.

## The Life of a Page

1. Bothy finds the user from the session cookie.
2. The [policy](authorization.md) runs. A person who is not signed in goes to the sign-in page.
3. Your function reads data and returns HTML. All its queries see the database at one moment.
4. Bothy puts the page in the layout and sends it.
5. The browser opens a stream for [live updates](live-updates.md).

A page cannot change data. SQLite refuses it.

## The Life of an Action

A form, the API and MCP all use the same steps:

1. Bothy finds the user, from a cookie for a person or from a token for a program.
2. The policy runs.
3. The rate limit of the action runs, if there is one.
4. The [checks](validation.md) run on the input, and [`React`](reactive-forms.md) calculates its values.
5. If the action has `AskHuman` and a program called it, the request waits for a person.
6. Your function runs in one transaction.
7. If it returns no error, Bothy commits. If it returns an error or stops, all its changes go back.
8. After the commit, the functions from `c.After` run, and live pages get a signal.

A person then goes back to the page of the form. A program gets JSON.

> [!NOTE]
> SQLite has one writer. Actions that change data run one after the other, so keep them short. Give the option `ReadOnly()` to an action that only reads. It does not wait for the writer.

## The Context

Each function gets a `*bothy.Ctx`. It is also a Go `context.Context`. Use it only during the request.

| Part | Use |
|---|---|
| `c.User` | The user. `c.User.ID` is empty if nobody is signed in |
| `c.Machine` | True if a program called |
| `c.Param("id")` | A part of the path |
| `c.Query("q")` | A value after the `?` in the address |
| `c.Path()` | The path of the page |

# Authentication

- [Introduction](#introduction)
- [Accounts](#accounts)
    - [The First Admin](#the-first-admin)
    - [Adding People](#adding-people)
    - [The Current User](#the-current-user)
- [Sessions](#sessions)
- [API Tokens](#api-tokens)
- [Custom Authentication](#custom-authentication)

## Introduction

Authentication finds who the user is. [Authorization](authorization.md) decides what the user can do.

## Accounts

One line adds accounts to an app:

```go
accounts := bothy.AddAccounts(app)
```

You get:

- a page to sign in, at `/sign-in`
- a page to change a password and make API tokens, at `/account`
- a page for an admin to add and remove people, at `/people`
- a link to the account and a button to sign out, in the header

### The First Admin

On the first start, the app makes an admin and prints the password in the terminal. It shows one time. Change it after you sign in.

### Adding People

An admin adds a person on the page `/people`. The page shows a first password one time. Give it to the person, who can change it. People cannot make their own accounts.

### The Current User

```go
app.Page("/hello", "Hello", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
	return h.P("Hello, ", c.User.Name), nil
})
```

`c.User.ID` is the ID of a row in the table `accounts`. Use it to link data to a user, with `ref:"accounts cascade"`. The result of `AddAccounts` has the tables `People` and `Tokens`, and the handles `SignIn` and `SignOut`. Use a handle to show the form on your own page, such as `c.Form(accounts.SignOut)`.

## Sessions

A session is a signed cookie. It is valid for seven days. JavaScript cannot read it.

Bothy finds the user again for each request. Thus a person who is removed loses access immediately. A password change ends all other sessions of that person.

## API Tokens

A token starts with `bothy_`. The database has only its hash, so the app cannot show it again. The removal of a person also removes their tokens.

## Custom Authentication

To use your own accounts, set these fields:

```go
app.Users = func(id string) (bothy.User, bool) {
	return bothy.User{ID: id, Name: "Isla", Roles: []string{"warden"}}, id == "isla"
}
app.Tokens = func(token string) (bothy.User, bool) {
	return bothy.User{ID: "isla"}, bothy.HashToken(token) == "the hash from your data"
}
app.SignInPath = "/sign-in"
```

Bothy calls `Users` for each request from a browser, and `Tokens` for each request with a token. In your sign-in action, check the password, then start the session:

```go
type SignIn struct {
	Password string `kind:"secret"`
}

func signInAction(hash string) {
	bothy.Action(app, "sign_in", "Start a session.", bothy.Public,
		func(c *bothy.Ctx, in SignIn) (string, error) {
			if !bothy.CheckPassword(hash, in.Password) {
				return "", bothy.Fail(422, "The password is not correct.")
			}
			c.GoTo("/")
			return "Signed in", c.SignIn("isla")
		},
		bothy.HumansOnly(), bothy.ReadOnly(), bothy.Limit(10, time.Minute))
}
```

If the user does not exist, call `CheckPassword` with an empty hash. It then uses the same time, so an attacker cannot find the names of users.

To end all sessions of a user, change the field `Session` of the `User` that you return.

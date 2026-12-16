package bothy

import (
	"crypto/rand"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"bothy/h"
	"bothy/ui"
)

// Account is a person who can sign in. AddAccounts keeps them in a table.
type Account struct {
	Name     string `unique:"nocase"`
	Admin    bool
	Password string `private:""` // A hash.
	Session  string `private:""`
}

// Token lets a program act for an account. The table has only the hash.
type Token struct {
	Account string `ref:"accounts cascade"`
	Name    string
	Hash    string    `unique:"" private:""`
	Used    time.Time // Correct to one hour.
}

// Accounts is the result of AddAccounts.
type Accounts struct {
	People *Table[Account]
	Tokens *Table[Token]
}

type signInForm struct {
	Name     string `max:"60"`
	Password string `kind:"secret" max:"200"`
}
type passwordForm struct {
	Now string `label:"Current password" kind:"secret" max:"200"`
	New string `label:"New password" kind:"secret" min:"12" max:"200" help:"Use 12 characters or more."`
}
type tokenForm struct {
	Name string `label:"Name of the program" max:"60"`
}
type personForm struct {
	Name  string `max:"60"`
	Admin bool   `label:"Can manage people"`
}

// AddAccounts adds sign-in, sign-out, passwords, API tokens and a page to
// manage people. An admin has the role "admin". On the first start, the app
// makes one admin and prints the password one time.
func AddAccounts(a *App) *Accounts {
	x := &Accounts{People: OpenTable[Account](a, "accounts"), Tokens: OpenTable[Token](a, "tokens")}
	user := func(r Row[Account]) User {
		u := User{ID: r.ID, Name: r.Data.Name, Session: r.Data.Session}
		if r.Data.Admin {
			u.Roles = []string{"admin"}
		}
		return u
	}
	a.Users = func(id string) (User, bool) {
		r, ok := x.People.Get(nil, id)
		return user(r), ok
	}
	a.Tokens = func(token string) (User, bool) {
		t, ok := x.Tokens.First(nil, "hash = ?", HashToken(token))
		if !ok {
			return User{}, false
		}
		if time.Since(t.Data.Used) > time.Hour {
			x.Tokens.Change(nil, t.ID, func(v *Token) error { v.Used = time.Now(); return nil })
		}
		return a.Users(t.Data.Account)
	}
	a.SignInPath = "/sign-in"
	a.Nav = func(c *Ctx) h.Node {
		if c.User.ID == "" {
			return nil
		}
		return h.Group(ui.NavLink(c.Path(), "/account", c.User.Name), c.Form("sign_out", FormClass("second")))
	}
	start := a.Start
	a.Start = func() {
		if x.People.Count(nil, "1") == 0 {
			password := rand.Text()
			if _, err := x.People.Add(nil, Account{Name: "admin", Admin: true, Password: HashPassword(password), Session: rand.Text()}); err != nil {
				panic(err)
			}
			fmt.Fprintf(os.Stderr, "First start. This password does not show again.\n  name:     admin\n  password: %s\n\n", password)
		}
		if start != nil {
			start()
		}
	}

	a.Page("/sign-in", "Sign in", Public, func(c *Ctx) (h.Node, error) {
		return h.Div(h.Class("narrow"), h.H1("Sign in"), c.Form("sign_in")), nil
	})
	// ReadOnly: the password check is slow, and it must not hold the writer.
	Action(a, "sign_in", "Start a session.", Public, func(c *Ctx, in signInForm) (none, error) {
		r, _ := x.People.First(c, "name = ? collate nocase", in.Name)
		if !CheckPassword(r.Data.Password, in.Password) {
			return none{}, Fail(422, "The name or the password is not correct.")
		}
		c.GoTo("/")
		return none{}, c.SignIn(r.ID)
	}, HumansOnly(), ReadOnly(), Limit(10, time.Minute))
	Action(a, "sign_out", "End the session.", SignedIn, func(c *Ctx, _ none) (none, error) {
		c.SignOut()
		c.GoTo(a.SignInPath)
		return none{}, nil
	}, HumansOnly(), ReadOnly())
	Action(a, "change_password", "Change your password and end all other sessions.", SignedIn, func(c *Ctx, in passwordForm) (none, error) {
		me, _ := x.People.Get(nil, c.User.ID)
		if !CheckPassword(me.Data.Password, in.Now) {
			return none{}, FieldError("now", "This password is not correct.")
		}
		hash := HashPassword(in.New)
		_, err := x.People.Change(c, c.User.ID, func(v *Account) error {
			v.Password, v.Session = hash, rand.Text()
			return nil
		})
		c.After(func() { c.SignIn(c.User.ID) })
		c.Toast("Your password is changed. All other sessions are closed.")
		return none{}, err
	}, HumansOnly(), Limit(10, time.Minute))
	Action(a, "make_token", "Make an API token for a program.", SignedIn, func(c *Ctx, in tokenForm) (none, error) {
		token, hash := NewToken()
		_, err := x.Tokens.Add(c, Token{Account: c.User.ID, Name: in.Name, Hash: hash})
		c.Show("New token", h.Group(h.H1("Token for "+in.Name),
			ui.Alert(ui.Warn, "Copy this token now", "It does not show again."),
			h.Pre(h.Class("copy"), h.A("tabindex", "0"), h.A("aria-label", "Token"), token),
			h.P("The program can do all that you can do, but it must ask you before it removes something."),
			h.P(h.Link(h.Href("/account"), "Back to your account"))))
		return none{}, err
	}, HumansOnly())
	Action(a, "revoke_token", "Stop an API token.", SignedIn, func(c *Ctx, in onlyID) (none, error) {
		if _, ok := x.Tokens.First(c, "id = ? and account = ?", in.ID, c.User.ID); !ok {
			return none{}, Fail(404, "This token does not exist.")
		}
		_, err := x.Tokens.Remove(c, in.ID)
		c.Toast("The token does not work now.")
		return none{}, err
	}, HumansOnly())
	a.Page("/account", "Your account", SignedIn, func(c *Ctx) (h.Node, error) {
		return h.Group(ui.Head("Your account"),
			h.Div(h.Class("columns"),
				ui.Card("Password", c.Form("change_password")),
				ui.Card("API tokens", h.P("A script or an AI agent uses a token to work in this app for you. The MCP address is ", h.Code("/mcp"), "."),
					h.Ul(h.Class("list"), h.Each(x.Tokens.Where(c, "account = ?", c.User.ID), func(t Row[Token]) h.Node {
						used := "Not used yet"
						if !t.Data.Used.IsZero() {
							used = "Used " + Ago(t.Data.Used)
						}
						return h.Li(h.Key(t.ID), h.Span(h.Class("grow"), t.Data.Name, h.Br(), h.Small(used)),
							c.Form("revoke_token", Fix("id", t.ID), Button("Revoke"), FormClass("second")))
					})), c.Form("make_token"))),
			h.If(slices.Contains(c.User.Roles, "admin"), h.P(h.Link(h.Href("/people"), "Manage people")))), nil
	})

	admin := Role("admin")
	Action(a, "add_person", "Make an account for a person.", admin, func(c *Ctx, in personForm) (none, error) {
		password := rand.Text()
		_, err := x.People.Add(c, Account{Name: strings.TrimSpace(in.Name), Admin: in.Admin, Password: HashPassword(password), Session: rand.Text()})
		c.Show("New person", h.Group(h.H1("Account for "+in.Name),
			ui.Alert(ui.Warn, "Give this password to "+in.Name, "It does not show again. They can change it on their account page."),
			h.Pre(h.Class("copy"), h.A("tabindex", "0"), h.A("aria-label", "Password"), password),
			h.P(h.Link(h.Href("/people"), "Back to people"))))
		return none{}, err
	}, HumansOnly())
	Action(a, "remove_person", "Remove an account. Its sessions and tokens stop immediately.", admin, func(c *Ctx, in onlyID) (none, error) {
		if in.ID == c.User.ID {
			return none{}, Fail(422, "You cannot remove your own account.")
		}
		_, err := x.People.Remove(c, in.ID)
		c.Toast("The account is removed.")
		return none{}, err
	}, HumansOnly())
	a.Page("/people", "People", admin, func(c *Ctx) (h.Node, error) {
		return h.Group(ui.Head("People", c.DialogForm("Add person", "add_person")),
			x.People.Grid(c, Grid[Account]{Caption: "People", Sort: "name", Search: []string{"name"}, Columns: []Column[Account]{
				{Title: "Name", Sort: "name", Cell: func(r Row[Account]) any { return r.Data.Name }},
				{Title: "Role", Cell: func(r Row[Account]) any {
					if r.Data.Admin {
						return ui.Badge(ui.Info, "Admin")
					}
					return "Member"
				}},
				{Title: "Action", Cell: func(r Row[Account]) any {
					if r.ID == c.User.ID {
						return "This is you"
					}
					return c.DialogForm("Remove", "remove_person", Fix("id", r.ID), Button("Remove account"), FormClass("danger"),
						Say("Remove the account of "+r.Data.Name+"? Their sessions and tokens stop immediately."))
				}},
			}})), nil
	})
	return x
}

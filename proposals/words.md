# Proposal: Commands in Plain Words

Status: steps 1 to 5 are built in `cmd/bothy`. Each sentence of `bothy` works. Read it with [The Command Line](cli.md).

- [The Request](#the-request)
- [The Decision in Short](#the-decision-in-short)
- [Not a Language Model](#not-a-language-model)
- [The Shape of a Sentence](#the-shape-of-a-sentence)
- [Fields in Plain Words](#fields-in-plain-words)
- [Who Can Use It](#who-can-use-it)
- [bothy create view](#bothy-create-view)
- [All Sentences of bothy](#all-sentences-of-bothy)
- [The Same Words for app](#the-same-words-for-app)
- [Plan First, Then Write](#plan-first-then-write)
- [Half Sentences](#half-sentences)
- [Agents](#agents)
- [The Tests of the Principles](#the-tests-of-the-principles)
- [What We Do Not Add](#what-we-do-not-add)
- [Limits](#limits)
- [Order of Work](#order-of-work)

## The Request

A developer types:

```
bothy create new view trips
```

Bothy writes the view, its table, its actions, its pages and its tests. The code is plain Bothy, as a developer would write it from `AGENTS.md`.

## The Decision in Short

There are two tools, with one grammar:

| Tool | Use | Where it runs |
|---|---|---|
| `bothy` | Writes and changes the code of an app | On the computer of the developer |
| `app` | Looks after an app and its data | Where the app runs. See [cli.md](cli.md) |

Both read a sentence: a verb, a noun, a name, then clauses. `bothy create view trips with name, leaves as date` and `app reset password for admin` have the same shape.

`bothy` is a new program in `cmd/bothy`. It uses only the Go standard library (`go/ast`, `go/format`, `text/template`). The app that it writes is still one program, so [principle 8](../docs/principles.md#8-one-file-to-run) does not change.

This changes a decision in [cli.md](cli.md#what-we-do-not-add). It said "no separate `bothy` program". A program that writes code is a different case from a program that runs the app, and the request needs one.

## Not a Language Model

`bothy` does not guess. It has a fixed list of about 40 words. The same sentence always writes the same files. It needs no network and no key.

The reasons:

- **Principle 3.** A sentence that `bothy` cannot read stops with a message and the nearest correct sentence. A model would write something, and the mistake would show later.
- **Principle 10.** The plan shows exactly what the sentence means. A developer can trust it, and a reviewer can repeat it.
- **Tests.** Each sentence has a golden file in the tests of `bothy`.

An AI agent already understands free language. It turns "I need somewhere to track our kit" into a `bothy` sentence. `bothy help --json` gives it the full grammar. Thus people get plain words, and agents get the freedom of a model, with one fixed tool between them and the code.

## The Shape of a Sentence

```
verb  [a|an|the|new]  noun  name  [clause...]
```

```
bothy create a new view trips with name, leaves as date for signed-in people
      ─────────────── ──── ───── ───────────────────────── ─────────────────
      verb + fillers  noun name  clause: fields            clause: who
```

| Part | Words |
|---|---|
| Verbs of `bothy` | `create`, `add`, `rename`, `remove`, `show`, `check` |
| Verbs of `app` | `start`, `check`, `describe`, `help`, `show`, `make`, `restore`, `run`, `add`, `reset`, `remove`, `revoke`, `do` |
| Same as `create` | `make`, `new` |
| Fillers, which do nothing | `a`, `an`, `the`, `new`, `all` |
| Nouns of `bothy` | `app`, `view`, `section`, `table`, `page`, `action`, `job`, `migration`, `field`, `accounts` |
| Clauses | `with`, `for`, `owned by each person`, `called`, `at`, `every`, `to`, `in`, `singular` |

A name always follows its noun, so a person called `backup` cannot become a command: `app make person backup admin`.

The words come in any case. `bothy Create View Trips` is correct.

A sentence needs no quotes, except for a name with a space (`job "old ideas"`) or a word with an apostrophe. This is why options use `or` and not `|`: the shell reads `|` as a pipe.

### Names

The name of a view or a table is plural, as in the URL and the table: `trips`. `bothy` makes the singular for the Go type and the actions: `Trip`, `add_trip`. It uses simple rules (`trips` to `trip`, `entries` to `entry`, `people` to `person`) and shows the result in the plan. If the rule is wrong, say it:

```
bothy create view geese singular goose
```

## Fields in Plain Words

A field list follows `with`. Commas or `and` separate the fields: `with name, leaves as date and paid as yes or no`. Each field is a name, then words that describe it.

| Words | Go | Tag |
|---|---|---|
| `notes` | `string` | `max:"200"` |
| `notes as long text` | `string` | `kind:"long" max:"5000"` |
| `leaves as date` | `string` | `kind:"date"` |
| `email as email`, `site as url`, `pin as secret` | `string` | `kind:"..."` |
| `grams as number` | `int` | |
| `price as decimal` | `float64` | |
| `paid as yes or no` | `bool` | |
| `status as Idea or Booked or Complete` | `string` | `options:"Idea\|Booked\|Complete"` |
| `trip as link to trips` | `string` | `ref:"trips"` |
| `trip as part of trips` | `string` | `ref:"trips cascade"` |
| `... optional` | | `optional:""` |
| `... unique` | | `unique:"nocase"` for text, `unique:""` for others |
| `... at most 80 characters`, `... from 1 to 500` | | `max:"80"`, `min:"1" max:"500"` |
| `... labelled "Leaves on"` | | `label:"Leaves on"` |
| `... only when status is Booked` | | `show:"status=Booked"` |

Each text field gets a `max`. A field without one is a way to fill the database.

## Who Can Use It

| Words | Policy | Table |
|---|---|---|
| (nothing) | `bothy.SignedIn` | |
| `for signed-in people` | `bothy.SignedIn` | |
| `for admins` | `bothy.Role("admin")` | |
| `for role editor` | `bothy.Role("editor")` | |
| `for everyone` | `bothy.Public` | Only for a page, or an action that does not ask a person first |
| `owned by each person` | `bothy.SignedIn` | Adds `Person string \`owner:"" ref:"accounts cascade" private:""\`` |

A view and a section cannot be for everyone. Each has a remove action that asks a person first, and only a person who is signed in can approve. Bothy stops such an app at the start, so bothy refuses the sentence before it writes.

The short sentence is the safe one. To open a page to the public, the developer must write `for everyone`, and the code then has `bothy.Public`, a name that a reviewer can find.

A view and a section need people who sign in: `AddAccounts`, or the app's own `app.Users`. Without them, Bothy stops the app at the start, because a person must sign in to approve a remove. bothy refuses the sentence and says this. There is no clause `and accounts`, because `and` separates fields.

## bothy create view

This is the sentence in the request.

```
$ bothy create view trips with name unique, leaves as date labelled "Leaves on", status as Idea or Booked or Complete

Plan for examples/trips. Nothing is written yet.

New files
  trips.go          The type Trip, the table "trips", 3 actions and 2 pages
  views/trips.html  The list, with search and a button to add a trip
  views/trip.html   One trip, with forms to change and remove it
  trips_test.go     Tests: add, change and remove; refuses a person who is not signed in
Changes
  main.go           + addTrips(app)   before app.Run()
                    + "/trips"        in app.Menu
                    + app.Templates   with //go:embed views (the app had no templates)

Table trips
  name     text, 200 characters or fewer, unique
  leaves   date, "Leaves on"
  status   Idea, Booked or Complete
Actions
  add_trip      Add a trip.      Signed-in people
  change_trip   Change a trip.   Signed-in people
  remove_trip   Remove a trip.   Signed-in people. A program must ask a person first.
Pages
  /trips        Trips            Signed-in people
  /trips/{id}   Trip             Signed-in people

Write these files? [y/N]
```

### What it writes

`trips.go` has one function. `main.go` calls it. A part of it:

```go
type Trip struct {
	Name   string `max:"200" unique:"nocase"`
	Leaves string `kind:"date" label:"Leaves on"`
	Status string `options:"Idea|Booked|Complete"`
}

type TripID struct {
	ID string `max:"40"`
}

func addTrips(app *bothy.App) {
	trips := bothy.OpenTable[Trip](app, "trips")

	bothy.Action(app, "add_trip", "Add a trip.", bothy.SignedIn,
		func(c *bothy.Ctx, in Trip) (bothy.Row[Trip], error) {
			c.Toast("Added “" + in.Name + "”.")
			return trips.Add(c, in)
		})
	bothy.Action(app, "remove_trip", "Remove a trip.", bothy.SignedIn,
		func(c *bothy.Ctx, in TripID) (bothy.Row[Trip], error) {
			c.GoTo("/trips")
			return trips.Remove(c, in.ID)
		},
		bothy.AskHuman(func(c *bothy.Ctx, in TripID) string {
			t, ok := trips.Get(c, in.ID)
			if !ok {
				return "Remove a trip that does not exist now."
			}
			return "Remove “" + t.Data.Name + "”."
		}))

	app.Page("/trips", "Trips", bothy.SignedIn, func(c *bothy.Ctx) (h.Node, error) {
		return c.View("trips.html", trips.Grid(c, bothy.Grid[Trip]{Caption: "Trips", Search: []string{"name"}, Sort: "name"}))
	})
	// change_trip and /trips/{id} follow.
}
```

The code obeys each rule in `AGENTS.md`:

- `remove_trip` has `AskHuman`, with the name of the item in the sentence.
- Each text field has `max`. The first text field is the title, so it is in `Search` and in the sentence of `AskHuman`.
- With `owned by each person`, the table gets an `owner` field and no filter of its own.
- Each repeated element in the templates has `data-key`.
- No `h.Unsafe` and no inline style.

### When to use section

If all permitted users can see and change all rows, and you will not change the pages, `Manage` does the same work in one line. This is step 1 in `AGENTS.md`. Write `section` for it:

```
bothy create section trips with name unique, leaves as date
```

This writes the struct and one `bothy.Manage` call. The plan of `create view` says when a section would be enough. A view is for a page that you will change.

### After it writes

`bothy` runs, in order:

1. `gofmt` on each Go file that it wrote or changed.
2. `go vet ./...`
3. `go run . describe`, and shows the policy of each new page and action.
4. `go test` for the new tests.

If a step fails, `bothy` puts back each file as it was, and shows the error. A sentence either writes code that compiles and passes its tests, or it writes nothing.

## All Sentences of bothy

| Sentence | Result |
|---|---|
| `bothy create app trips --in examples` | A folder with `main.go`, accounts and a start page. It must be in the Bothy module now |
| `bothy create accounts` | Adds `bothy.AddAccounts(app)` to `main.go`, after `bothy.New` |
| `bothy create view trips with ...` | Table, actions, template pages and tests |
| `bothy create section trips with ...` | A struct and one `bothy.Manage` |
| `bothy create table kit with ...` | A struct and `OpenTable`, without pages or actions |
| `bothy create page /about called About for everyone` | A page in Go that shows a heading. A path without `{...}` goes in the menu |
| `bothy create action archive_trip with id, reason as long text for admins` | An action with an input struct. It answers 501 "not written yet" until you write its work, so a caller never thinks that it did something. A field can be called `id` here |
| `bothy create action pay_invoice ...` | Same. A name that starts with `remove`, `delete`, `pay`, `send` or `publish` gets `AskHuman` |
| `bothy create job "old ideas" every hour` | `app.Every(time.Hour, "old ideas", ...)` |
| `bothy create migration "booked view" with "create view ..."` or `from booked.sql` | `app.Migrate` with the SQL. bothy refuses a migration without SQL: Bothy runs a script one time, so SQL added after the first start would never run |
| `bothy add field notes as long text to trips` | A new field in the struct |
| `bothy rename field name to title in trips` | Renames the Go field and each use of it, with the types of Go, and adds `was:"name"`. It shows each string and template that has the old name, and changes none of them |
| `bothy remove field notes from trips` | Removes the Go field. The plan says that the column and its data stay |
| `bothy remove view trips` | Removes the files and the lines in `main.go` that `create view` wrote. The table and its data stay. If code that stays uses a name from those files, or a table links to this one, bothy lists the lines and refuses |
| `bothy show app` | The same as `go run . describe`, as text |
| `bothy check` | `go vet`, `describe` and `go test`, and a list of lines to review: an action that removes, pays, sends or publishes without `AskHuman`; SQL on an owned table without `:me`; a page that changes data; a call to a different server in an action; sign-in without `Limit`; a repeated element without a key; each `h.Unsafe` and `AllOwners`. Exit code 8 if there are lines to review |

`rename field` is an example of why the words are worth learning. A developer who renames a Go field without `was` loses the data in that column. The sentence cannot make that mistake.

There is no `remove migration`. A migration that ran must stay. See [Migrations](../docs/migrations.md#writing-migrations).

### How it changes code

`bothy` changes existing files in few, safe places: a field in a struct, and one line before `app.Run()` or in `app.Menu`. It uses `go/ast`, so the result is correct Go. If it cannot find the place (for example, the app has no `app.Run()` in `main`), it writes nothing to that file and shows the line to add.

It never changes a function body that it did not write. It does not keep a record of what it wrote. `remove view` finds the files by their names and the function in them, and the plan names each file before it removes it. Code that a person wrote in other files, such as a table in `main.go`, is not for `remove`: bothy refuses it. bothy cannot see if you changed a file that it wrote, so the plan says that your changes go too, and git can get them back. `remove field` refuses to remove an owner, because each person would then see each row.

## The Same Words for app

The commands in [cli.md](cli.md) use the same grammar. They are in that proposal, in this form:

```
app start                          app show status
app start for development          app show tables
app check release                  app show migrations
app describe                       app show jobs
app make backup [called file]      app run job "old ideas"
app restore backup file            app run sql "select ..."
app show people                    app show tokens [for ann]
app add person ann [as admin]      app make token for ann called deploy-bot
app reset password for ann         app revoke token id
app make person ann admin          app show actions
app make person ann member         app do add_trip name=Ogwen
app remove person ann              app check approval id
```

`app do` sends `field=value` pairs, not plain words. The fields are the fields of the action, and the server checks them. A sentence such as `app add trip Ogwen leaving in February` would need a model, and it would put a guess between a person and their data.

## Plan First, Then Write

Each sentence that changes something shows a plan first.

- On a terminal, `bothy` asks `Write these files? [y/N]`.
- Without a terminal, it shows the plan and writes nothing. Add `--yes` to write.
- `--json` writes the plan as JSON: each file with its full content, and each change with the lines before and after.

The same rule is in `app`: a command never asks a question when its input is not a terminal.

## Half Sentences

`bothy create new view` has no name and no fields. On a terminal, `bothy` asks for each missing part:

```
$ bothy create new view
Name of the view, plural (such as trips): trips
Fields, with commas (such as name, leaves as date): name unique, leaves as date
Who can use it? signed-in people, admins, everyone, or owned by each person [signed-in people]:

The full sentence:
  bothy create view trips with name unique, leaves as date for signed-in people

Plan for examples/trips. ...
```

It shows the full sentence before the plan. The next time, the developer can type it, or put it in a script.

Without a terminal, a half sentence stops with code 2 and shows the full form:

```
A view needs a name and fields.
Use: bothy create view trips with name, leaves as date [for signed-in people]
```

### Mistakes

A word that `bothy` does not know stops the sentence. The message gives the nearest word and the position:

```
$ bothy create view trips with name, leaves as dat
                                               ^^^
"dat" is not a type. Did you mean "date"?
The types are: text, long text, date, email, url, secret, number, decimal, yes or no, A or B.
```

## Agents

An agent uses the same sentences and three options:

```sh
bothy help --json                               # The full grammar: verbs, nouns, clauses, types.
bothy create view trips with name, leaves as date --json   # The plan. Nothing is written.
bothy create view trips with name, leaves as date --yes --json
```

The last result has each file that changed, the result of `go vet`, `describe` and `go test`, and the exit code:

| Code | Meaning |
|---|---|
| 0 | Written, and all checks pass. Or: plan only, nothing written |
| 1 | A check failed. Each file is back as it was |
| 2 | The sentence is not correct |
| 9 | A file that the plan must change has changes that `bothy` did not expect. Nothing is written |

## The Tests of the Principles

| Principle | Test | Result |
|---|---|---|
| 1. Say it one time | If a rule changes, how many places change? | One: the code. `bothy` keeps no record. After it writes, the code is the only source |
| 2. Safe by default | If a developer forgets a word, is the app less safe? | No. Without `for`, the policy is `SignedIn`. `remove` gets `AskHuman`. Text gets `max` |
| 3. Fail at the start | Does a mistake wait? | No. A wrong word stops the sentence. Code that does not compile or fails a test is not written |
| 4. One door | Can one caller do more? | The code that it writes uses `Action`, so forms, the API and MCP get one policy |
| 5. The server decides | | Not changed. `bothy` writes server code only |
| 6. For everyone | | The templates use the parts from `ui`, with labels and keys |
| 7. Store facts | | Not changed |
| 8. One file | Is a second program necessary to run the app? | No. `bothy` is for development. The app does not need it |
| 9. Use what people know | Is this a new language? | Yes, a small one. This is the cost. It has about 40 English words, and its output is plain Go. A developer can read the result without `bothy` |
| 10. Say what is true | Would the result surprise a user? | No. The plan shows each file and each policy before it writes |

Principle 9 is the cost. The words are worth learning when they prevent a mistake that is easy to make by hand: a rename without `was`, a remove without `AskHuman`, a text field without `max`, an owner filter written by hand.

## What We Do Not Add

- **A language model in `bothy`.** See [Not a Language Model](#not-a-language-model).
- **Templates that each project can change.** That is a setting for each opinion. Change the code after `bothy` writes it. It is your code.
- **Code that `bothy` keeps the same as the sentence.** `bothy` writes the start. It does not merge a second `create view` into a changed file. It refuses, and shows what is different.
- **Synonyms for each word.** `make` and `new` are the same as `create`, because people use them. Each other synonym is one more thing to read in a script.
- **Plain words for the fields of `app do`.** See [The Same Words for app](#the-same-words-for-app).

## Limits

- The words are English. A second language would need a second list of words, and scripts would not be the same in two places.
- The rules for the singular are simple. `singular` corrects them.
- `bothy` changes existing code only in a struct, in `main`, and in the files that it wrote.
- The test of a view opens its pages only if the app has `AddAccounts` and the policy is signed-in people or admins. It signs in with the real form. With another role or the app's own sign-in, it tests the API only, and the plan says so.
- The test adds a row to each table that the view links to, with empty values. If that table has rules that an empty row breaks, change the test.
- Apps now live in the Bothy module, as in `examples/myapp`. `bothy create app` writes there. When Bothy has a public module path, it can write a new module.

## Order of Work

1. **The parser and `bothy help`.** The words, the field types and the policies, with golden tests. No files are written. *Built.*
2. **`create table`, `create section`, `add field`, `rename field`.** These need the least code. *Built.*
3. **`create view`**, with templates, tests and the checks after it writes. *Built.*
4. **`create page`, `create action`, `create job`, `create migration`, `create accounts`, `create app`.** *Built.*
5. **`remove`, `show app`, `check`.** *Built.*
6. **The same grammar in `app`.** Change [cli.md](cli.md) step 1 to use it.
7. **Documentation.** A page `docs/generator.md`, and a section in `AGENTS.md` that tells agents to use `bothy` sentences for new parts.

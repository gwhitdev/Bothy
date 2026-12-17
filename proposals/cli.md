# Proposal: The Command Line

Status: design. Nothing here is built yet.

- [The Problem](#the-problem)
- [The Decision in Short](#the-decision-in-short)
- [Three Rules](#three-rules)
- [All Commands](#all-commands)
- [Rules for Each Command](#rules-for-each-command)
- [Run and Check](#run-and-check)
- [Look After the Data](#look-after-the-data)
- [People and Tokens](#people-and-tokens)
- [Use the App](#use-the-app)
- [Two Sample Sessions](#two-sample-sessions)
- [How It Works Inside](#how-it-works-inside)
- [The Tests of the Principles](#the-tests-of-the-principles)
- [What We Do Not Add](#what-we-do-not-add)
- [Limits](#limits)
- [Order of Work](#order-of-work)

## The Problem

Today an app has two commands: `app describe` and `app backup file.db`. All other work needs a browser, `curl`, `sqlite3` or a manual procedure:

- If the admin loses the password, there is no way back in.
- A restore is five manual steps. A mistake can delete the data.
- "Before a release, start the new version with a copy of the real data" is a manual procedure.
- An operator cannot see if a job failed, or if migrations ran, without the log.
- An agent in a terminal must write `curl` commands and read HTTP statuses.
- The Docker image has no `sqlite3`, so nobody can examine the data on the server.

## The Decision in Short

The app is the command-line tool. There is no second program.

```
app <command> [arguments] [--json]
```

The commands come from the declarations. Each action is a command. Each table, job and migration shows in the commands that list them. The developer writes no command-line code.

## Three Rules

These rules decide each command in this proposal.

1. **Changes to the data of users go through the door.** `app call` uses the JSON API with a token. It gets the same policy, checks, limits and approvals as a form or an agent. No command changes a table of the app in a different way.
2. **The data folder is the key.** A person who can read the data folder can already read the database and the secret. Commands that look after the app (backups, accounts, jobs) need that folder. They do not pretend to give more protection than the file system gives.
3. **The same words for people and programs.** Each command writes text for people. With `--json`, it writes one JSON object that has the same shape as the API. The exit code tells the result without the text.

## All Commands

```
Run
  app                       Start the server.
  app dev                   Start the server and read templates again for each page.
  app check                 Start the app on a copy of the data, then stop. Report the result.
  app describe              Print all pages, actions, tables, jobs and commands as JSON.
  app help [command]        Show help for all commands, or for one.

Look after the data (needs the data folder)
  app status                Show if the app runs, and the state of the data and the jobs.
  app backup [file]         Copy the database while the app runs.
  app restore file          Put a backup in place of the database. The app must be stopped.
  app sql query [value...]  Run a query that reads. It cannot change data.
  app tables                List the tables, their columns and the number of rows.
  app migrations            List the migrations and when each one ran.
  app jobs                  List the jobs, their last run and their last error.
  app jobs run name         Run one job now.

People and tokens (needs the data folder, and AddAccounts)
  app people                List the accounts.
  app people add name [--admin]
  app people reset name     Make a new password. End all sessions of the person.
  app people admin name yes|no
  app people remove name
  app tokens [name]         List the tokens of all people, or of one person.
  app tokens make name program
  app tokens revoke id

Use the app (through the API, with a token)
  app actions               List the actions that the token can use.
  app call action [field=value...] [--input file] [--wait time]
  app approvals id [--wait time]
```

Options for all commands:

| Option | Environment variable | Use |
|---|---|---|
| `--json` | | Write one JSON object to standard output |
| `--data folder` | `BOTHY_DATA` | The data folder. The default is `data` |
| `--url address` | `BOTHY_URL` | The app for `actions`, `call` and `approvals`. The default is `http://` and `BOTHY_ADDR` |
| | `BOTHY_TOKEN` | The token for `actions`, `call` and `approvals` |

There is no `--token` option. A value on the command line goes into the shell history and into the list of processes.

## Rules for Each Command

### Output

Without `--json`, a command writes text for people to standard output, and errors to standard error. It uses no colour, no table borders and no animation when the output is not a terminal. A screen reader and `grep` can read it.

With `--json`, a command writes exactly one JSON object to standard output, also when it fails. The shape is the shape of the API:

```json
{ "result": { "name": "ann", "admin": false } }
```

```json
{ "error": { "status": 422, "message": "The input is not correct.", "fields": { "name": "This name is in use." } } }
```

A program reads one object. It does not need to read standard error.

### Exit Codes

Each code has one meaning for all commands. Codes 3 to 7 match the statuses of the API, so a program can use the same table for both.

| Code | Meaning | API status |
|---|---|---|
| 0 | The command is complete | 200 |
| 1 | The command failed. Read the message | 500 |
| 2 | The command or an option is not correct | |
| 3 | Not permitted: no token, a token that is not valid, or a policy that refuses | 401, 403 |
| 4 | The input is not correct. Read `fields` | 422 |
| 5 | A person must approve the call | 202 |
| 6 | Too many calls. Try again later | 429 |
| 7 | The item does not exist | 404 |
| 8 | The app does not run (`status` only) | |

### Questions

A command never asks a question when its input is not a terminal. Thus an agent never waits for an answer that it cannot see.

On a terminal, only `restore` and `people remove` ask for confirmation. `--yes` answers the question. `--yes` never approves an action that has `AskHuman`. Only a person in the browser can do that.

### Mistakes

A command that is not correct stops with code 2. The message gives the nearest correct name and the help line:

```
$ app call add_trp name=Ogwen
There is no action "add_trp". Did you mean "add_trip"?
Use: app call add_trip name=text leaves=date status=Idea|Booked|Complete
```

## Run and Check

### app dev

This is `BOTHY_DEV=1 app`. People forget the variable. A command is easier to find in `app help`.

### app check

`check` does the procedure in [Before a Release](../docs/migrations.md#before-a-release) with one command:

1. It copies the database to a temporary folder, with the same method as `backup`. The app can run during this.
2. It runs all declarations on the copy. This changes the tables and runs the new migrations, as a real start does.
3. It runs `Start`, and sends one request to `/healthz`.
4. It stops, removes the copy, and reports.

```
$ ./trips-new check
The copy has 1,204 rows in 4 tables.

Tables
  trips    New column: notes
  kit      No change
Migrations
  weight to grams   Ran in 41 ms. It is new.
Warnings
  trips    12 rows have no owner. No user can see them.

The new version starts correctly with this data.
```

If a declaration is wrong, or old rows break a new `unique` rule, `check` shows the message and stops with code 1. The real data does not change.

`check` does not start the jobs. It runs `Start`, because `AddAccounts` and the first data need it. If your `Start` calls a different server, `check` calls it too. Keep such calls in jobs.

To find mistakes in declarations without data, use `describe`. It already starts the app with an empty database. A second command for this would be a second place to keep correct.

Use `check` in automatic checks before each deployment.

### app describe

`describe` stays the one map of the app for programs. It gets four more lists:

```json
{
  "app": "Trips",
  "pages": [ ... ],
  "actions": [ ... ],
  "tables": [ { "name": "trips", "owner": "", "columns": [ { "name": "name", "type": "text", "unique": "nocase" } ] } ],
  "jobs": [ { "name": "old ideas", "every": "1h0m0s" } ],
  "migrations": [ "booked view", "weight to grams" ],
  "commands": [ { "name": "call", "use": "app call action [field=value...]", "about": "...", "needs": "token" } ]
}
```

An agent that reads `describe` one time knows all that it can do. `app help` writes the same `commands` list as text for people. The two come from one list in the code.

## Look After the Data

These commands need the data folder. They work when the app runs and when it is stopped. The user does not need to know which.

### app status

```
$ app status
Trips runs at http://127.0.0.1:8080 (process 4127, started 3 days ago)
Data       /var/lib/trips: 18 MB, log 2 MB
Tables     4 tables, 1,204 rows
Approvals  1 waits for a person
Jobs       old ideas   Last run 12 minutes ago. Correct.
           forecast    Last run 12 minutes ago. Error: Get "https://weather.example.com": timeout
```

If the app is stopped, `status` says so, and shows only what the data folder can tell. Each value is calculated now. `status` keeps no file of its own.

Exit codes: 0 if the app runs and the last run of each job is correct. 1 if a job failed. 8 if the app does not run. A health check can use the code.

### app backup

The current command stays. Two changes:

- Without a file name, it writes `backups/trips-2026-12-17-1530.db` in the data folder. The data folder is the only folder that the app can surely write to. In the Docker image, the current folder is `/`, and the app cannot write there.
- It still refuses to replace a file. With the time in the name, a new backup never has the name of an old one, so the `rm` step in `deploy/README.md` is not necessary.

### app restore

```
$ app restore trips-2026-12-16.db
This puts trips-2026-12-16.db (16 MB, 1,180 rows) in place of the current data (18 MB, 1,204 rows).
The current data goes to data/before-restore-2026-12-17-1532.db.
Continue? [y/N]
```

Before it changes a file, `restore`:

1. Refuses if the app runs. The message says how to stop it.
2. Runs `pragma integrity_check` on the backup. It refuses a file that is not a correct SQLite database.
3. Copies the current data to `before-restore-...db` in the data folder.

Then it removes `app.db-wal` and `app.db-shm`, and puts the backup in place. A mistake can be undone with a second `restore`.

### app sql

```
$ app sql "select status, count(*) from trips group by status"
status    count(*)
Booked    14
Idea      31
```

Values go after the query, for `?`:

```
$ app sql "select name from trips where leaves > ?" 2027-01-01
```

The connection has `pragma query_only`, so `sql` cannot change data. To change data, use an action. This is the first rule.

This is the only place where SQL is not a constant. It is the operator who writes it, not a user of the app, and the connection cannot write.

Columns with `private`, such as password hashes, read as `null`, also in a `where` clause. The authorizer in `sqlite/shim.c` already sees each column that a query reads. For `sql`, it returns `SQLITE_IGNORE` for a private column, so SQLite gives `null`. This is also true in a join, a view or `select *`. The output says which columns it hid. To see them, write `--private`, a name that a reviewer can find in a script.

> [!WARNING]
> `sql` reads the rows of all owners. The data folder already gives this access, and the protection of `private` is against mistakes, not against the operator. Do not give an agent the data folder if it must not see all data.

### app tables

```
$ app tables
trips      312 rows
  name     text    unique nocase
  leaves   text
  status   text
kit        880 rows
  trip     text    ref trips cascade
  item     text
  grams    integer
```

The columns come from the structs. A column that is in the database but not in a struct shows as `(not in the struct)`. This shows the data that stays after you remove a field.

### app migrations

```
$ app migrations
booked view       Ran 2026-11-02 09:14
weight to grams   Not run. It runs at the next start.
owner of trips    Ran 2026-12-01 18:40. It is not in the code now.
```

### app jobs

`app jobs` lists each job, its period, its last run and its last error. `app jobs run name` runs the job now, in the server if it runs, and shows the result. It waits for the run to end. The normal schedule does not change.

## People and Tokens

These commands exist only if the app calls `AddAccounts`. Without it, `app people` says that the app has no accounts, with code 2.

They are for the operator, who has the data folder. The main use is to get back into an app:

```
$ app people reset admin
New password for admin: 8XJ2... (It does not show again.)
All sessions of admin are closed. Tokens still work.
```

| Command | Result |
|---|---|
| `app people` | Each account: name, admin or member, the date it was made |
| `app people add name [--admin]` | Makes the account. Shows the password one time |
| `app people reset name` | A new password. All sessions end. Tokens still work |
| `app people admin name yes\|no` | Changes the role. Refuses to remove the last admin |
| `app people remove name` | Removes the account. Its sessions and tokens stop. Refuses to remove the last admin |
| `app tokens [name]` | Each token: ID, person, program, last use. Never the token |
| `app tokens make name program` | Makes a token for the person. Shows it one time |
| `app tokens revoke id` | The token stops now |

Each change writes a line to the log of the app, with the command and the user of the operating system.

A token from `tokens make` must be easy to see. The `Token` struct gets a field `By`, with the value `operator` or empty. The account page shows "Made by the operator" for such a token. This is the one change to a table in this proposal.

With `--json`, a new password or token is in `result`. An agent that reads it keeps it in its transcript. The help of the command says this.

## Use the App

These commands go through the JSON API, as `curl` does. They also work for an app on a different computer: set `BOTHY_URL`.

### app actions

```
$ app actions
add_trip      Add a trip.
change_trip   Change a trip.
remove_trip   Remove a trip. A person must approve it.
check_approval  Read the status and the result of a call that a person must approve.
```

The list comes from `/openapi.json`, so it shows only what the token can use. Without a token, it shows the `Public` actions.

`app call add_trip --help` shows the fields from the struct:

```
add_trip: Add a trip.

  name     text, 80 characters or fewer. Must be unique.
  leaves   date, such as 2026-12-31. "Leaves on"
  status   Idea, Booked or Complete

Use: app call add_trip name=text leaves=date status=Idea|Booked|Complete
```

### app call

```
$ app call add_trip name=Ogwen leaves=2027-02-12 status=Idea
Added. id: PMGZ4L4RUYNLSH2OHXL7CHYI75
```

- `field=value` sets a field. The command converts the value to the type of the field: `count=3` sends a number, `paid=true` sends `true`.
- `--input file.json` reads all fields from a file. `--input -` reads them from standard input. Fields after it replace the fields in the file.
- The command does no checks. The server does them, and the command shows its errors at each field:

```
$ app call add_trip name=Ogwen status=Maybe
The input is not correct.
  leaves   This field is necessary.
  status   Use Idea, Booked or Complete.
```

The exit code is 4.

### Approvals

An action with `AskHuman` waits for a person, as it does for an agent:

```
$ app call remove_trip id=PMGZ4L4RUYNLSH2OHXL7CHYI75
A person must approve this in the app: Remove "Ogwen" from the plan.
Approval: Q7WJ3K...
Check it with: app approvals Q7WJ3K...
```

The exit code is 5. `--wait 10m` waits for the person, then shows the result. `app approvals id` shows the state of one approval.

There is no command that approves. A person must approve in the browser. This is [principle 4](../docs/principles.md#4-one-door-for-people-and-programs), and a terminal cannot tell if a person or an agent types in it.

## Two Sample Sessions

### A person on the server

```
$ docker compose exec app /app status
Trips runs at http://0.0.0.0:8080 (process 1, started 2 hours ago)
...
$ docker compose exec app /app people reset admin
New password for admin: ...
$ docker compose exec app /app backup
Copied to /data/backups/trips-2026-12-17-1530.db (18 MB).
$ docker compose cp app:/data/backups/trips-2026-12-17-1530.db .
```

`restore` needs the app to be stopped, and `exec` cannot reach a stopped container. Use `run`, which starts a new container with the same volume:

```
$ docker compose stop app
$ docker compose cp trips-2026-12-16.db app:/data/backups/
$ docker compose run --rm app restore /data/backups/trips-2026-12-16.db --yes
$ docker compose start app
```

This replaces the `alpine` container and the `rm` and `chown` commands in `deploy/README.md`.

### An agent with a token

```sh
export BOTHY_URL=https://trips.example.com
app describe --json > map.json        # Once: all actions and fields.
app call add_trip name=Ogwen leaves=2027-02-12 status=Idea --json
echo $?                                # 0, or 4 with "fields" in the JSON.
app call remove_trip id=PMGZ... --json # 5: a person must approve.
app approvals Q7WJ3K... --wait 30m --json
```

The agent needs `describe` only one time. Each other step is one command, one JSON object and one exit code.

## How It Works Inside

### Which process does the work

The app locks the data folder. A second process cannot open the database to write while the app runs. Thus:

| Work | The app is stopped | The app runs |
|---|---|---|
| Reads (`sql`, `tables`, `migrations`, `people`, `tokens`, `backup`) | The command opens the database read-only | The same. SQLite permits readers in other processes |
| Writes (`people add`, `tokens make`, `jobs run`) | The command takes the lock and does the work | The command sends the work to the app through `data/control.sock` |
| `restore` | The command takes the lock and does the work | Refused |
| `status` | From the data folder | From the data folder and from the app |
| `actions`, `call`, `approvals` | Not possible | HTTP to `BOTHY_URL` |

The same Go function does the work in both columns. Only the process is different.

### The control socket

The app makes `control.sock` in the data folder when it starts. The folder has mode `0700` and the socket has mode `0600`. On Linux, the app also checks that the other process has the same user ID (`SO_PEERCRED`).

The socket accepts only the commands in [People and Tokens](#people-and-tokens), `jobs run` and `status`. It does not accept actions. Actions use the API (the first rule).

### Where the commands start

Today `New` handles `backup`, and `Run` handles `describe`. In this design:

- `New` reads the command. For a command that needs the data folder, it does not wait for the lock, and it opens the database read-only.
- The declarations run as normal, so the command knows all tables, jobs and migrations. `OpenTable` does not change a table in this mode.
- `Run` runs the command, then the program stops.

If the struct and the table are different (the binary is newer than the data), read commands still work, and they show a warning: "Run app check before you start this version."

## The Tests of the Principles

| Principle | Test | Result |
|---|---|---|
| 1. Say it one time | If a field rule changes, how many places change? | One. `call --help`, the type conversion and the checks come from the struct |
| 2. Safe by default | If a developer forgets this, is the app less safe? | No. The developer writes nothing. `sql` is read-only and hides `private` columns unless you write `--private`. `restore` makes a copy first, `backup` does not replace a file, there is no `--token` |
| 3. Fail at the start | Does a mistake wait until a user finds it? | Less than now. `check` runs the new version on the real data before the deployment |
| 4. One door | Can one caller do what the policy refuses to another? | Not through `call`. The operator commands can, for accounts and tokens only, because the data folder already gives full access. The help says so |
| 5. The server decides | Does the client check values? | No. It converts types only. The server checks |
| 6. For everyone | Can a screen reader use it? | Yes. Plain text, no colour for meaning, no animation |
| 7. Store facts | Can two places disagree? | No. `status` calculates each value now. There is no state file |
| 8. One file | Is a second program necessary? | No. The app is the tool. `sqlite3` and `curl` are not necessary |
| 9. Use what people know | Can a developer read it? | SQL for queries, `field=value`, exit codes and environment variables |
| 10. Say what is true | Would the documentation surprise a user? | The help says that the data folder is full access |

### The questions in Proposing a Function

1. **Which real app needs it?** Each app with `AddAccounts`: today a lost admin password has no fix. Each app in Docker: today a restore is five commands with `alpine`.
2. **Which principle does it help, and which does it cost?** It helps 3, 4 and 8. It costs 9 a little: there are about 20 new command names to learn.
3. **What if a developer forgets it?** The developer writes nothing, so they cannot forget it.
4. **What can we remove?** The restore and backup procedures in `deploy/README.md`, the `curl` samples as the main way for scripts, and the release procedure in `migrations.md`.

## What We Do Not Add

- **Commands that the developer writes.** Make an action. It is then a command, an API call, an MCP tool and a form, with one policy. A command of its own would be a second door.
- **A configuration file for the client.** The environment has the URL and the token. A file with a token is a secret that nobody remembers.
- **A command that approves.** See [Approvals](#approvals).
- **A command to change rows of the app.** Use an action. `sql` cannot write.
- **`--as name` to act as a user.** It would be easy to use and difficult to see in a review. `tokens make` gives the same power, but it leaves a token that the person sees on their account page.
- **A separate `bothy` program for new projects.** It would be a second program to install. The samples in `examples` are the start.

## Limits

- On Windows, `control.sock` and `SO_PEERCRED` are not available in the first version. Commands that write need the app to be stopped.
- A Unix socket path can have 107 bytes or fewer. If the path of the data folder is longer, the app writes a warning at the start, and commands that write need the app to be stopped.
- `restore` replaces all data. It cannot restore one table.
- `call` cannot send a file. The API cannot accept one now.
- A token from `tokens make` has no end date, as all tokens now. This is a gap in [principle 2](../docs/principles.md#where-bothy-is-not-there-yet). A fix for tokens also fixes this.

## Order of Work

Each step is useful alone, and each one is one pull request.

1. **Output rules and `help`.** `--json`, the exit codes, the mistakes with "Did you mean". Move `backup` and `describe` to the new rules. Add `dev`.
2. **`check`.** It has the most value for the safety of data.
3. **Read commands.** `status` (from the data folder only), `sql` with the change to the authorizer, `tables`, `migrations`, `jobs`.
4. **`restore`.**
5. **`actions`, `call`, `approvals`.** No change to the server.
6. **The control socket**, then `people`, `tokens` with the `By` field, `jobs run` and the full `status`.
7. **Documentation.** A page `docs/commands.md` in the menu, and changes to `deployment.md`, `database.md`, `migrations.md`, `agents.md` and `deploy/README.md`.

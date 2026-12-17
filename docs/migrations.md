# Migrations

- [Introduction](#introduction)
- [Automatic Changes](#automatic-changes)
    - [Renaming a Field](#renaming-a-field)
    - [Adding an Owner](#adding-an-owner)
    - [Changing a Type](#changing-a-type)
- [Writing Migrations](#writing-migrations)
- [Before a Release](#before-a-release)

## Introduction

Bothy changes a table when you change its struct. You write a migration only for the things that a struct cannot show.

## Automatic Changes

At each start, `OpenTable` compares the struct with the table.

| Change in the struct | Result |
|---|---|
| A new field | A new column. Old rows get an empty value |
| A removed field | Nothing. The column and its data stay |
| A new or changed `unique` or `index` | A new index |
| A different type | The app stops with a message |

If old rows break a new `unique` rule, the app stops and changes nothing.

### Renaming a Field

Tell Bothy the old name. Without it, Bothy makes a new, empty column.

```go
type Trip struct {
	Title string `was:"name"`
}
```

The name in `was` is the column, not the Go field. Keep the tag until each copy of the app has started one time with it.

### Adding an Owner

If you add an [`owner`](authorization.md#owned-rows) field to a table that has rows, the old rows have no owner. No user can see them. The log shows a warning at each start. Set the owner with a migration:

```go
app.Migrate("owner of old trips", `
	update trips set person = (select id from accounts where admin order by created limit 1)
	where person is null or person = ''`)
```

### Changing a Type

Use a new field, and copy the data with a migration:

```go
type Kit struct {
	Item  string
	Grams int // This was: Weight string
}

func changeType() {
	bothy.OpenTable[Kit](app, "kit")
	app.Migrate("weight to grams", "update kit set grams = cast(weight as integer)")
}
```

The old column `weight` is still in the table, so the script can read it.

## Writing Migrations

`app.Migrate` runs an SQL script one time for each database. Use it for a view, a trigger or a [search index](search.md).

```go
app.Migrate("booked view", `
	create view booked as
	select name, leaves from trips where status = 'Booked'`)
```

Put it after the `OpenTable` of the tables that it uses. A script is one transaction.

> [!WARNING]
> Do not change a script that ran. Bothy looks only at its name, so the change has no effect. Add a new migration.

## Before a Release

1. Make a [backup](database.md#backups).
2. Start the new version with a copy of the real data.
3. Then deploy it.

There is no automatic way back. To go back, restore the backup.

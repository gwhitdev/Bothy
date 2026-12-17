# Database: Getting Started

- [Introduction](#introduction)
- [Running SQL Queries](#running-sql-queries)
    - [Reading Rows](#reading-rows)
    - [Changing Rows](#changing-rows)
- [Values](#values)
    - [The Current User](#the-current-user)
- [Transactions](#transactions)
- [Backups](#backups)
- [Performance](#performance)

## Introduction

Bothy includes SQLite. The database is one file, `data/app.db`. There is no server to install.

Use [tables](tables.md) for most work. Use SQL when you need a join, a sum or a report.

## Running SQL Queries

### Reading Rows

`bothy.Query` puts each row in a struct. A column goes to the field with the same name, so `weight_g` goes to `WeightG`.

```go
type Load struct {
	Trip  string
	Grams int
}

func loads(c *bothy.Ctx) []Load {
	return bothy.Query[Load](c, `
		select t.name as trip, sum(k.weight_g) as grams
		from kit k join trips t on t.id = k.trip
		group by t.id
		order by grams desc`)
}
```

For one column, use a simple type:

```go
names := bothy.Query[string](c, "select name from trips order by name")
```

`bothy.One` returns the first row, and `false` if there is none:

```go
heaviest, ok := bothy.One[int](c, "select weight_g from kit order by weight_g desc")
```

A page that uses a query becomes [live](live-updates.md).

### Changing Rows

`c.Exec` returns the number of rows that changed. It works only in an action or a job.

```go
changed, err := c.Exec("update trips set status = ? where leaves < ?", "Complete", "2026-12-31")
```

## Values

Use one `?` for each value. The SQL text must be a constant, so [injection](protections.md#sql-injection) does not compile.

| Go | SQLite |
|---|---|
| `string` | `TEXT` |
| `bool`, `int`, `int64` | `INTEGER` |
| `float64` | `REAL` |
| `time.Time` | `INTEGER`, in microseconds from 1970 |
| `[]byte` | `BLOB` |
| Other types in a table | `TEXT`, as JSON |

### The Current User

`:me` is the ID of the user. You do not give a value for it:

```go
mine := bothy.Query[string](c, "select title from tasks where person = :me")
```

SQL on a table with an [owner](authorization.md#sql-on-owned-tables) must have it.

## Transactions

Each action is one transaction, and each page sees the data at one moment. You do not write `BEGIN` or `COMMIT`. Bothy refuses them.

For code outside a request, use [`app.Do`](scheduling.md#work-outside-a-request).

## Backups

Do not copy `app.db` while the app runs. The copy can be damaged. Use the command:

```sh
./trips backup trips-2026-12-16.db
```

It works while the app runs. It needs the same `BOTHY_DATA` as the app. In code, use `app.Backup`:

```go
app.Every(24*time.Hour, "backup", func(c *bothy.Ctx) error {
	return app.Backup("backup-" + time.Now().Format("2006-01-02-150405") + ".db")
})
```

Move the copies to a different computer. To restore, stop the app, delete `app.db-wal` and `app.db-shm`, put the copy in the position of `app.db`, and start the app.

## Performance

- A commit waits until the data is on the disk.
- Many readers can work at the same time. There is one writer.
- Put `index:""` on a field that you search often.

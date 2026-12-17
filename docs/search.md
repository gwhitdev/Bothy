# Full-Text Search

- [Introduction](#introduction)
- [Making an Index](#making-an-index)
- [Searching](#searching)

## Introduction

The search of a [grid](grids.md) looks for a part of the text. This is sufficient for names and short lists. For long text, use FTS5, the search engine in SQLite. It finds words and puts the best result first.

The website of this documentation uses it. See `docs/main.go`.

## Making an Index

Make a virtual table with a migration, and keep it up to date with triggers:

```go
app.Migrate("trip search", `
	create virtual table trip_search using fts5(name, notes, id unindexed);
	insert into trip_search(name, notes, id) select name, notes, id from trips;

	create trigger trip_search_add after insert on trips begin
		insert into trip_search(name, notes, id) values (new.name, new.notes, new.id);
	end;
	create trigger trip_search_change after update on trips begin
		update trip_search set name = new.name, notes = new.notes where id = new.id;
	end;
	create trigger trip_search_remove after delete on trips begin
		delete from trip_search where id = old.id;
	end;`)
```

## Searching

```go
type Found struct {
	ID   string
	Name string
}

func search(c *bothy.Ctx) []Found {
	words := matchText(c.Query("q"))
	if words == "" {
		return nil
	}
	return bothy.Query[Found](c, `
		select id, name from trip_search
		where trip_search match ? order by rank limit 20`, words)
}

// matchText puts quotes around each word, because FTS5 has its own language.
func matchText(s string) string {
	var out []string
	for _, w := range strings.Fields(s) {
		out = append(out, `"`+strings.ReplaceAll(w, `"`, `""`)+`"*`)
	}
	return strings.Join(out, " ")
}
```

> [!NOTE]
> Do not give the text of the user to `match` without `matchText`. It is not a security problem, but a character such as `"` stops the query with an error.

> [!WARNING]
> A search index is a copy of the text. If the table has an [owner](authorization.md#owned-rows), the index does not know it. Add the owner as an `unindexed` column, and put `and owner = :me` in each search.

The `*` finds the start of a word, so "wint" finds "winter".

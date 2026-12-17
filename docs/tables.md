# Tables

- [Introduction](#introduction)
- [Defining Tables](#defining-tables)
    - [Available Tags](#available-tags)
- [Retrieving Rows](#retrieving-rows)
- [Inserting Rows](#inserting-rows)
- [Updating Rows](#updating-rows)
- [Deleting Rows](#deleting-rows)
- [Unique Values](#unique-values)
- [Relationships](#relationships)
    - [Choices for a Form](#choices-for-a-form)
- [Using Nil](#using-nil)

## Introduction

A table keeps rows of one Go struct. Bothy makes the SQLite table and changes it when you change the struct.

## Defining Tables

```go
type Trip struct {
	Name   string `unique:"nocase"`
	Hut    string
	Leaves string `index:""`
	Status string
	Tags   []string
}

func open() *bothy.Table[Trip] {
	return bothy.OpenTable[Trip](app, "trips")
}
```

A field `LeavesOn` becomes the column `leaves_on`. The tag `name` gives a different name. The columns `id` and `created` are automatic.

### Available Tags

| Tag | Use |
|---|---|
| `unique:""` | Two rows cannot have the same value |
| `unique:"nocase"` | The same, but "Ogwen" and "ogwen" are equal |
| `index:""` | Makes searches on this field fast |
| `ref:"trips"` | Holds the ID of a row in `trips` |
| `ref:"trips cascade"` | Also removes this row with that one |
| `was:"old_name"` | [Renames a column](migrations.md#renaming-a-field) |
| `owner:""` | Holds the ID of the user. See [Owned Rows](authorization.md#owned-rows) |
| `private:""` | Keeps the field out of JSON |
| `name:"weight_g"` | The name of the column |

## Retrieving Rows

Each row is a `bothy.Row[T]` with the fields `ID`, `Created` and `Data`.

```go
everything := trips.All(c)
booked := trips.Where(c, "status = ? order by leaves limit 10", "Booked")
next, found := trips.First(c, "leaves >= ? order by leaves", "2027-01-01")
one, ok := trips.Get(c, id)
total := trips.Count(c, "status <> ?", "Complete")
```

The condition is SQL, as it is after `where`. It can end with `order by` and `limit`. Without an order, the oldest row is first.

## Inserting Rows

```go
trip, err := trips.Add(c, Trip{Name: "Ogwen", Status: "Idea"})
```

The result has the new ID.

## Updating Rows

`Change` reads the row, runs your function and writes the row. No other change can occur between these steps.

```go
trip, err := trips.Change(c, id, func(t *Trip) error {
	if t.Status == "Complete" {
		return bothy.Fail(409, "This trip is complete.")
	}
	t.Status = "Booked"
	return nil
})
```

If the function returns an error, the row stays the same. To change many rows, use [`c.Exec`](database.md#changing-rows).

## Deleting Rows

```go
removed, err := trips.Remove(c, id)
```

It returns the row that it removed. `Get`, `Change` and `Remove` use the ID. `Change` and `Remove` return a 404 error if the row does not exist.

## Unique Values

If a new row breaks a `unique` rule, the form shows "This value is in use." beside the field. Return the error from `Add` or `Change`, and Bothy does the rest. More than one row can have an empty text.

## Relationships

```go
type Kit struct {
	Item string
	Trip string `ref:"trips cascade"`
}

func openBoth() *bothy.Table[Kit] {
	bothy.OpenTable[Trip](app, "trips")
	return bothy.OpenTable[Kit](app, "kit")
}
```

Open `trips` first. SQLite refuses a `Trip` that does not exist. Without `cascade`, it also refuses the removal of a trip that has kit. An empty text means "no link".

To read linked rows, use a condition or a [join](database.md#reading-rows):

```go
things := kit.Where(c, "trip = ?", id)
```

### Choices for a Form

A form shows a field with `ref` as a list of the rows of the other table. The table must give the list with `Choices`. [`Manage`](manage.md) does this for its table. For a table from `OpenTable`, call it yourself:

```go
func openTrips(show *bothy.RouteFor[bothy.RowRef]) *bothy.Table[Trip] {
	trips := bothy.OpenTable[Trip](app, "trips")
	trips.Choices(bothy.SignedIn, show)
	return trips
}
```

- The policy limits who sees the list and the names. A user who is not permitted gets a box for an ID.
- `show` is the page for one row, such as `/trips/{id}`. In the grid of `Manage`, the name links to it. Give `nil` if there is no such page.
- The name of a row is its first text field that is not `private`.

If a form has a field with `ref` to a table without `Choices`, the app does not start, because a person cannot type the ID of a row. An action with `MachinesOnly()` needs no choices, because a program can send the ID.

The names in the list are data from the other table. Choose the policy of `Choices` as you would choose the policy of a page that shows them. `AddAccounts` does not call `Choices` on `People`, so the names of people stay private until you decide who can see them.

## Using Nil

Code outside a request has no `Ctx`. Give `nil` there, such as in `app.Users`. Each call is then its own transaction.

> [!WARNING]
> Inside a request, always give `c`. With `nil`, there is no owner check, and an action that has the writer waits for itself and fails after five seconds.

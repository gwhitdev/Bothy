# Errors and Logging

- [Introduction](#introduction)
- [Errors for the User](#errors-for-the-user)
- [Private Errors](#private-errors)
- [Database Errors](#database-errors)
- [Logging](#logging)

## Introduction

There are two types of error. A `Problem` is for the user to read. All other errors are private. They go to the log, and the user gets a reference number.

## Errors for the User

```go
bothy.Action(app, "close_hut", "Close the hut.", bothy.SignedIn,
	func(c *bothy.Ctx, in struct{}) (int, error) {
		if trips.Count(c, "status = ?", "Booked") > 0 {
			return 0, bothy.Fail(409, "The hut has bookings. Cancel them first.")
		}
		return 1, nil
	})
```

| Function | Use |
|---|---|
| `bothy.Fail(status, message)` | A message for the page or the form |
| `bothy.FieldError(field, message)` | A message beside one field, with the status 422 |

Write what went wrong and how to correct it.

## Private Errors

```go
func readForecast() error {
	_, err := os.ReadFile("forecast.txt")
	return fmt.Errorf("read the forecast: %w", err)
}
```

If an action returns this error, the user sees "Something went wrong. Reference: K7Q2M4XA". The log has the same reference and the full error.

A `panic` gets the same result. It does not stop the server, and the transaction goes back.

## Database Errors

A read function such as `trips.Where` returns no error. If the SQL fails, the request stops, and the user gets a reference number. You do not check for it.

A write function such as `trips.Add` returns an error. Always return it. Bothy changes a broken `unique` or `ref` rule into a message for the user.

## Logging

Bothy uses `log/slog`. It writes one line for each action, with the name, the user, the result and the time. It does not write the input, because the input can be private.

For JSON logs, set `app.Log`:

```go
app.Log = slog.New(slog.NewJSONHandler(os.Stderr, nil))
```

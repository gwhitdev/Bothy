# Scheduled Jobs

- [Introduction](#introduction)
- [Defining Jobs](#defining-jobs)
- [Slow Jobs](#slow-jobs)
- [Work Outside a Request](#work-outside-a-request)

## Introduction

`app.Every` runs a function again and again while the app runs. You do not need `cron` or a queue server.

## Defining Jobs

```go
app.Every(time.Hour, "old ideas", func(c *bothy.Ctx) error {
	_, err := c.Exec("delete from trips where status = 'Idea' and leaves < ?", time.Now().Format(time.DateOnly))
	return err
})
```

The first run occurs when the app starts. After that, the job runs after each period. A run does not start before the last one ends.

Each run is one transaction. If it returns an error, its changes go back, and the error goes to the log. The job runs again after the next period.

## Slow Jobs

> [!WARNING]
> The first use of the database in a job takes the writer. Other actions then wait, and they fail after five seconds.

If a job calls a different server, do that first and use the database after it:

```go
app.Every(time.Hour, "forecast", func(c *bothy.Ctx) error {
	res, err := http.Get("https://weather.example.com/forecast")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	_, err = c.Exec("update settings set forecast = ?", string(body))
	return err
})
```

## Work Outside a Request

`app.Do` runs one function in a transaction. Use it at the start of the app, to add the first data:

```go
app.Start = func() {
	err := app.Do(func(c *bothy.Ctx) error {
		if trips.Count(c, "1") > 0 {
			return nil
		}
		_, err := trips.Add(c, Trip{Name: "First trip"})
		return err
	})
	if err != nil {
		panic(err)
	}
}
```

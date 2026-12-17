package bothy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"

	"bothy/sqlite"
)

// query is SQL text that you write in the program. The type is private on
// purpose. Go accepts a constant here, but not a string variable. Thus a
// program that joins user input into SQL does not compile. Use ? for values.
type query string

// database has one connection that writes and some that read. In WAL mode,
// readers do not wait for the writer.
type database struct {
	path  string
	write chan *sqlite.Conn
	read  chan *sqlite.Conn
	all   []*sqlite.Conn
}

func openDatabase(path string) (*database, error) {
	d := &database{path: path, write: make(chan *sqlite.Conn, 1), read: make(chan *sqlite.Conn, 64)}
	for i := range 1 + max(4, 2*runtime.NumCPU()) {
		c, err := sqlite.Open(path)
		if err != nil {
			return nil, err
		}
		d.all = append(d.all, c)
		setup := "pragma query_only=1"
		if i == 0 {
			// FULL: a change that the app confirmed survives a power failure.
			setup = "pragma journal_mode=wal; pragma synchronous=full"
		}
		if err := c.Script(setup + "; pragma foreign_keys=1; pragma cache_size=-8000"); err != nil {
			return nil, err
		}
		if i == 0 {
			d.write <- c
		} else {
			d.read <- c
		}
	}
	os.Chmod(path, 0o600)
	return d, nil
}

// lock stops app code that tries to end a transaction or to leave read-only
// mode. The framework itself uses Script, which has the same limit, so begin,
// commit and rollback go through Control.
func (d *database) lock() {
	for _, c := range d.all {
		c.Lock()
	}
}

func (d *database) close() {
	for range len(d.all) - 1 { // Wait for the requests that run now.
		select {
		case <-d.read:
		case <-time.After(5 * time.Second):
		}
	}
	select {
	case <-d.write:
	case <-time.After(5 * time.Second):
	}
	for i := len(d.all) - 1; i >= 0; i-- {
		d.all[i].Close()
	}
}

// txn is the transaction of one request.
type txn struct {
	conn  *sqlite.Conn
	write bool
	base  map[string]uint64 // The topic versions from before the first read.
	stop  func()
}

func (a *App) begin(ctx context.Context, write bool) (*txn, error) {
	pool, start := a.db.read, "begin"
	if write {
		pool, start = a.db.write, "begin immediate"
	}
	t := &txn{write: write, stop: func() {}}
	select {
	case t.conn = <-pool:
	default:
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case t.conn = <-pool:
		case <-timer.C:
			return nil, errors.New("no database connection is free. Give c, not nil, to table methods in a request")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	t.base = a.broker.all()
	if err := t.conn.Control(start); err != nil {
		pool <- t.conn
		return nil, err
	}
	if !write && ctx.Done() != nil { // Stop a slow read when the client leaves.
		var mu sync.Mutex
		on := true
		off := context.AfterFunc(ctx, func() {
			mu.Lock()
			defer mu.Unlock()
			if on {
				t.conn.Interrupt()
			}
		})
		t.stop = func() { off(); mu.Lock(); on = false; mu.Unlock() }
	}
	return t, nil
}

func (a *App) end(t *txn, ok bool) error {
	t.stop()
	pool, stmt := a.db.read, "rollback"
	if t.write {
		pool = a.db.write
	}
	if ok {
		stmt = "commit"
	}
	tables := t.conn.Changed()
	err := t.conn.Control(stmt)
	if err != nil && ok {
		t.conn.Control("rollback")
	}
	pool <- t.conn
	if ok && err == nil {
		for _, n := range tables {
			a.broker.publish("table:" + n)
		}
	}
	return err
}

// use gives the connection of the request to fn. All work in one action is one
// transaction. All reads in one page see the same moment.
func (a *App) use(c *Ctx, write bool, fn func(*sqlite.Conn) error) error {
	if c == nil {
		t, err := a.begin(context.Background(), write)
		if err != nil {
			return err
		}
		ok := false
		defer func() {
			if !ok {
				a.end(t, false)
			}
		}()
		if err := fn(t.conn); err != nil {
			return err
		}
		ok = true
		return a.end(t, true)
	}
	if write && c.readOnly {
		return errors.New("a page, a policy or a ReadOnly action cannot change data")
	}
	if c.tx == nil {
		t, err := a.begin(c, !c.readOnly)
		if err != nil {
			return err
		}
		c.tx = t
	}
	q := c.tx.conn
	q.Me, q.Guard = nil, nil
	if c.User.ID != "" {
		q.Me = c.User.ID
	}
	defer func() { q.Me, q.Guard = nil, nil }()
	return fn(q)
}

// isScoped is true in a request, where a table with an owner shows only the
// rows of the user.
func (c *Ctx) isScoped() bool { return c != nil && c.r != nil && c.allOwners == 0 }

// AllOwners turns off the owner check while fn runs. Use it only where the
// policy permits the user to see the rows of all users.
func (c *Ctx) AllOwners(fn func()) {
	c.allOwners++
	defer func() { c.allOwners-- }()
	fn()
}

// guard refuses SQL on a table with an owner, unless the SQL uses :me. own is
// a table that the caller limits in a different way.
func (a *App) guardSQL(c *Ctx, own string) func(reads, writes []string, me bool) error {
	if !c.isScoped() {
		return nil
	}
	return func(reads, writes []string, me bool) error {
		for _, list := range [][]string{reads, writes} {
			for _, n := range list {
				if a.owned[n] != "" && n != own && !me {
					return fmt.Errorf("the SQL uses the table %s, and its rows have an owner. Add a condition such as %s = :me, or use c.AllOwners", n, a.owned[n])
				}
			}
		}
		return nil
	}
}

// finish ends the transaction of the request, if there is one.
func (c *Ctx) finish(ok bool) error {
	t := c.tx
	c.tx = nil
	if t == nil {
		return nil
	}
	return c.app.end(t, ok)
}

// stopRequest carries a database error out of a page or an action.
type stopRequest struct{ err error }

func (s stopRequest) String() string { return s.err.Error() }

func stopIf(err error) {
	if err != nil {
		panic(stopRequest{err})
	}
}

// try runs app code and returns the database error that stopped it.
func try(err *error) {
	if v := recover(); v != nil {
		s, ok := v.(stopRequest)
		if !ok {
			panic(v)
		}
		*err = s.err
	}
}

// Query reads rows with SQL. T is a struct, or one string, number, bool or
// time. Struct fields match columns by name: CreatedAt matches created_at.
// The page becomes live for each table that the SQL uses. If the SQL fails,
// the request stops and the caller gets an error.
//
// The parameter :me is the ID of the user. SQL that uses a table with an owner
// must have it.
func Query[T any](c *Ctx, sql query, args ...any) []T {
	out, err := scan[T](c, string(sql), args)
	stopIf(err)
	return out
}

// One reads the first row. The bool is false if there is no row.
func One[T any](c *Ctx, sql query, args ...any) (T, bool) {
	if rows := Query[T](c, sql, args...); len(rows) > 0 {
		return rows[0], true
	}
	var zero T
	return zero, false
}

func scan[T any](c *Ctx, sql string, args []any) ([]T, error) {
	out := []T{}
	t := reflect.TypeFor[T]()
	single := t.Kind() != reflect.Struct || t == timeType
	var cols []*column
	if !single {
		cols = columnsOf("a query", t)
	}
	var order []*column
	err := c.app.use(c, false, func(q *sqlite.Conn) error {
		q.Guard = c.app.guardSQL(c, "")
		_, reads, err := q.Run(sql, args, func(r sqlite.Row) error {
			v := reflect.New(t).Elem()
			if single {
				if len(r.Columns()) != 1 {
					return fmt.Errorf("the query must have one column")
				}
				if err := (&column{kind: kindOf(t)}).load(v, r.Value(0)); err != nil {
					return err
				}
				out = append(out, v.Interface().(T))
				return nil
			}
			if order == nil {
				for _, name := range r.Columns() {
					x := findColumn(cols, name)
					if x == nil {
						return fmt.Errorf("%s has no field for the column %q", t, name)
					}
					order = append(order, x)
				}
			}
			for i, x := range order {
				if err := x.load(v.Field(x.index), r.Value(i)); err != nil {
					return fmt.Errorf("column %s: %w", x.name, err)
				}
			}
			out = append(out, v.Interface().(T))
			return nil
		})
		for _, n := range reads {
			c.watch("table:" + n)
		}
		return err
	})
	return out, err
}

// Exec changes data with SQL and returns the number of rows. It is part of the
// transaction of the action.
func (c *Ctx) Exec(sql query, args ...any) (int64, error) {
	var n int64
	err := c.app.use(c, true, func(q *sqlite.Conn) (err error) {
		q.Guard = c.app.guardSQL(c, "")
		n, _, err = q.Run(string(sql), args, nil)
		return err
	})
	return n, err
}

// After runs fn when the transaction of the action is safe on disk. Use it to
// send an email. It does not run if the action fails.
func (c *Ctx) After(fn func()) { c.after = append(c.after, fn) }

// Migrate runs an SQL script one time for each data folder. Use it for a view,
// a trigger or an FTS5 table. OpenTable makes normal tables for you. Do not
// change a script that ran. Add a new one with a new name.
func (a *App) Migrate(name string, script query) {
	a.declare(callerLine(), "migration "+name)
	err := a.use(nil, true, func(q *sqlite.Conn) error {
		if err := q.Script(`create table if not exists _bothy_migrations(name text primary key, at integer not null) strict`); err != nil {
			return err
		}
		n, _, err := q.Run("insert or ignore into _bothy_migrations values(?,?)", []any{name, time.Now()}, nil)
		if err != nil || n == 0 {
			return err
		}
		return q.Script(string(script))
	})
	if err != nil {
		mistake("bothy: migration " + name + ": " + err.Error())
	}
}

// Backup writes a complete copy of the database to a new file. The app can run
// at the same time. "app backup file.db" does the same from a shell.
func (a *App) Backup(path string) error { return backup(a.db.path, path) }

func backup(from, to string) error {
	if _, err := os.Stat(from); err != nil {
		return err
	}
	if _, err := os.Stat(to); err == nil {
		return fmt.Errorf("the file %s exists", to)
	}
	c, err := sqlite.Open(from)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, _, err = c.Run("vacuum into ?", []any{to}, nil); err != nil {
		return err
	}
	return os.Chmod(to, 0o600)
}

// dataProblem changes a broken rule of a table into a message for the user.
func dataProblem(err error) *Problem {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return nil
	}
	switch e.Code {
	case sqlite.Unique, sqlite.PrimaryKey:
		_, where, _ := strings.Cut(e.Message, "failed: ")
		where, _, _ = strings.Cut(where, ",")
		_, col, ok := strings.Cut(where, ".")
		if !ok { // An index with a condition gives its own name: table.column.
			_, col, _ = strings.Cut(strings.Trim(strings.TrimPrefix(where, "index "), "'"), ".")
		}
		if col != "" {
			return FieldError(col, "This value is in use.").(*Problem)
		}
		return &Problem{Status: 422, Message: "This value is in use."}
	case sqlite.ForeignKey, sqlite.Trigger:
		return &Problem{Status: 422, Message: "A linked item does not exist, or other items still use this item."}
	}
	return nil
}

func dbPath(dir string) string { return filepath.Join(dir, "app.db") }

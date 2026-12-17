package bothy

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"bothy/sqlite"
)

// Table is an SQLite table with one column for each field of T.
//
// A page that reads a table becomes live: when a row changes, each browser
// that shows the page gets the new version.
//
// Give the Ctx to each method. Use nil only for code outside a request.
type Table[T any] struct {
	app                  *App
	name                 string
	cols                 []*column
	owner                *column
	insert, update, list string
}

// Row is one item in a Table. Its JSON is flat: id, created and the fields.
type Row[T any] struct {
	ID      string
	Created time.Time
	Data    T
}

// MarshalJSON uses the column names. It leaves out fields with the tag private.
func (r Row[T]) MarshalJSON() ([]byte, error) {
	m := map[string]any{"id": r.ID, "created": r.Created}
	v := reflect.ValueOf(r.Data)
	for _, x := range columnsOf("a row", v.Type()) {
		if !x.private {
			m[x.name] = v.Field(x.index).Interface()
		}
	}
	return json.Marshal(m)
}

type kind int

const (
	kText kind = iota
	kBool
	kInt
	kFloat
	kTime
	kBytes
	kJSON
)

var timeType = reflect.TypeFor[time.Time]()

type column struct {
	name, label             string
	index                   int
	kind                    kind
	unique, nocase, idx     bool
	ref                     string
	cascade, private, owner bool
	was                     string
}

func kindOf(t reflect.Type) kind {
	switch {
	case t == timeType:
		return kTime
	case t.Kind() == reflect.String:
		return kText
	case t.Kind() == reflect.Bool:
		return kBool
	case t.Kind() == reflect.Int || t.Kind() == reflect.Int64:
		return kInt
	case t.Kind() == reflect.Float64:
		return kFloat
	case t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8:
		return kBytes
	}
	return kJSON
}

func (x *column) sqlType() string {
	switch x.kind {
	case kBool, kInt, kTime:
		return "INTEGER"
	case kFloat:
		return "REAL"
	case kBytes:
		return "BLOB"
	}
	return "TEXT"
}

func (x *column) definition() string {
	if x.ref != "" { // No link is NULL, so that SQLite does not look for it.
		s := fmt.Sprintf(`%q TEXT REFERENCES %q(id)`, x.name, x.ref)
		if x.cascade {
			s += " ON DELETE CASCADE"
		}
		return s
	}
	def := map[kind]string{kText: "''", kBytes: "x''", kJSON: "'null'", kTime: fmt.Sprint(time.Time{}.UnixMicro())}[x.kind]
	if def == "" {
		def = "0"
	}
	return fmt.Sprintf("%q %s NOT NULL DEFAULT %s", x.name, x.sqlType(), def)
}

var columnCache syncMap[reflect.Type, []*column]

func columnsOf(where string, t reflect.Type) []*column {
	if c, ok := columnCache.get(t); ok {
		return c
	}
	if t.Kind() != reflect.Struct {
		mistake("bothy: " + where + " needs a struct, not " + t.String())
	}
	var out []*column
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		x := &column{name: sf.Tag.Get("name"), label: sf.Tag.Get("label"), index: i, kind: kindOf(sf.Type), was: sf.Tag.Get("was")}
		if x.name == "" {
			x.name = snake(sf.Name)
		}
		if x.label == "" {
			x.label = words(x.name)
		}
		var how string
		how, x.unique = sf.Tag.Lookup("unique")
		x.nocase = how == "nocase"
		_, x.idx = sf.Tag.Lookup("index")
		_, x.private = sf.Tag.Lookup("private")
		if _, x.owner = sf.Tag.Lookup("owner"); x.owner {
			x.idx = true
			if x.kind != kText {
				mistake("bothy: " + t.Name() + "." + sf.Name + ": the owner must be text, because it is the ID of a user")
			}
		}
		if r := strings.Fields(sf.Tag.Get("ref")); len(r) > 0 {
			x.ref, x.cascade = r[0], len(r) == 2 && r[1] == "cascade"
			if x.kind != kText || len(r) > 1 && !x.cascade {
				mistake("bothy: " + t.Name() + "." + sf.Name + `: ref is for text, such as ref:"projects" or ref:"projects cascade"`)
			}
		}
		out = append(out, x)
	}
	columnCache.put(t, out)
	return out
}

func findColumn(cols []*column, name string) *column {
	for _, x := range cols {
		if x.name == name {
			return x
		}
	}
	return nil
}

func (x *column) save(v reflect.Value) (any, error) {
	switch x.kind {
	case kText:
		if x.ref != "" && v.Len() == 0 {
			return nil, nil
		}
		return v.String(), nil
	case kInt:
		return v.Int(), nil
	case kBytes:
		return v.Bytes(), nil
	case kJSON:
		b, err := json.Marshal(v.Interface())
		return string(b), err
	case kFloat:
		return v.Float(), nil
	case kBool:
		return v.Bool(), nil
	}
	return v.Interface(), nil
}

func (x *column) load(dst reflect.Value, v any) error {
	if v == nil {
		return nil
	}
	ok := false
	switch x.kind {
	case kText:
		var s string
		if s, ok = v.(string); ok {
			dst.SetString(s)
		}
	case kBool:
		var n int64
		if n, ok = v.(int64); ok {
			dst.SetBool(n != 0)
		}
	case kInt:
		var n int64
		if n, ok = v.(int64); ok {
			dst.SetInt(n)
		}
	case kFloat:
		var f float64
		if f, ok = v.(float64); ok {
			dst.SetFloat(f)
		} else if n, is := v.(int64); is {
			dst.SetFloat(float64(n))
			ok = true
		}
	case kTime:
		var n int64
		if n, ok = v.(int64); ok {
			dst.Set(reflect.ValueOf(time.UnixMicro(n).UTC()))
		}
	case kBytes:
		var b []byte
		if b, ok = v.([]byte); ok {
			dst.SetBytes(b)
		}
	case kJSON:
		var s string
		if s, ok = v.(string); ok {
			return json.Unmarshal([]byte(s), dst.Addr().Interface())
		}
	}
	if !ok {
		return fmt.Errorf("the database has %T, but the Go type is %s", v, dst.Type())
	}
	return nil
}

// OpenTable opens a table for T, and makes or changes the table to match T.
//
//	unique:""         two rows cannot have the same value; unique:"nocase" ignores case
//	index:""          makes searches on this field fast
//	ref:"projects"    holds the ID of a row in projects; "projects cascade" removes
//	                  this row with that one
//	was:"old_name"    renames a column and keeps its data
//	private:""        keeps the field out of JSON
//	owner:""          holds the ID of the user that the row belongs to
//
// In a request, a table with an owner shows only the rows of the user, and a
// new row belongs to the user. Use Ctx.AllOwners for the rows of all users.
//
// A new field gets a new column. If you remove a field, the column and its data
// stay. Open the table that a ref uses first.
func OpenTable[T any](a *App, name string) *Table[T] {
	if !actionName.MatchString(name) || strings.HasPrefix(name, "sqlite_") || a.tables[name] {
		mistake("bothy: bad table name, or the table is open: " + name)
	}
	typ := reflect.TypeFor[T]()
	cols := columnsOf("table "+name, typ)
	for i := range typ.NumField() {
		checkTags("bothy: "+name+"."+typ.Field(i).Name, typ.Field(i).Tag)
	}
	if len(cols) == 0 {
		mistake("bothy: table " + name + " has no fields")
	}
	for i, x := range cols {
		if !actionName.MatchString(x.name) || x.name == "id" || x.name == "created" || x.name == "rowid" || findColumn(cols[:i], x.name) != nil {
			mistake("bothy: table " + name + " cannot have a field with the name " + x.name)
		}
		if x.ref != "" && !a.tables[x.ref] && x.ref != name {
			mistake("bothy: " + name + "." + x.name + " uses the table " + x.ref + ". Open that table first.")
		}
	}
	a.tables[name] = true
	a.declare(callerLine(), "table "+name)
	if err := a.use(nil, true, func(q *sqlite.Conn) error { return migrate(q, name, cols) }); err != nil {
		mistake(fmt.Sprintf("bothy: cannot open table %s: %v", name, err))
	}
	var names, marks, sets []string
	var owner *column
	for _, x := range cols {
		if x.owner {
			if owner != nil {
				mistake("bothy: table " + name + " has two owners")
			}
			owner = x
			a.owned[name] = x.name
		}
		names = append(names, fmt.Sprintf("%q", x.name))
		marks = append(marks, "?")
		sets = append(sets, fmt.Sprintf("%q=?", x.name))
	}
	list := strings.Join(names, ",")
	return &Table[T]{app: a, name: name, cols: cols, list: list, owner: owner,
		insert: fmt.Sprintf("insert into %q(id,created,%s) values(?,?,%s)", name, list, strings.Join(marks, ",")),
		update: fmt.Sprintf("update %q set %s where id=?", name, strings.Join(sets, ","))}
}

func migrate(q *sqlite.Conn, name string, cols []*column) error {
	have := map[string]string{}
	if _, _, err := q.Run("select name, type from pragma_table_info(?)", []any{name}, func(r sqlite.Row) error {
		have[r.Value(0).(string)] = r.Value(1).(string)
		return nil
	}); err != nil {
		return err
	}
	if len(have) == 0 {
		defs := []string{"id TEXT PRIMARY KEY NOT NULL", "created INTEGER NOT NULL"}
		for _, x := range cols {
			defs = append(defs, x.definition())
		}
		if err := q.Script(fmt.Sprintf("create table %q (%s) strict", name, strings.Join(defs, ", "))); err != nil {
			return err
		}
	} else {
		for _, x := range cols {
			typ, ok := have[x.name]
			if !ok && x.was != "" && have[x.was] != "" {
				if err := q.Script(fmt.Sprintf("alter table %q rename column %q to %q", name, x.was, x.name)); err != nil {
					return err
				}
				typ, ok = have[x.was], true
			}
			if !ok {
				if err := q.Script(fmt.Sprintf("alter table %q add column %s", name, x.definition())); err != nil {
					return err
				}
			} else if typ != x.sqlType() {
				return fmt.Errorf("column %s has the type %s, but the field needs %s. Use a new field name, then copy the data with Migrate", x.name, typ, x.sqlType())
			}
		}
	}
	// Make the indexes again if their definition changed. The name of an index
	// is table.column, so that an error message shows the column.
	for _, x := range cols {
		idx := name + "." + x.name
		want := ""
		if x.unique || x.idx || x.ref != "" {
			u, coll, cond := "", "", ""
			if x.unique {
				u = "unique "
				if x.kind == kText && x.ref == "" {
					cond = fmt.Sprintf(" where %q <> ''", x.name) // Empty text can repeat.
				}
			}
			if x.nocase {
				coll = " collate nocase"
			}
			want = fmt.Sprintf("CREATE %sINDEX %q on %q (%q%s)%s", strings.ToUpper(u), idx, name, x.name, coll, cond)
		}
		now := ""
		if _, _, err := q.Run("select sql from sqlite_schema where type='index' and name=?", []any{idx}, func(r sqlite.Row) error {
			now, _ = r.Value(0).(string)
			return nil
		}); err != nil {
			return err
		}
		if now == want {
			continue
		}
		if now != "" {
			if err := q.Script(fmt.Sprintf("drop index %q", idx)); err != nil {
				return err
			}
		}
		if want != "" {
			if err := q.Script(want); err != nil {
				return err
			}
		}
	}
	return nil
}

// from is the part of the SQL after "from". If the rows have an owner, it is a
// subquery with only the rows of the user. The condition of the app applies to
// its result, so no condition can reach the other rows.
func (t *Table[T]) from(c *Ctx, args []any) (string, []any) {
	if t.owner == nil || !c.isScoped() {
		return fmt.Sprintf("%q", t.name), args
	}
	var me any // Without a user it is NULL, which is equal to nothing.
	if c.User.ID != "" {
		me = c.User.ID
	}
	return fmt.Sprintf("(select rowid, * from %[1]q where %[2]q = ?) as %[1]q", t.name, t.owner.name), append([]any{me}, args...)
}

// claim sets the owner of a row before it is written. In a request it is always
// the user, so nobody can give a row to a different user.
func (t *Table[T]) claim(c *Ctx, v *T) error {
	if t.owner == nil {
		return nil
	}
	f := reflect.ValueOf(v).Elem().Field(t.owner.index)
	switch {
	case c.isScoped() && c.User.ID == "":
		return Fail(401, "Sign in first.")
	case c.isScoped() || f.Len() == 0 && c != nil && c.r != nil:
		f.SetString(c.User.ID)
	}
	if f.Len() == 0 {
		return fmt.Errorf("a row of table %s must have an owner", t.name)
	}
	return nil
}

// checkLinks refuses a link to a row of a different user. SQLite checks only
// that the row exists.
func (t *Table[T]) checkLinks(c *Ctx, v, old *T) error {
	if !c.isScoped() {
		return nil
	}
	for _, x := range t.cols {
		owner := t.app.owned[x.ref]
		if x.ref == "" || owner == "" {
			continue
		}
		id := reflect.ValueOf(v).Elem().Field(x.index).String()
		if id == "" || old != nil && reflect.ValueOf(old).Elem().Field(x.index).String() == id {
			continue
		}
		found := false
		err := t.app.use(c, true, func(q *sqlite.Conn) error {
			_, _, err := q.Run(fmt.Sprintf("select 1 from %q where id = ? and %q = :me", x.ref, owner), []any{id}, func(sqlite.Row) error { found = true; return nil })
			return err
		})
		if err != nil {
			return err
		}
		if !found {
			return FieldError(x.name, "This item does not exist.")
		}
	}
	return nil
}

func (t *Table[T]) prepare(c *Ctx, v, old *T) error {
	if err := t.claim(c, v); err != nil {
		return err
	}
	return t.checkLinks(c, v, old)
}

func (t *Table[T]) rows(c *Ctx, tail string, args []any) ([]Row[T], error) {
	out := []Row[T]{}
	from, args := t.from(c, args)
	sql := fmt.Sprintf("select id,created,%s from %s %s", t.list, from, tail)
	err := t.app.use(c, false, func(q *sqlite.Conn) error {
		q.Guard = t.app.guardSQL(c, t.name)
		c.watch("table:" + t.name)
		_, reads, err := q.Run(sql, args, func(r sqlite.Row) error {
			row := Row[T]{ID: r.Value(0).(string), Created: time.UnixMicro(r.Value(1).(int64)).UTC()}
			v := reflect.ValueOf(&row.Data).Elem()
			for i, x := range t.cols {
				if err := x.load(v.Field(x.index), r.Value(i+2)); err != nil {
					return fmt.Errorf("%s.%s: %w", t.name, x.name, err)
				}
			}
			out = append(out, row)
			return nil
		})
		for _, n := range reads {
			c.watch("table:" + n)
		}
		return err
	})
	return out, err
}

// All returns all rows, oldest first.
func (t *Table[T]) All(c *Ctx) []Row[T] {
	out, err := t.rows(c, "order by rowid", nil)
	stopIf(err)
	return out
}

// Where returns the rows that match an SQL condition, such as
// Where(c, "done = ? and due < ? order by due limit 20", false, today).
func (t *Table[T]) Where(c *Ctx, condition query, args ...any) []Row[T] {
	s := string(condition)
	if l := strings.ToLower(s); !strings.Contains(l, "order by") && !strings.Contains(l, "limit") {
		s += " order by rowid"
	}
	out, err := t.rows(c, "where "+s, args)
	stopIf(err)
	return out
}

// Count returns the number of rows that match an SQL condition.
func (t *Table[T]) Count(c *Ctx, condition query, args ...any) int {
	n, err := t.count(c, string(condition), args)
	stopIf(err)
	return n
}

func (t *Table[T]) count(c *Ctx, cond string, args []any) (int, error) {
	n := 0
	from, args := t.from(c, args)
	err := t.app.use(c, false, func(q *sqlite.Conn) error {
		q.Guard = t.app.guardSQL(c, t.name)
		c.watch("table:" + t.name)
		_, reads, err := q.Run(fmt.Sprintf("select count(*) from %s where %s", from, cond), args, func(r sqlite.Row) error {
			n = int(r.Value(0).(int64))
			return nil
		})
		for _, x := range reads {
			c.watch("table:" + x)
		}
		return err
	})
	return n, err
}

// Get returns one row.
func (t *Table[T]) Get(c *Ctx, id string) (Row[T], bool) {
	out, err := t.rows(c, "where id=?", []any{id})
	stopIf(err)
	if len(out) == 0 {
		return Row[T]{}, false
	}
	return out[0], true
}

// First returns the first row that matches an SQL condition.
func (t *Table[T]) First(c *Ctx, condition query, args ...any) (Row[T], bool) {
	if out := t.Where(c, condition, args...); len(out) > 0 {
		return out[0], true
	}
	return Row[T]{}, false
}

func (t *Table[T]) values(v T, args []any) ([]any, error) {
	rv := reflect.ValueOf(v)
	for _, x := range t.cols {
		a, err := x.save(rv.Field(x.index))
		if err != nil {
			return nil, err
		}
		args = append(args, a)
	}
	return args, nil
}

// Add puts a new row in the table.
func (t *Table[T]) Add(c *Ctx, v T) (Row[T], error) {
	if c != nil && c.readOnly {
		return Row[T]{}, t.app.use(c, true, nil)
	}
	if err := t.prepare(c, &v, nil); err != nil {
		return Row[T]{}, err
	}
	r := Row[T]{ID: rand.Text(), Created: time.Now().UTC().Truncate(time.Microsecond), Data: v}
	args, err := t.values(v, []any{r.ID, r.Created})
	if err == nil {
		err = t.app.use(c, true, func(q *sqlite.Conn) error { _, _, err := q.Run(t.insert, args, nil); return err })
	}
	if err != nil {
		return Row[T]{}, err
	}
	return r, nil
}

// Change edits one row. No other change can occur between the read and the
// write. If edit returns an error, the row stays the same.
func (t *Table[T]) Change(c *Ctx, id string, edit func(*T) error) (Row[T], error) {
	var r Row[T]
	fn := func(c *Ctx) error {
		rows, err := t.rows(c, "where id=?", []any{id})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return Fail(404, "This item does not exist.")
		}
		r = rows[0]
		old := r.Data
		if err := edit(&r.Data); err != nil {
			return err
		}
		if err := t.prepare(c, &r.Data, &old); err != nil {
			return err
		}
		args, err := t.values(r.Data, nil)
		if err != nil {
			return err
		}
		return t.app.use(c, true, func(q *sqlite.Conn) error {
			_, _, err := q.Run(t.update, append(args, id), nil)
			return err
		})
	}
	var err error
	if c == nil {
		err = t.app.Do(fn)
	} else if c.readOnly {
		err = t.app.use(c, true, nil)
	} else {
		err = fn(c)
	}
	if err != nil {
		return Row[T]{}, err
	}
	return r, nil
}

// Remove deletes one row and returns it.
func (t *Table[T]) Remove(c *Ctx, id string) (Row[T], error) {
	var r Row[T]
	fn := func(c *Ctx) error {
		rows, err := t.rows(c, "where id=?", []any{id})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return Fail(404, "This item does not exist.")
		}
		r = rows[0]
		return t.app.use(c, true, func(q *sqlite.Conn) error {
			_, _, err := q.Run(fmt.Sprintf("delete from %q where id=?", t.name), []any{id}, nil)
			return err
		})
	}
	var err error
	if c == nil {
		err = t.app.Do(fn)
	} else if c.readOnly {
		err = t.app.use(c, true, nil)
	} else {
		err = fn(c)
	}
	if err != nil {
		return Row[T]{}, err
	}
	return r, nil
}

// Do runs fn in one transaction, outside a request. Use it in a job or at the
// start of the app.
func (a *App) Do(fn func(c *Ctx) error) (err error) {
	c := &Ctx{Context: a.ctx, app: a}
	done := false
	defer func() {
		if !done {
			c.finish(false)
		}
	}()
	err = func() (err error) {
		defer try(&err)
		return fn(c)
	}()
	if err != nil {
		return err
	}
	done = true
	if err = c.finish(true); err == nil {
		for _, f := range c.after {
			f()
		}
	}
	return err
}

// Every runs a job again and again while the app runs. Each run is one
// transaction. A run never starts before the last one ends.
func (a *App) Every(period time.Duration, name string, job func(c *Ctx) error) {
	a.declare(callerLine(), "job "+name+": every "+period.String())
	a.jobs = append(a.jobs, func() {
		t := time.NewTicker(period)
		defer t.Stop()
		for {
			func() {
				defer func() {
					if v := recover(); v != nil {
						a.Log.Error("job failed", "name", name, "error", fmt.Sprint(v))
					}
				}()
				if err := a.Do(job); err != nil {
					a.Log.Error("job failed", "name", name, "error", err)
				}
			}()
			select {
			case <-a.ctx.Done():
				return
			case <-t.C:
			}
		}
	})
}

func (t *Table[T]) column(name string) *column {
	if name == "created" {
		return &column{name: "created", label: "Created", kind: kTime}
	}
	return findColumn(t.cols, name)
}

// Choices lets a field with ref to this table show a list of the rows in a
// form, and the label of a row in place of its ID in the grid of Manage. The
// label is the first text field that is not private.
//
// who limits the users who see the list and the labels. A user who is not
// permitted gets a box for an ID. show is the page for one row, and a label
// links to it. Give nil if there is no such page. Manage calls Choices for its
// table.
//
// A form for a field with ref to a table without Choices stops the app at the
// start, because a person cannot type the ID of a row.
func (t *Table[T]) Choices(who Policy, show *RouteFor[RowRef]) {
	a := t.app
	who.mustBeSet("the choices of " + t.name)
	if a.refs[t.name] != nil {
		mistake("bothy: table " + t.name + " has choices already. Manage gives them, so call Choices only for a table from OpenTable")
	}
	if a.handler != nil {
		mistake("bothy: call Choices before the app starts")
	}
	name := t.titleColumn()
	a.refs[t.name] = &refInfo{who: who, show: show,
		choices: func(c *Ctx) []Choice {
			rows, err := t.rows(c, fmt.Sprintf("order by %q collate nocase limit 500", name), nil)
			stopIf(err)
			out := []Choice{}
			for _, r := range rows {
				out = append(out, Choice{r.ID, t.rowLabel(r)})
			}
			return out
		},
		label: func(c *Ctx, id string) string {
			if r, ok := t.Get(c, id); ok {
				return t.rowLabel(r)
			}
			return id
		}}
}

// rowLabel is the text that names a row: its first text field that is not
// private, or its ID.
func (t *Table[T]) rowLabel(r Row[T]) string {
	if x := findColumn(t.cols, t.titleColumn()); x != nil {
		if s := reflect.ValueOf(r.Data).Field(x.index).String(); s != "" {
			return s
		}
	}
	return r.ID
}

func (t *Table[T]) titleColumn() string {
	if i := slices.IndexFunc(t.cols, func(x *column) bool { return x.kind == kText && x.ref == "" && !x.private }); i >= 0 {
		return t.cols[i].name
	}
	return "id"
}

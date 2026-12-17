package sqlite

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestTracksTables(t *testing.T) {
	c, err := Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(c.Script(`create table a(id text primary key, n text) strict; -- a comment; with a semicolon
		create table b(id text primary key, a text references a(id) on delete cascade, u text unique) strict;
		create table log(x text) strict;
		create trigger tr after insert on a begin insert into log values(new.id); end;
		create view v as select a.n, b.u from a join b on b.a = a.id;
		create virtual table f using fts5(body);`))
	c.Changed()
	run := func(sql string, writes []string, reads []string, args ...any) {
		t.Helper()
		for range 2 { // The second time uses the cache.
			_, r, err := c.Run(sql, args, nil)
			must(err)
			w := c.Changed()
			slices.Sort(w)
			r = slices.Clone(r)
			slices.Sort(r)
			if !reflect.DeepEqual(w, writes) || reads != nil && !reflect.DeepEqual(r, reads) {
				t.Errorf("%s: changed %v want %v; read %v want %v", sql, w, writes, r, reads)
			}
			writes = nil
			if reads == nil {
				break
			}
		}
	}
	run("insert into a values(?,?)", []string{"a", "log"}, nil, "1", "one")
	run("insert into b values(?,?,?)", []string{"b"}, nil, "x", "1", "")
	run("select count(*) from a", nil, []string{"a"})
	run("select exists(select 1 from b)", nil, []string{"b"})
	run("select * from v", nil, []string{"a", "b", "v"})
	run("delete from a where id = 'none'", nil, nil)
	run("delete from a", []string{"a", "b"}, nil)
	_, r, err := c.Run("select body from f where f match ?", []any{"x"}, nil)
	must(err)
	if !slices.Contains(r, "f") {
		t.Errorf("fts reads %v", r)
	}

	c.Run("insert into b(id,u) values('p','same')", nil, nil)
	_, _, err = c.Run("insert into b(id,u) values('q','same')", nil, nil)
	var e *Error
	if !errors.As(err, &e) || e.Code != Unique {
		t.Errorf("%v", err)
	}
	_, _, err = c.Run("insert into b(id,a) values('q','none')", nil, nil)
	if !errors.As(err, &e) || e.Code != ForeignKey {
		t.Errorf("%v", err)
	}
	var got []any
	_, _, err = c.Run("select ?,?,?,?,?,?", []any{nil, "", []byte{}, 1.5, true, time.UnixMicro(7)}, func(r Row) error {
		for i := range 6 {
			got = append(got, r.Value(i))
		}
		return nil
	})
	must(err)
	if want := []any{nil, "", []byte{}, 1.5, int64(1), int64(7)}; !reflect.DeepEqual(got, want) {
		t.Errorf("%#v", got)
	}
	c.Lock()
	must(c.Control("begin"))
	must(c.Control("rollback"))
	for _, q := range []string{"commit", "begin", "rollback", "pragma query_only=0", "attach 'x' as y", "select 1; select 2"} {
		if _, _, err := c.Run(q, nil, nil); err == nil {
			t.Errorf("%s was permitted", q)
		}
	}
}

func TestCloseTwice(t *testing.T) {
	c, err := Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Error(err)
	}
}

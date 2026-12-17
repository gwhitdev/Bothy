// Package sqlite is a small binding to SQLite. The C source is in this folder,
// so the app needs a C compiler for the build and nothing on the server.
//
// Each Conn records the tables that its statements read and change. Bothy uses
// this to keep pages up to date. Use a Conn from one goroutine at a time.
package sqlite

/*
#cgo CFLAGS: -O2 -w -DSQLITE_THREADSAFE=2 -DSQLITE_DQS=0 -DSQLITE_DEFAULT_MEMSTATUS=0 -DSQLITE_DEFAULT_FOREIGN_KEYS=1
#cgo CFLAGS: -DSQLITE_OMIT_LOAD_EXTENSION -DSQLITE_OMIT_DEPRECATED -DSQLITE_OMIT_SHARED_CACHE -DSQLITE_LIKE_DOESNT_MATCH_BLOBS
#cgo CFLAGS: -DSQLITE_ENABLE_FTS5 -DSQLITE_ENABLE_MATH_FUNCTIONS -DSQLITE_USE_URI=0 -DSQLITE_TEMP_STORE=2
#cgo linux LDFLAGS: -lm
#include <stdlib.h>
#include "shim.h"
*/
import "C"

import (
	"fmt"
	"strings"
	"time"
	"unsafe"
)

// The codes of the errors that an app can correct.
const (
	Unique     = 2067
	PrimaryKey = 1555
	ForeignKey = 787
	Trigger    = 1811
	Interrupt  = 9
)

// Error is an error from SQLite.
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("sqlite: %s (%d)", e.Message, e.Code) }

type stmt struct {
	p     *C.sqlite3_stmt
	cols  []string
	vals  []C.bval
	reads []string
	write []string
	me    []bool // For each parameter: is it :me?
	busy  bool
	free  bool // Prepared when the connection was not locked.
}

// Conn is one connection.
type Conn struct {
	// Me is the value of the parameter :me. The other parameters have no name.
	Me any
	// Guard can refuse a statement before it runs. It gets the tables that the
	// statement reads and writes, and tells if the statement has :me.
	Guard func(reads, writes []string, me bool) error

	c     *C.bconn
	cache map[string]*stmt
}

// Open opens the file, or makes it.
func Open(path string) (*Conn, error) {
	s := C.CString(path)
	defer C.free(unsafe.Pointer(s))
	c := &Conn{cache: map[string]*stmt{}}
	if rc := C.b_open(s, &c.c); rc != 0 {
		return nil, c.fail()
	}
	return c, nil
}

func (c *Conn) fail() error {
	return &Error{int(C.sqlite3_extended_errcode(c.c.db)), C.GoString(C.sqlite3_errmsg(c.c.db))}
}

// Close closes the connection. A second call does nothing.
func (c *Conn) Close() error {
	if c.c == nil {
		return nil
	}
	c.forget()
	cc := c.c
	c.c = nil
	if C.b_close(cc) != 0 {
		return fmt.Errorf("sqlite: cannot close")
	}
	return nil
}

func (c *Conn) forget() {
	for k, s := range c.cache {
		C.sqlite3_finalize(s.p)
		delete(c.cache, k)
	}
}

// Lock refuses PRAGMA, ATTACH, BEGIN and COMMIT in later statements, so that
// app code cannot end a transaction or leave read-only mode.
func (c *Conn) Lock() {
	c.c.locked = 1
}

func isControl(sql string) bool {
	switch sql {
	case "begin", "begin immediate", "commit", "rollback":
		return true
	}
	return false
}

// Control runs begin, commit or rollback, also after Lock.
func (c *Conn) Control(sql string) error {
	old := c.c.locked
	c.c.locked = 0
	defer func() { c.c.locked = old }()
	_, _, err := c.Run(sql, nil, nil)
	return err
}

// Interrupt stops a statement that runs now. Any goroutine can call it.
func (c *Conn) Interrupt() { C.sqlite3_interrupt(c.c.db) }

func names(s *C.bset) []string {
	if s.len == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(C.GoStringN(s.buf, s.len), "\x00"), "\x00")
}

// Changed returns the tables that changed since the last call.
func (c *Conn) Changed() []string {
	out := names(&c.c.writes)
	C.b_clear(&c.c.writes)
	return out
}

func (c *Conn) prepare(sql string) (*stmt, int, error) {
	free := c.c.locked == 0
	if s := c.cache[sql]; s != nil && !s.busy && (free || !s.free || !isControl(sql)) {
		return s, len(sql), nil
	}
	old := names(&c.c.writes) // Keep the changes of earlier statements.
	C.b_clear(&c.c.writes)
	C.b_clear(&c.c.reads)
	s := &stmt{free: free}
	var tail C.int
	rc := C.b_prepare(c.c, (*C.char)(unsafe.Pointer(unsafe.StringData(sql))), C.int(len(sql)), &s.p, &tail)
	s.reads, s.write = names(&c.c.reads), names(&c.c.writes)
	C.b_clear(&c.c.writes)
	c.mark(old)
	if rc != 0 {
		return nil, 0, c.fail()
	}
	if s.p != nil {
		n := int(C.sqlite3_column_count(s.p))
		s.vals = make([]C.bval, n)
		for i := range int(C.sqlite3_bind_parameter_count(s.p)) {
			name := C.sqlite3_bind_parameter_name(s.p, C.int(i+1))
			s.me = append(s.me, name != nil && C.GoString(name) == ":me")
		}
		for i := range n {
			s.cols = append(s.cols, C.GoString(C.sqlite3_column_name(s.p, C.int(i))))
		}
	}
	return s, int(tail), nil
}

func (c *Conn) mark(tables []string) {
	for _, t := range tables {
		s := C.CString(t)
		C.b_mark(c.c, s)
		C.free(unsafe.Pointer(s))
	}
}

// Script runs one or more statements with no values.
func (c *Conn) Script(sql string) error {
	for strings.TrimSpace(sql) != "" {
		s, n, err := c.prepare(sql)
		if err != nil {
			return err
		}
		if s.p != nil && c.cache[sql] != s {
			rc := C.sqlite3_step(s.p)
			for rc == C.SQLITE_ROW {
				rc = C.sqlite3_step(s.p)
			}
			if rc != C.SQLITE_DONE {
				err = c.fail()
			}
			C.sqlite3_finalize(s.p)
			if err != nil {
				return err
			}
			c.mark(s.write)
		}
		sql = sql[n:]
	}
	return nil
}

// Row reads the values of one result row.
type Row struct{ s *stmt }

func (r Row) Columns() []string { return r.s.cols }

// Value returns nil, int64, float64, string or []byte.
func (r Row) Value(i int) any {
	v := &r.s.vals[i]
	switch v._type {
	case C.SQLITE_INTEGER:
		return int64(v.i)
	case C.SQLITE_FLOAT:
		return float64(v.f)
	case C.SQLITE_TEXT:
		return C.GoStringN((*C.char)(v.p), v.n)
	case C.SQLITE_BLOB:
		return C.GoBytes(v.p, v.n)
	}
	return nil
}

// Run runs one statement. It calls each for each result row. It returns the
// number of rows that changed and the tables that the statement reads.
func (c *Conn) Run(sql string, args []any, each func(Row) error) (int64, []string, error) {
	s, n, err := c.prepare(sql)
	if err != nil {
		return 0, nil, err
	}
	if s.p == nil || strings.Trim(sql[n:], " \t\r\n;") != "" {
		C.sqlite3_finalize(s.p)
		return 0, nil, fmt.Errorf("sqlite: use one statement at a time")
	}
	if c.cache[sql] == nil {
		if len(c.cache) >= 256 {
			for k, old := range c.cache {
				if !old.busy {
					C.sqlite3_finalize(old.p)
					delete(c.cache, k)
					break
				}
			}
		}
		c.cache[sql] = s
	}
	s.busy = true
	defer func() {
		C.sqlite3_reset(s.p)
		C.sqlite3_clear_bindings(s.p)
		s.busy = false
		if c.cache[sql] != s { // The same SQL ran inside itself.
			C.sqlite3_finalize(s.p)
		}
	}()
	want := 0
	for _, me := range s.me {
		if !me {
			want++
		}
	}
	if want != len(args) {
		return 0, nil, fmt.Errorf("sqlite: the statement needs %d values, not %d", want, len(args))
	}
	if c.Guard != nil {
		if err := c.Guard(s.reads, s.write, want < len(s.me)); err != nil {
			return 0, nil, err
		}
	}
	for i, me := range s.me {
		a := c.Me
		if !me {
			a, args = args[0], args[1:]
		}
		if err := c.bind(s.p, C.int(i+1), a); err != nil {
			return 0, nil, err
		}
	}
	var v *C.bval
	if len(s.vals) > 0 {
		v = &s.vals[0]
	}
	before := C.sqlite3_total_changes64(c.c.db)
	for {
		rc := C.b_row(s.p, v, C.int(len(s.vals)))
		if rc == C.SQLITE_DONE {
			break
		}
		if rc != C.SQLITE_ROW {
			return 0, nil, c.fail()
		}
		if each != nil {
			if err := each(Row{s}); err != nil {
				return 0, nil, err
			}
		}
	}
	changed := int64(C.sqlite3_total_changes64(c.c.db) - before)
	if changed > 0 {
		c.mark(s.write)
	}
	return changed, s.reads, nil
}

func (c *Conn) bind(s *C.sqlite3_stmt, i C.int, a any) error {
	var rc C.int
	switch v := a.(type) {
	case nil:
		rc = C.sqlite3_bind_null(s, i)
	case bool:
		n := 0
		if v {
			n = 1
		}
		rc = C.sqlite3_bind_int64(s, i, C.sqlite3_int64(n))
	case int:
		rc = C.sqlite3_bind_int64(s, i, C.sqlite3_int64(v))
	case int64:
		rc = C.sqlite3_bind_int64(s, i, C.sqlite3_int64(v))
	case float64:
		rc = C.sqlite3_bind_double(s, i, C.double(v))
	case time.Time:
		rc = C.sqlite3_bind_int64(s, i, C.sqlite3_int64(v.UnixMicro()))
	case string:
		rc = C.b_text(s, i, (*C.char)(unsafe.Pointer(unsafe.StringData(v))), C.int(len(v)))
	case []byte:
		rc = C.b_blob(s, i, unsafe.Pointer(unsafe.SliceData(v)), C.int(len(v)))
	default:
		return fmt.Errorf("sqlite: value %d has a type that is not supported: %T", i, a)
	}
	if rc != 0 {
		return c.fail()
	}
	return nil
}

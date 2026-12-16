package bothy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bothy/h"
)

func benchApp(b *testing.B) (*App, *Table[addNote]) {
	a := NewWith(Config{Name: "Bench", DataDir: b.TempDir(), TrustProxy: true})
	b.Cleanup(a.Close)
	t := OpenTable[addNote](a, "rows")
	for i := range 50 {
		t.Add(nil, addNote{Text: fmt.Sprint("row ", i)})
	}
	a.Page("/", "Home", Public, func(c *Ctx) (h.Node, error) {
		return h.Ul(h.Each(t.All(c), func(r Row[addNote]) h.Node { return h.Li(h.Key(r.ID), r.Data.Text) })), nil
	})
	Action(a, "echo", "Return the text.", Public, func(c *Ctx, in addNote) (addNote, error) { return in, nil })
	return a, t
}

func BenchmarkPage50Rows(b *testing.B) {
	a, _ := benchApp(b)
	hd := a.Handler()
	for b.Loop() {
		r := httptest.NewRequest("GET", "http://localhost/", nil)
		w := httptest.NewRecorder()
		if hd.ServeHTTP(w, r); w.Code != 200 {
			b.Fatal(w.Code)
		}
	}
}

func BenchmarkAPICall(b *testing.B) {
	a, _ := benchApp(b)
	a.Log = quiet
	hd := a.Handler()
	i := 0
	for b.Loop() {
		i++
		r := httptest.NewRequest("POST", "http://localhost/api/echo", strings.NewReader(`{"text":"hello","size":3}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Forwarded-For", fmt.Sprintf("10.%d.%d.%d", i>>16&255, i>>8&255, i&255)) // Stay below the limit.
		w := httptest.NewRecorder()
		if hd.ServeHTTP(w, r); w.Code != http.StatusOK {
			b.Fatal(w.Code, w.Body)
		}
	}
}

func BenchmarkTableAdd(b *testing.B) {
	_, t := benchApp(b)
	for b.Loop() {
		t.Add(nil, addNote{Text: "x"})
	}
}

package bothy

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// callerLine finds the first line of the app in the stack, such as
// "trips.go:31". This is the line that the developer wrote. A test file of
// Bothy counts as part of the app. It returns "" if it finds no such line.
func callerLine() string {
	pcs := make([]uintptr, 32)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		f, more := frames.Next()
		inside := strings.HasPrefix(f.Function, "bothy.") && !strings.HasSuffix(f.File, "_test.go")
		if f.File != "" && !inside && !passThrough(f.Function) {
			return shortPath(f.File) + ":" + strconv.Itoa(f.Line)
		}
		if !more {
			return ""
		}
	}
}

// passThrough is true for a package of Go that calls back into the app, such
// as a template that calls form. The line of the app is further down.
func passThrough(function string) bool {
	for _, p := range []string{"runtime.", "reflect.", "sync.", "text/template.", "html/template.", "net/http."} {
		if strings.HasPrefix(function, p) {
			return true
		}
	}
	return false
}

// line is callerLine, or "" while Bothy declares its own parts.
func (a *App) line() string {
	if a.building {
		return ""
	}
	return callerLine()
}

// shortPath makes a path relative to the working folder, if it is inside it.
func shortPath(file string) string {
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, file); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.Base(file)
}

// mistake stops the app because the developer wrote something wrong. The
// message gets the line that the developer wrote: "bothy: trips.go:31: ...".
func mistake(msg string) {
	mistakeAt(callerLine(), msg)
}

// mistakeAt is mistake with a line that Bothy recorded before.
func mistakeAt(line, msg string) {
	if line != "" {
		msg = "bothy: " + line + ": " + strings.TrimPrefix(msg, "bothy: ")
	}
	panic(msg)
}

// declaration is one line in the "files" part of "describe".
type declaration struct {
	at, what string
}

func (a *App) declare(at, what string) {
	a.declared = append(a.declared, declaration{at, what})
}

// byFile groups the declarations by file, in the order of the declarations.
func (a *App) byFile() map[string][]string {
	out := map[string][]string{}
	for _, d := range a.declared {
		file, line := d.at, ""
		if i := strings.LastIndexByte(d.at, ':'); i >= 0 {
			file, line = d.at[:i], d.at[i+1:]
		}
		if file == "" {
			file = "(bothy)"
		} else {
			line += ": "
		}
		out[file] = append(out[file], line+d.what)
	}
	return out
}

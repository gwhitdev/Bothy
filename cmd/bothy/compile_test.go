package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestBothyAcceptsTheCode puts the structs from sentences in a program, with
// a table and an action for each, and runs it with Bothy. Bothy checks each
// declaration when it starts, so a wrong tag stops the program.
func TestBothyAcceptsTheCode(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles SQLite")
	}
	sentences := []string{
		`create view trips with name unique, leaves as date labelled "Leaves on", status as Idea or Booked or Complete, notes as long text optional, paid as yes or no`,
		`create view entries with day as date, work as Office or "On site", place at most 80 characters only when work is "On site", minutes as number from 5 to 1440, rate as decimal from 0.5 to 99.5 owned by each person`,
		`create table kit with item at least 2 characters, grams as number, trip as part of trips, link as url optional, contact as email, pin as secret, shared as link to trips optional`,
		`create section packs with name, fuel as None or Gas, size as "100 g" or "230 g" only when fuel is Gas, stove as yes or no, burner only when stove is yes for admins`,
	}
	var decls, code strings.Builder
	for i, in := range sentences {
		s := mustParse(t, split(in))
		decls.WriteString(structCode(s) + "\n")
		v := fmt.Sprintf("t%d", i)
		if s.Noun == "section" {
			code.WriteString(fmt.Sprintf("\tbothy.Manage[%s](app, %q, %q, %q, %s)\n", s.Type, "/"+s.Name, s.Title, s.Name, s.Policy))
			continue
		}
		code.WriteString(fmt.Sprintf("\t%s := bothy.OpenTable[%s](app, %q)\n", v, s.Type, s.Name))
		code.WriteString(fmt.Sprintf("\tbothy.Action(app, \"add_%s\", \"Add.\", %s, func(c *bothy.Ctx, in %s) (bothy.Row[%s], error) { return %s.Add(c, in) })\n",
			s.Singular, policyOr(s.Policy), s.Type, s.Type, v))
	}
	src := "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\n\t\"bothy\"\n)\n\n" + decls.String() +
		"func main() {\n\tapp := bothy.NewWith(bothy.Config{Name: \"Test\", DataDir: os.Args[1]})\n\tbothy.AddAccounts(app)\n" +
		code.String() + "\tapp.Handler()\n\tfmt.Println(\"ok\")\n}\n"
	dir, err := os.MkdirTemp("testdata", "compile-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "run", "./"+dir, t.TempDir()).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "ok") {
		t.Fatalf("Bothy refused the code: %v\n%s\n%s", err, out, src)
	}
}

func policyOr(p string) string {
	if p == "" {
		return "bothy.SignedIn"
	}
	return p
}

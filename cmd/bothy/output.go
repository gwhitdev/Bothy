package main

import (
	"fmt"
	"go/format"
	"slices"
	"strings"
)

const notWritten = "Nothing is written. This version of bothy writes code for create view, create table, create section, add field and rename field."

// meaning writes what a sentence will do, and puts the Go code in s.Code.
func meaning(s *sentence) string {
	var b strings.Builder
	line := func(k, v string) { fmt.Fprintf(&b, "%-9s%s\n", k, v) }
	switch s.Verb + " " + s.Noun {
	case "create view", "create section", "create table":
		s.Code = structCode(s)
		switch s.Noun {
		case "view":
			one := s.Singular
			line("Table", s.Name)
			line("Who", s.Policy)
			line("Actions", fmt.Sprintf("add_%s, change_%s, remove_%s", one, one, one))
			line("", fmt.Sprintf("remove_%s asks a person first when a program calls it.", one))
			line("Pages", fmt.Sprintf("/%s, /%s/{id}", s.Name, s.Name))
			page := one
			if one == s.Name {
				page = one + "_one" // kit has no plural, and the list has views/kit.html.
			}
			line("Files", fmt.Sprintf("%s.go, views/%s.html, views/%s.html, %s_test.go", s.Name, s.Name, page, s.Name))
		case "section":
			s.Code += fmt.Sprintf("\nbothy.Manage[%s](app, %q, %q, %q, %s)\n", s.Type, "/"+s.Name, s.Title, s.Name, s.Policy)
			line("Table", s.Name)
			line("Who", s.Policy)
			line("Actions", fmt.Sprintf("list_%s, add_%s, change_%s, remove_%s", s.Name, s.Singular, s.Singular, s.Singular))
			line("Pages", fmt.Sprintf("/%s, /%s/{id}", s.Name, s.Name))
		case "table":
			s.Code += fmt.Sprintf("\n%s := bothy.OpenTable[%s](app, %q)\n", s.Name, s.Type, s.Name)
			line("Table", s.Name+". It has no pages or actions.")
		}
		if s.Owned {
			line("Owner", "Each person sees and changes only their own rows.")
		}
	case "create app":
		s.Code = fmt.Sprintf("app := bothy.New(%q)\nbothy.AddAccounts(app)\napp.Menu = []string{}\napp.Run()\n", title(s.Name))
		line("Folder", s.Name+", with main.go")
	case "create accounts":
		s.Code = "bothy.AddAccounts(app)\n"
		line("Adds", "sign-in, passwords, API tokens and the page /people for admins")
	case "create page":
		pol := s.Policy
		if pol == "" {
			pol = "bothy.SignedIn"
			s.Policy = pol
		}
		s.Code = fmt.Sprintf("app.Page(%q, %q, %s, func(c *bothy.Ctx) (h.Node, error) {\n\treturn h.H1(%q), nil\n})\n", s.Name, s.Title, pol, s.Title)
	case "create action":
		if s.Policy == "" {
			s.Policy = "bothy.SignedIn"
		}
		in := camel(s.Name)
		s.Code = fmt.Sprintf("type %s struct {\n\tID string `max:\"40\"`\n}\n\nbothy.Action(app, %q, %q, %s,\n\tfunc(c *bothy.Ctx, in %s) (struct{}, error) {\n\t\treturn struct{}{}, errors.New(\"Not written yet\")\n\t}", in, s.Name, title(s.Name)+".", s.Policy, in)
		if s.AskHuman {
			s.Code += fmt.Sprintf(",\n\tbothy.AskHuman(func(c *bothy.Ctx, in %s) string {\n\t\treturn %q\n\t})", in, title(s.Name)+"?")
		}
		s.Code += ")\n"
		if s.AskHuman {
			line("Asks", "A program must ask a person first, because the name starts with "+strings.SplitN(s.Name, "_", 2)[0]+".")
		}
	case "create job":
		s.Code = fmt.Sprintf("app.Every(%s, %q, func(c *bothy.Ctx) error {\n\treturn nil\n})\n", s.Every, s.Name)
	case "create migration":
		s.Code = fmt.Sprintf("app.Migrate(%q, `\n`)\n", s.Name)
		line("Where", "After the last OpenTable in main.go. Do not change it after it runs.")
	case "add field":
		f := s.Fields[0]
		s.Code = fieldLine(f) + "\n"
		line("Struct", "the struct of the table "+s.Table)
		line("Column", f.Name+". Old rows get an empty value.")
	case "rename field":
		line("Struct", fmt.Sprintf("In the struct of %s, the field %s becomes %s, with the tag was:%q.", s.Table, camel(s.Name), camel(s.NewName), s.Name))
		line("Data", fmt.Sprintf("The column %s becomes %s. The data stays.", s.Name, s.NewName))
	case "remove field":
		line("Struct", fmt.Sprintf("Removes the field %s from the struct of %s.", camel(s.Name), s.Table))
		line("Data", "The column and its data stay in the database.")
	case "remove view", "remove section":
		line("Removes", fmt.Sprintf("the files and the lines in main.go of the %s %s.", s.Noun, s.Name))
		line("Data", "The table and its data stay in the database.")
	case "remove page", "remove action", "remove job":
		line("Removes", fmt.Sprintf("the %s %s.", s.Noun, s.Name))
	case "show app":
		line("Runs", "go run . describe")
	case "check ":
		line("Runs", "go vet ./..., go run . describe, go test ./...")
		line("Checks", "the rules in AGENTS.md")
	}
	var out strings.Builder
	out.WriteString(s.Sentence + "\n\n")
	if s.Code != "" {
		out.WriteString(s.Code + "\n")
	}
	if b.Len() > 0 {
		out.WriteString(b.String() + "\n")
	}
	out.WriteString(notWritten + "\n")
	return out.String()
}

func fieldLine(f *field) string {
	if f.Tag == "" {
		return f.Go + " " + f.GoType
	}
	return f.Go + " " + f.GoType + " `" + f.Tag + "`"
}

func structCode(s *sentence) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package p\n\ntype %s struct {\n", s.Type)
	for _, f := range s.Fields {
		b.WriteString("\t" + fieldLine(f) + "\n")
	}
	b.WriteString("}\n")
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		panic("bothy wrote Go that does not compile: " + err.Error() + "\n" + b.String())
	}
	return strings.TrimPrefix(string(src), "package p\n\n")
}

// help writes the help for a topic: all, types, who or a noun.
func help(topic string) (string, error) {
	var b strings.Builder
	switch topic {
	case "":
		b.WriteString("bothy writes the code of a Bothy app from a sentence.\n\nSentences\n")
		for _, f := range forms {
			fmt.Fprintf(&b, "  %s\n      %s\n", f.Use, f.About)
		}
		b.WriteString("\n\"make\" and \"new\" are the same as \"create\". The words a, an, the, new and all do nothing.\n")
		b.WriteString("Use quotes for a name with a space, such as \"old ideas\".\n\n")
		b.WriteString("More help: bothy help types, bothy help who, bothy help view\n")
		b.WriteString("\nbothy shows a plan first. It writes on yes, or with --yes, then runs go vet and describe.\nIf a check fails, it puts each file back.\n\n")
		b.WriteString("Options\n  --in folder   The folder of the app. The default is the current folder.\n  --yes         Write without a question.\n  --json        Write one JSON object. bothy help --json gives the full grammar.\n")
	case "types", "type", "fields", "field":
		b.WriteString("Fields follow \"with\". Commas or \"and\" separate them: with name, leaves as date and status as Idea or Booked.\n\nTypes, after \"as\"\n")
		for _, t := range types {
			fmt.Fprintf(&b, "  %-28s %-8s %s\n", t.Words, t.Go, t.Tag)
		}
		b.WriteString("\nWords after the type\n")
		for _, m := range modifiers {
			fmt.Fprintf(&b, "  %-28s %s\n", m.Words, m.Tag)
		}
		b.WriteString("\nWithout \"as\", a field is text. Each text field gets a most, so nobody can fill the database.\n")
	case "who", "policy", "policies":
		b.WriteString("Who can use a view, a section, a page or an action\n")
		for _, w := range who {
			fmt.Fprintf(&b, "  %-22s %-22s %s\n", w.Words, w.Policy, w.About)
		}
	default:
		var found []form
		for _, f := range forms {
			if f.Noun == topic || f.Verb == topic {
				found = append(found, f)
			}
		}
		if len(found) == 0 {
			var all []string
			for _, f := range forms {
				if f.Noun != "" && !slices.Contains(all, f.Noun) {
					all = append(all, f.Noun)
				}
			}
			all = append(all, "types", "who")
			return "", &sentenceError{pos: len("help "), n: len(topic),
				msg:  fmt.Sprintf("There is no help for %q.", topic) + meanQ(topic, append(all, verbOrder...)),
				more: "Help is for " + list(all, "and") + "."}
		}
		for _, f := range found {
			fmt.Fprintf(&b, "%s\n    %s\n", f.Use, f.About)
		}
		if c := clauses[topic]; len(c) > 0 {
			fmt.Fprintf(&b, "\nThe clauses of %s %s are %s.\n", article(topic), topic, list(quoteAll(c), "and"))
		}
	}
	return b.String(), nil
}

// grammar is the full grammar for programs.
func grammar() any {
	return map[string]any{
		"verbs":      verbs,
		"fillers":    []string{"a", "an", "the", "new", "all"},
		"nouns":      nouns,
		"clauses":    clauses,
		"sentences":  forms,
		"types":      types,
		"modifiers":  modifiers,
		"who":        who,
		"exit_codes": exitCodes,
	}
}

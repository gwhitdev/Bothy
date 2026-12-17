package main

import (
	"fmt"
	"go/format"
	"slices"
	"strings"
)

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

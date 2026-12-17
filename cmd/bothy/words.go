package main

// This file is the grammar. Help, help --json, the parser and the messages
// for mistakes all read it, so they cannot disagree.

// verbs maps each verb that a person can type to the verb that it means.
var verbs = map[string]string{
	"create": "create", "make": "create", "new": "create",
	"add": "add", "rename": "rename", "remove": "remove",
	"show": "show", "check": "check", "help": "help",
}

var verbOrder = []string{"create", "add", "rename", "remove", "show", "check", "help"}

// fillers are words that make a sentence easy to read. They do nothing.
var fillers = map[string]bool{"a": true, "an": true, "the": true, "new": true, "all": true}

// nouns lists the nouns that each verb accepts.
var nouns = map[string][]string{
	"create": {"app", "accounts", "view", "section", "table", "page", "action", "job", "migration"},
	"add":    {"field"},
	"rename": {"field"},
	"remove": {"field", "view", "section", "page", "action", "job"},
	"show":   {"app"},
}

// clauses lists the clauses that a noun accepts after create, in the order
// that help shows them.
var clauses = map[string][]string{
	"view":      {"with", "for", "owned by each person", "singular"},
	"section":   {"with", "for", "owned by each person", "singular"},
	"table":     {"with", "owned by each person", "singular"},
	"page":      {"called", "for"},
	"action":    {"with", "for"},
	"migration": {"with", "from"},
	"job":       {"every"},
}

// reserved words cannot be the name of a field, because they would end it.
var reserved = map[string]bool{
	"and": true, "or": true, "as": true, "with": true, "for": true, "owned": true,
	"singular": true, "called": true, "every": true, "optional": true, "unique": true,
	"at": true, "from": true, "labelled": true, "labeled": true, "only": true,
}

type form struct {
	Verb  string `json:"verb"`
	Noun  string `json:"noun,omitempty"`
	Use   string `json:"use"`
	About string `json:"about"`
}

// forms are all sentences, in the order of help.
var forms = []form{
	{"create", "app", "bothy create app trips", "A folder with main.go, accounts and an empty menu."},
	{"create", "accounts", "bothy create accounts", "Adds sign-in, passwords, tokens and a page to manage people."},
	{"create", "view", "bothy create view trips with name, leaves as date [for who] [owned by each person] [singular trip]", "A table, its actions, pages written as HTML templates, and tests."},
	{"create", "section", "bothy create section trips with name, leaves as date [for who] [owned by each person]", "A struct and one bothy.Manage. Use it if you will not change the pages."},
	{"create", "table", "bothy create table kit with item, grams as number [owned by each person]", "A struct and OpenTable, without pages or actions."},
	{"create", "page", "bothy create page /about [called About] [for who]", "A page written in Go."},
	{"create", "action", "bothy create action archive_trip [with id, reason as long text] [for who]", "An action with an input struct. A name that starts with remove, delete, pay, send or publish asks a person first."},
	{"create", "job", `bothy create job "old ideas" every hour`, "A function that runs again and again while the app runs."},
	{"create", "migration", `bothy create migration "booked view" with "create view booked as ..." | from booked.sql`, "An SQL script that runs one time for each database. It needs its SQL now, because a script runs one time."},
	{"add", "field", "bothy add field notes as long text to trips", "A new field in a struct, and a new column."},
	{"rename", "field", "bothy rename field name to title in trips", `Renames the field and adds was:"name", so the data stays.`},
	{"remove", "field", "bothy remove field notes from trips", "Removes the field from the struct. The column and its data stay."},
	{"remove", "view", "bothy remove view trips", "Removes the files of a view. The table and its data stay."},
	{"remove", "section", "bothy remove section trips", "Removes a section. The table and its data stay."},
	{"remove", "page", "bothy remove page /about", "Removes a page."},
	{"remove", "action", "bothy remove action archive_trip", "Removes an action."},
	{"remove", "job", `bothy remove job "old ideas"`, "Removes a job."},
	{"show", "app", "bothy show app", "All pages, actions and policies of the app."},
	{"check", "", "bothy check", "go vet, describe, go test, and the rules in AGENTS.md."},
	{"help", "", "bothy help [types|who|a noun]", "This help."},
}

type typeWord struct {
	Words string `json:"words"`
	Go    string `json:"go"`
	Tag   string `json:"tag,omitempty"`
}

// types are the words after "as".
var types = []typeWord{
	{"text", "string", `max:"200"`},
	{"long text", "string", `kind:"long" max:"5000"`},
	{"date", "string", `kind:"date"`},
	{"email", "string", `kind:"email" max:"254"`},
	{"url", "string", `kind:"url" max:"2000"`},
	{"secret", "string", `kind:"secret" max:"200"`},
	{"number", "int", ""},
	{"decimal", "float64", ""},
	{"yes or no", "bool", ""},
	{"Idea or Booked or Complete", "string", `options:"Idea|Booked|Complete"`},
	{"link to trips", "string", `ref:"trips"`},
	{"part of trips", "string", `ref:"trips cascade"`},
}

// typeNames are the first words of the types, for "Did you mean".
var typeNames = []string{"text", "long", "date", "email", "url", "secret", "number", "decimal", "yes", "link", "part"}

var modifiers = []typeWord{
	{"optional", "", `optional:""`},
	{"unique", "", `unique:"nocase" for text, unique:"" for others`},
	{"at most 80 characters", "", `max:"80"`},
	{"at least 3 characters", "", `min:"3"`},
	{"from 1 to 500", "", `min:"1" max:"500"`},
	{`labelled "Leaves on"`, "", `label:"Leaves on"`},
	{"only when status is Booked", "", `show:"status=Booked"`},
}

var modifierNames = []string{"optional", "unique", "at", "from", "labelled", "only"}

type whoWord struct {
	Words  string `json:"words"`
	Policy string `json:"policy"`
	About  string `json:"about"`
}

// who are the words after "for", and the clause for owned rows.
var who = []whoWord{
	{"(nothing)", "bothy.SignedIn", "The default. Only people who are signed in."},
	{"for signed-in people", "bothy.SignedIn", "People who are signed in."},
	{"for admins", `bothy.Role("admin")`, "People with the role admin."},
	{"for role editor", `bothy.Role("editor")`, "People with the role that you name."},
	{"for everyone", "bothy.Public", "All people and programs, also without an account. Not for a view or a section, which ask a person before a remove."},
	{"owned by each person", "bothy.SignedIn", "Each person sees and changes only their own rows."},
}

var whoNames = []string{"signed-in", "admins", "role", "everyone"}

// askWords start the name of an action that must ask a person first.
var askWords = []string{"remove", "delete", "pay", "send", "publish"}

type exitCode struct {
	Code    int    `json:"code"`
	Meaning string `json:"meaning"`
}

var exitCodes = []exitCode{
	{0, "The files are written and the checks pass. Or: the sentence is correct, and nothing is written."},
	{1, "A check failed. If bothy wrote files, each file is back as it was."},
	{2, "The sentence is not correct, a part is missing, or the app cannot take the change. Read the message."},
	{8, "bothy check found lines to review. The other checks pass."},
	{9, "A file changed after bothy read it. Nothing is written."},
}

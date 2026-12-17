package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// sentence is the meaning of what the person typed.
type sentence struct {
	Verb     string   `json:"verb"`
	Noun     string   `json:"noun,omitempty"`
	Name     string   `json:"name,omitempty"`
	Singular string   `json:"singular,omitempty"`
	Type     string   `json:"type,omitempty"`
	Title    string   `json:"title,omitempty"`
	Policy   string   `json:"policy,omitempty"`
	Owned    bool     `json:"owned,omitempty"`
	Fields   []*field `json:"fields,omitempty"`
	Every    string   `json:"every,omitempty"`
	AskHuman bool     `json:"ask_human,omitempty"`
	Table    string   `json:"table,omitempty"`
	NewName  string   `json:"new_name,omitempty"`
	Topic    string   `json:"topic,omitempty"`
	SQL      string   `json:"sql,omitempty"`
	File     string   `json:"file,omitempty"` // An SQL file for a migration.
	Sentence string   `json:"sentence"`

	who        string // The words after "for", as typed.
	nameTok    token  // The name, so an error can point at it.
	whoTok     token  // The word "for".
	singularOK bool   // The person wrote "singular".
	seen       map[string]bool
}

// field is one field of a struct.
type field struct {
	Name   string `json:"name"`
	Go     string `json:"go"`
	GoType string `json:"go_type"`
	Tag    string `json:"tag"`
	Words  string `json:"words"`

	kind     string // text, long, date, email, url, secret, number, decimal, bool, options, ref
	label    string
	options  []string
	min, max string
	maxSet   bool
	optional bool
	unique   bool
	ref      string
	cascade  bool
	showF    token
	showV    []token
	nameTok  token
}

// sentenceError points at the word that is wrong.
type sentenceError struct {
	pos, n int
	msg    string
	more   string
}

func (e *sentenceError) Error() string { return e.msg }

type parser struct {
	line   string
	toks   []token
	i      int
	action bool // The fields are the input of an action, so id is a correct name.
}

func (p *parser) end() bool { return p.i >= len(p.toks) }

func (p *parser) peek() token {
	if p.end() {
		return token{pos: len(p.line) + 1}
	}
	return p.toks[p.i]
}

func (p *parser) next() token {
	t := p.peek()
	p.i++
	return t
}

// isAt tells if the word at i+k is w. A word in quotes is never a keyword.
func (p *parser) isAt(k int, w string) bool {
	i := p.i + k
	return i < len(p.toks) && !p.toks[i].quoted && strings.EqualFold(p.toks[i].text, w)
}

func (p *parser) is(w string) bool { return p.isAt(0, w) }

func (p *parser) fail(t token, msg, more string) error {
	n := len(t.text)
	if t.quoted {
		n += 2
	}
	return &sentenceError{pos: t.pos, n: max(n, 1), msg: msg, more: more}
}

// expect takes the next word, which must be w.
func (p *parser) expect(w, after string) error {
	if !p.is(w) {
		t := p.peek()
		if p.end() {
			return p.fail(t, fmt.Sprintf("Write %q after %q.", w, after), "")
		}
		return p.fail(t, fmt.Sprintf("Write %q after %q, not %q.", w, after, t.text), "")
	}
	p.next()
	return nil
}

func meanQ(w string, list []string) string {
	if n := nearest(w, list); n != "" {
		return fmt.Sprintf(" Did you mean %q?", n)
	}
	return ""
}

func quoteAll(words []string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = strconv.Quote(w)
	}
	return out
}

func parse(line string, toks []token) (*sentence, error) {
	p := &parser{line: line, toks: toks}
	s := &sentence{seen: map[string]bool{}}
	t := p.next()
	v, ok := verbs[strings.ToLower(t.text)]
	if !ok || t.quoted {
		return nil, p.fail(t, fmt.Sprintf("%q is not a verb.", t.text)+meanQ(t.text, verbOrder),
			"The verbs are "+list(verbOrder, "and")+".")
	}
	s.Verb = v
	switch v {
	case "help":
		var rest []string
		for !p.end() {
			rest = append(rest, strings.ToLower(p.next().text))
		}
		s.Topic = strings.Join(rest, " ")
		s.Sentence = s.full()
		return s, nil
	case "check":
		if !p.end() {
			return nil, p.fail(p.peek(), "Write nothing after check.", "Use: bothy check")
		}
		s.Sentence = s.full()
		return s, nil
	}
	p.fillers()
	t = p.next()
	all := nouns[v]
	if t.text == "" {
		return nil, p.fail(t, fmt.Sprintf("What do you want to %s?", v), "Write one of: "+list(all, "or")+".")
	}
	n := strings.ToLower(t.text)
	if t.quoted || !slices.Contains(all, n) {
		msg := fmt.Sprintf("You cannot %s %s %q.", v, article(n), t.text)
		if slices.Contains(nouns["create"], n) {
			msg = fmt.Sprintf("You cannot %s %s %s.", v, article(n), n)
		}
		return nil, p.fail(t, msg+meanQ(n, all), "After "+v+", write "+list(all, "or")+".")
	}
	s.Noun = n
	var err error
	switch v + " " + n {
	case "create app":
		s.Name, err = p.name("app", "trips")
	case "create accounts", "show app":
	case "create view", "create section", "create table":
		if !p.end() && !p.clauseWord() {
			s.nameTok = p.peek()
			s.Name, err = p.name(n, "trips")
		}
		if err == nil {
			err = p.clauses(s)
		}
		if err == nil {
			err = s.finishTable(p)
		}
	case "create page", "remove page":
		err = p.page(s)
		if err == nil && v == "create" {
			err = p.clauses(s)
		}
	case "create action", "remove action":
		if s.Name, err = p.name("action", "archive_trip"); err == nil && v == "create" {
			p.action = true
			err = p.clauses(s)
			for _, w := range askWords {
				s.AskHuman = s.AskHuman || s.Name == w || strings.HasPrefix(s.Name, w+"_")
			}
			if err == nil && s.AskHuman && s.Policy == "bothy.Public" {
				err = p.fail(s.whoTok, fmt.Sprintf("The action %s cannot be for everyone.", s.Name),
					"It asks a person first, because of its name, and only a person who is signed in can approve. Write \"for signed-in people\", or remove \"for everyone\".")
			}
		}
	case "create job", "create migration", "remove job":
		s.Name, err = p.text(n, map[string]string{"job": `"old ideas"`, "migration": `"booked view"`}[n])
		if err == nil && v == "create" {
			err = p.clauses(s)
			if err == nil && n == "job" && s.Every == "" {
				err = p.fail(p.peek(), "A job needs a period.", `Write "every hour", "every day" or "every 15 minutes".`)
			}
			if err == nil && n == "migration" && s.SQL == "" && s.File == "" {
				err = p.fail(p.peek(), "A migration needs its SQL.",
					`Write with "create view ..." or from booked.sql. Bothy runs a migration one time for each database, so SQL that you add after it ran would never run.`)
			}
		}
	case "remove view", "remove section":
		s.Name, err = p.name(n, "trips")
	case "add field":
		err = p.addField(s)
	case "rename field":
		err = p.renameField(s)
	case "remove field":
		if s.Name, err = p.name("field", "notes"); err == nil {
			if err = p.expect("from", s.Name); err == nil {
				s.Table, err = p.name("table", "trips")
			}
		}
	}
	if err == nil && !p.end() {
		t := p.peek()
		err = p.fail(t, fmt.Sprintf("%q is not a part of this sentence.", t.text), "Use: "+use(v, n))
	}
	if err != nil {
		return nil, err
	}
	s.Sentence = s.full()
	return s, nil
}

func use(verb, noun string) string {
	for _, f := range forms {
		if f.Verb == verb && f.Noun == noun {
			return f.Use
		}
	}
	return "bothy help"
}

func (p *parser) fillers() {
	for !p.end() && !p.peek().quoted && fillers[strings.ToLower(p.peek().text)] {
		p.next()
	}
}

// name takes a name of a table, field, action or app.
func (p *parser) name(what, sample string) (string, error) {
	t := p.next()
	if t.text == "" || t.text == "," {
		return "", p.fail(t, fmt.Sprintf("The %s needs a name, such as %s.", what, sample), "")
	}
	n := strings.ToLower(t.text)
	if t.quoted || !nameRule.MatchString(n) {
		return "", p.fail(t, fmt.Sprintf("%q cannot be the name of %s %s.", t.text, article(what), what),
			"A name has small letters, digits and _, and starts with a letter. Use "+strings.ReplaceAll(strings.ToLower(strings.TrimSpace(t.text)), " ", "_")+" or a different name.")
	}
	return n, nil
}

// text takes a name that can have spaces, such as the name of a job.
func (p *parser) text(what, sample string) (string, error) {
	t := p.next()
	if strings.TrimSpace(t.text) == "" || t.text == "," {
		return "", p.fail(t, fmt.Sprintf("The %s needs a name, such as %s.", what, sample), "")
	}
	if strings.ContainsRune(t.text, '`') {
		return "", p.fail(t, "A name cannot have the character `.", "")
	}
	return t.text, nil
}

// publicAsk explains a rule of Bothy: AskHuman needs a person who signs in.
const publicAsk = "It has an action that asks a person first, and only a person who is signed in can approve. Write \"for signed-in people\", or remove \"for everyone\"."

var pathRule = regexp.MustCompile(`^/[a-z0-9_./{}-]*$`)

func (p *parser) page(s *sentence) error {
	t := p.next()
	if t.text == "" {
		return p.fail(t, "The page needs a path, such as /about.", "")
	}
	if t.quoted || !pathRule.MatchString(t.text) {
		return p.fail(t, fmt.Sprintf("%q is not a path.", t.text), "A path starts with / and has small letters, digits and the characters _ . - { }, such as /about.")
	}
	s.Name = t.text
	last := t.text[strings.LastIndexByte(t.text, '/')+1:]
	s.Title = "Home"
	if last != "" && !strings.HasPrefix(last, "{") {
		s.Title = title(strings.ReplaceAll(last, "-", "_"))
	}
	return nil
}

// clauseWord tells if the next word starts a clause.
func (p *parser) clauseWord() bool {
	for _, w := range []string{"with", "for", "owned", "singular", "called", "every", "from"} {
		if p.is(w) {
			return true
		}
	}
	return false
}

func (p *parser) clauses(s *sentence) error {
	allowed := clauses[s.Noun]
	first := func(c string) string { return strings.Fields(c)[0] }
	var firsts []string
	for _, c := range allowed {
		firsts = append(firsts, first(c))
	}
	for !p.end() {
		t := p.peek()
		w := strings.ToLower(t.text)
		if t.quoted || !p.clauseWord() {
			return p.fail(t, fmt.Sprintf("%q is not a clause of %s %s.", t.text, article(s.Noun), s.Noun)+meanQ(w, firsts),
				"The clauses of "+article(s.Noun)+" "+s.Noun+" are "+list(quoteAll(allowed), "and")+".")
		}
		if !slices.Contains(firsts, w) {
			return p.fail(t, fmt.Sprintf("%s %s has no clause %q.", strings.ToUpper(article(s.Noun)[:1])+article(s.Noun)[1:], s.Noun, w),
				"The clauses of "+article(s.Noun)+" "+s.Noun+" are "+list(quoteAll(allowed), "and")+".")
		}
		if s.seen[w] {
			return p.fail(t, fmt.Sprintf("Write the clause %q one time.", w), "")
		}
		s.seen[w] = true
		if w == "for" {
			s.whoTok = t
		}
		p.next()
		var err error
		switch w {
		case "with":
			if s.Noun == "migration" {
				if s.seen["from"] {
					return p.fail(t, `Write "with" or "from", not both.`, "")
				}
				t := p.next()
				if strings.TrimSpace(t.text) == "" {
					err = p.fail(t, `Write the SQL after "with", in quotes.`, `Such as: with "create view booked as select name from trips"`)
				}
				s.SQL = t.text
				break
			}
			err = p.fields(s)
		case "from":
			if s.seen["with"] {
				return p.fail(t, `Write "with" or "from", not both.`, "")
			}
			f := p.next()
			if f.text == "" {
				err = p.fail(f, `Write the name of an SQL file after "from".`, "Such as: from booked.sql")
			}
			s.File = f.text
		case "for":
			err = p.who(s)
		case "owned":
			for _, x := range []string{"by", "each", "person"} {
				if err == nil {
					err = p.expect(x, map[string]string{"by": "owned", "each": "owned by", "person": "owned by each"}[x])
				}
			}
			s.Owned = true
		case "singular":
			s.Singular, err = p.name("singular", "trip")
			s.singularOK = true
		case "called":
			s.Title, err = p.text("page", "About")
		case "every":
			s.Every, err = p.period()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *parser) who(s *sentence) error {
	start := p.i
	t := p.peek()
	switch {
	case p.is("everyone"):
		p.next()
		s.Policy = "bothy.Public"
	case p.is("signed-in"), p.is("signed") && p.isAt(1, "in"):
		if p.is("signed") {
			p.next()
		}
		p.next()
		if p.is("people") || p.is("users") {
			p.next()
		}
		s.Policy = "bothy.SignedIn"
	case p.is("admins"):
		p.next()
		s.Policy = `bothy.Role("admin")`
	case p.is("role"):
		p.next()
		r, err := p.name("role", "editor")
		if err != nil {
			return err
		}
		s.Policy = fmt.Sprintf("bothy.Role(%q)", r)
	default:
		msg := "Who can use it?"
		if t.text != "" {
			msg = fmt.Sprintf("%q is not a group of people.", t.text) + meanQ(t.text, whoNames)
		}
		return p.fail(t, msg, `After "for", write "signed-in people", "admins", "role editor" or "everyone".`)
	}
	s.who = p.words(start, p.i)
	return nil
}

// words gives the tokens from i to j as the person typed them.
func (p *parser) words(i, j int) string {
	var b strings.Builder
	for k := i; k < j; k++ {
		t := p.toks[k]
		if b.Len() > 0 && t.text != "," {
			b.WriteByte(' ')
		}
		if t.quoted {
			b.WriteString(quote(t.text))
		} else {
			b.WriteString(t.text)
		}
	}
	return b.String()
}

var units = map[string]string{"minute": "time.Minute", "hour": "time.Hour", "day": "24 * time.Hour", "week": "7 * 24 * time.Hour"}

func (p *parser) period() (string, error) {
	t := p.next()
	more := `Write "every hour", "every day" or "every 15 minutes".`
	n := 1
	if v, err := strconv.Atoi(t.text); err == nil {
		if v < 1 {
			return "", p.fail(t, "The period must be 1 or more.", more)
		}
		n = v
		t = p.next()
	}
	w := strings.ToLower(t.text)
	if n > 1 {
		w = strings.TrimSuffix(w, "s")
	}
	u, ok := units[w]
	if !ok || t.quoted {
		msg := "The period is missing."
		if t.text != "" {
			msg = fmt.Sprintf("%q is not a period.", t.text) + meanQ(w, []string{"minute", "minutes", "hour", "hours", "day", "days", "week", "weeks"})
		}
		return "", p.fail(t, msg, more)
	}
	if n == 1 {
		return u, nil
	}
	return fmt.Sprintf("%d * %s", n, u), nil
}

// fields reads a list of fields: name, leaves as date and status as A or B.
func (p *parser) fields(s *sentence) error {
	for {
		f, err := p.field()
		if err != nil {
			return err
		}
		for _, g := range s.Fields {
			if g.Name == f.Name {
				return p.fail(p.toks[p.i-1], fmt.Sprintf("The field %s is in the list two times.", f.Name), "")
			}
		}
		s.Fields = append(s.Fields, f)
		if p.is(",") || p.is("and") {
			p.next()
			if p.is("and") {
				p.next() // "name, leaves, and status"
			}
			continue
		}
		if p.end() || p.clauseWord() {
			break
		}
		t := p.peek()
		w := strings.ToLower(t.text)
		more := `After a field, write "as", "optional", "unique", "at most", "from", "labelled", "only when", a comma, or the next clause.`
		if slices.Contains(typeNames, w) && f.kind == "text" && !strings.Contains(f.Words, " as ") {
			return p.fail(t, fmt.Sprintf("Write %q before the type.", "as"), "Such as: "+f.Name+" as "+w+".")
		}
		return p.fail(t, fmt.Sprintf("%q is not a word for a field.", t.text)+meanQ(w, append(append([]string{"as"}, modifierNames...), "with", "for", "owned", "singular")), more)
	}
	return p.showRules(s.Fields)
}

// showRules checks "only when status is Booked" after all fields are known.
func (p *parser) showRules(fields []*field) error {
	for _, f := range fields {
		if f.showF.text == "" {
			continue
		}
		name := strings.ToLower(f.showF.text)
		i := slices.IndexFunc(fields, func(g *field) bool { return g.Name == name })
		if i < 0 {
			return p.fail(f.showF, fmt.Sprintf("There is no field %q in the list.", f.showF.text), "")
		}
		g := fields[i]
		if g == f {
			return p.fail(f.showF, "A field cannot depend on itself.", "")
		}
		var vals []string
		for _, v := range f.showV {
			if g.kind == "options" && !slices.Contains(g.options, v.text) {
				return p.fail(v, fmt.Sprintf("%q is not an option of %s.", v.text, g.Name)+meanQ(v.text, g.options),
					"The options are "+list(g.options, "and")+".")
			}
			if g.kind == "bool" && v.text != "true" && v.text != "false" {
				vals = append(vals, map[bool]string{true: "true", false: "false"}[strings.EqualFold(v.text, "yes")])
				continue
			}
			vals = append(vals, v.text)
		}
		f.Tag = addTag(f.Tag, "show", g.Name+"="+strings.Join(vals, "|"))
	}
	return nil
}

func addTag(tag, key, val string) string {
	part := key + ":" + strconv.Quote(val)
	// show goes after max, before optional. Keep the order of tagOrder.
	keys := strings.Fields(tag)
	pos := len(keys)
	for i, k := range keys {
		if slices.Index(tagOrder, strings.SplitN(k, ":", 2)[0]) > slices.Index(tagOrder, key) {
			pos = i
			break
		}
	}
	return strings.Join(slices.Insert(keys, pos, part), " ")
}

var tagOrder = []string{"owner", "kind", "label", "options", "min", "max", "show", "optional", "unique", "ref", "private"}

func (p *parser) field() (*field, error) {
	start := p.i
	t := p.next()
	if t.text == "" || t.text == "," {
		return nil, p.fail(t, "A field name is missing.", "Such as: with name, leaves as date.")
	}
	n := strings.ToLower(t.text)
	switch {
	case t.quoted || !nameRule.MatchString(n):
		return nil, p.fail(t, fmt.Sprintf("%q cannot be the name of a field.", t.text),
			"A name has small letters, digits and _, and starts with a letter.")
	case reserved[n]:
		return nil, p.fail(t, fmt.Sprintf("%q is a word of the sentence, so it cannot be the name of a field.", t.text), "")
	case n == "id" && p.action:
	case n == "id" || n == "created" || n == "rowid":
		return nil, p.fail(t, fmt.Sprintf("Bothy makes the column %s itself.", n), "Use a different name.")
	}
	f := &field{Name: n, Go: camel(n), kind: "text", nameTok: t}
	if n == "id" {
		f.Go = "ID" // Go style. Bothy reads ID as the column id.
		f.max, f.maxSet = "40", true
	}
	if back := snake(f.Go); back != n {
		return nil, p.fail(t, fmt.Sprintf("Bothy would read the Go name %s as the column %s, not %s.", f.Go, back, n),
			"Give each part between _ two letters or more.")
	}
	if p.is("as") {
		p.next()
		if err := p.fieldType(f); err != nil {
			return nil, err
		}
	}
	for {
		var err error
		switch {
		case p.is("optional"):
			err = p.flag(f, "optional", &f.optional)
		case p.is("unique"):
			err = p.flag(f, "unique", &f.unique)
		case p.is("at"):
			err = p.bound(f)
		case p.is("from"):
			err = p.between(f)
		case p.is("labelled"), p.is("labeled"):
			p.next()
			l := p.next()
			if l.text == "" || l.text == "," {
				return nil, p.fail(l, "The label is missing.", `Such as: labelled "Leaves on".`)
			}
			if strings.ContainsRune(l.text, '`') {
				return nil, p.fail(l, "A label cannot have the character `.", "")
			}
			f.label = l.text
		case p.is("only"):
			err = p.only(f)
		default:
			f.Words = p.words(start, p.i)
			f.build()
			return f, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func (p *parser) fieldType(f *field) error {
	t := p.peek()
	w := strings.ToLower(t.text)
	more := `The types are "text", "long text", "date", "email", "url", "secret", "number", "decimal", "yes or no", "link to trips", "part of trips", or options such as "Idea or Booked".`
	switch {
	case t.text == "" || t.text == ",":
		return p.fail(t, `The type is missing after "as".`, more)
	case p.is("long") && p.isAt(1, "text"):
		p.i += 2
		f.kind = "long"
	case !t.quoted && slices.Contains([]string{"text", "date", "email", "url", "secret", "number", "decimal"}, w) && !p.isAt(1, "or"):
		p.next()
		f.kind = w
	case p.is("yes") && p.isAt(1, "or") && p.isAt(2, "no") && !p.isAt(3, "or"):
		p.i += 3
		f.kind = "bool"
	case p.is("link") && p.isAt(1, "to"), p.is("part") && p.isAt(1, "of"):
		f.cascade = p.is("part")
		p.i += 2
		r, err := p.name("table", "trips")
		if err != nil {
			return err
		}
		f.kind, f.ref = "ref", r
	case p.isAt(1, "or"):
		f.kind = "options"
		for {
			v := p.next()
			switch {
			case v.text == "" || v.text == "," || (!v.quoted && (v.text == "or" || v.text == "and")):
				return p.fail(v, `An option is missing after "or".`, "")
			case strings.ContainsAny(v.text, "|`\""):
				return p.fail(v, "An option cannot have the characters | ` or \".", "")
			case slices.Contains(f.options, v.text):
				return p.fail(v, fmt.Sprintf("The option %q is in the list two times.", v.text), "")
			}
			f.options = append(f.options, v.text)
			if !p.is("or") {
				return nil
			}
			p.next()
		}
	default:
		return p.fail(t, fmt.Sprintf("%q is not a type.", t.text)+meanQ(w, typeNames), more)
	}
	return nil
}

func (p *parser) flag(f *field, word string, b *bool) error {
	t := p.next()
	switch {
	case f.kind == "bool":
		return p.fail(t, fmt.Sprintf("A yes or no field cannot be %s.", word), "A yes or no field is always optional.")
	case *b:
		return p.fail(t, fmt.Sprintf("Write %q one time.", word), "")
	}
	*b = true
	return nil
}

func (f *field) numeric() bool { return f.kind == "number" || f.kind == "decimal" }

func (f *field) counted() bool {
	return slices.Contains([]string{"text", "long", "email", "url", "secret"}, f.kind)
}

// number takes a number for a limit, and an optional "characters".
func (p *parser) number(f *field) (string, error) {
	t := p.next()
	ok := false
	if f.kind == "decimal" {
		_, err := strconv.ParseFloat(t.text, 64)
		ok = err == nil
	} else {
		v, err := strconv.Atoi(t.text)
		ok = err == nil && (v >= 0 || f.numeric())
	}
	if !ok || t.quoted {
		return "", p.fail(t, fmt.Sprintf("%q is not a number.", t.text), "")
	}
	if p.is("characters") || p.is("character") {
		c := p.next()
		if f.numeric() {
			return "", p.fail(c, "A number has no characters.", fmt.Sprintf("Write: from 1 to %s.", t.text))
		}
	}
	return t.text, nil
}

func (p *parser) limitOK(t token, f *field) error {
	if f.counted() || f.numeric() {
		return nil
	}
	what := map[string]string{"date": "a date", "bool": "a yes or no field", "options": "a field with options", "ref": "a link"}[f.kind]
	return p.fail(t, fmt.Sprintf("%s has no limits.", strings.ToUpper(what[:1])+what[1:]), "")
}

func (p *parser) bound(f *field) error {
	at := p.next()
	if err := p.limitOK(at, f); err != nil {
		return err
	}
	w := p.next()
	most := strings.EqualFold(w.text, "most")
	if !most && !strings.EqualFold(w.text, "least") {
		return p.fail(w, `Write "at most" or "at least".`, "")
	}
	v, err := p.number(f)
	if err != nil {
		return err
	}
	if most {
		f.max, f.maxSet = v, true
	} else {
		f.min = v
	}
	return p.order(at, f)
}

func (p *parser) between(f *field) error {
	from := p.next()
	if err := p.limitOK(from, f); err != nil {
		return err
	}
	lo, err := p.number(f)
	if err != nil {
		return err
	}
	if err := p.expect("to", lo); err != nil {
		return err
	}
	hi, err := p.number(f)
	if err != nil {
		return err
	}
	f.min, f.max, f.maxSet = lo, hi, true
	return p.order(from, f)
}

// order checks that min is not more than max, also the max by default.
func (p *parser) order(t token, f *field) error {
	lo, err1 := strconv.ParseFloat(f.min, 64)
	hi, err2 := strconv.ParseFloat(f.max, 64)
	if !f.maxSet && f.counted() {
		hi, err2 = float64(defaultMax[f.kind]), nil
	}
	if err1 == nil && err2 == nil && lo > hi {
		if !f.maxSet {
			return p.fail(t, fmt.Sprintf("The least is more than %v, the most by default.", hi), fmt.Sprintf("Write: from %s to a larger number.", f.min))
		}
		return p.fail(t, "The least is more than the most.", "")
	}
	return nil
}

func (p *parser) only(f *field) error {
	p.next()
	if err := p.expect("when", "only"); err != nil {
		return err
	}
	f.showF = p.next()
	if f.showF.text == "" || f.showF.quoted {
		return p.fail(f.showF, `Write a field after "only when".`, "Such as: only when status is Booked.")
	}
	if err := p.expect("is", f.showF.text); err != nil {
		return err
	}
	for {
		v := p.next()
		if v.text == "" || v.text == "," {
			return p.fail(v, `A value is missing after "is".`, "")
		}
		f.showV = append(f.showV, v)
		if !p.is("or") {
			return nil
		}
		p.next()
	}
}

var defaultMax = map[string]int{"text": 200, "long": 5000, "email": 254, "url": 2000, "secret": 200}

// build makes the Go type and the tag.
func (f *field) build() {
	f.GoType = map[string]string{"number": "int", "decimal": "float64", "bool": "bool"}[f.kind]
	if f.GoType == "" {
		f.GoType = "string"
	}
	var parts []string
	add := func(k, v string) { parts = append(parts, k+":"+strconv.Quote(v)) }
	if slices.Contains([]string{"long", "date", "email", "url", "secret"}, f.kind) {
		add("kind", f.kind)
	}
	if f.label != "" {
		add("label", f.label)
	}
	if f.kind == "options" {
		add("options", strings.Join(f.options, "|"))
	}
	if f.min != "" {
		add("min", f.min)
	}
	if f.max == "" && f.counted() {
		f.max = strconv.Itoa(defaultMax[f.kind])
	}
	if f.max != "" {
		add("max", f.max)
	}
	if f.optional {
		add("optional", "")
	}
	if f.unique {
		if f.counted() {
			add("unique", "nocase")
		} else {
			add("unique", "")
		}
	}
	if f.ref != "" {
		r := f.ref
		if f.cascade {
			r += " cascade"
		}
		add("ref", r)
	}
	f.Tag = strings.Join(parts, " ")
}

func (s *sentence) finishTable(p *parser) error {
	if s.Name == "" {
		return nil // main asks for it, or says what is missing.
	}
	if !s.singularOK {
		s.Singular = singular(s.Name)
	}
	s.Type = camel(s.Singular)
	if back := snake(s.Type); back != s.Singular {
		return p.fail(s.nameTok, fmt.Sprintf("Bothy would read the type %s as %s, not %s.", s.Type, back, s.Singular), "Give each part between _ two letters or more.")
	}
	s.Title = title(s.Name)
	if s.Noun != "table" && s.Policy == "" {
		s.Policy = "bothy.SignedIn"
	}
	if s.Policy == "bothy.Public" && s.Noun != "table" {
		return p.fail(s.whoTok, fmt.Sprintf("%s %s cannot be for everyone.", strings.ToUpper(article(s.Noun)[:1])+article(s.Noun)[1:], s.Noun), publicAsk)
	}
	if s.Owned {
		for _, f := range s.Fields {
			if f.Name == "person" {
				return p.fail(f.nameTok, "The field person is the owner of each row. Give your field a different name.", "")
			}
		}
		owner := &field{Name: "person", Go: "Person", GoType: "string", Tag: `owner:"" ref:"accounts cascade" private:""`, kind: "owner"}
		s.Fields = append([]*field{owner}, s.Fields...)
	}
	return nil
}

func (p *parser) addField(s *sentence) error {
	f, err := p.field()
	if err != nil {
		return err
	}
	if f.showF.text != "" {
		return p.fail(f.showF, `"only when" needs the other fields, so it works only in "create".`, "Add the field, then edit its tag show.")
	}
	s.Fields = []*field{f}
	s.Name = f.Name
	if err := p.expect("to", f.Words); err != nil {
		return err
	}
	s.Table, err = p.name("table", "trips")
	return err
}

func (p *parser) renameField(s *sentence) error {
	var err error
	if s.Name, err = p.name("field", "name"); err != nil {
		return err
	}
	if err = p.expect("to", s.Name); err != nil {
		return err
	}
	if s.NewName, err = p.name("field", "title"); err != nil {
		return err
	}
	if s.NewName == s.Name {
		return p.fail(p.toks[p.i-1], "The new name is the same as the old name.", "")
	}
	if err = p.expect("in", s.NewName); err != nil {
		return err
	}
	s.Table, err = p.name("table", "trips")
	return err
}

// missing lists the parts that a sentence needs and does not have.
func (s *sentence) missing() []string {
	if s.Verb != "create" || (s.Noun != "view" && s.Noun != "section" && s.Noun != "table") {
		return nil
	}
	var m []string
	if s.Name == "" {
		m = append(m, "a name")
	}
	n := 0
	for _, f := range s.Fields {
		if f.kind != "owner" {
			n++
		}
	}
	if n == 0 {
		m = append(m, "fields")
	}
	return m
}

// full writes the sentence in its full form, without fillers.
func (s *sentence) full() string {
	w := []string{"bothy", s.Verb}
	if s.Noun != "" {
		w = append(w, s.Noun)
	}
	switch s.Verb + " " + s.Noun {
	case "help ":
		if s.Topic != "" {
			w = append(w, s.Topic)
		}
	case "create job", "create migration", "remove job":
		w = append(w, quoteIf(s.Name))
		if s.SQL != "" {
			w = append(w, "with", quote(s.SQL))
		}
		if s.File != "" {
			w = append(w, "from", quoteIf(s.File))
		}
	case "add field":
		w = append(w, s.Fields[0].Words, "to", s.Table)
	case "rename field":
		w = append(w, s.Name, "to", s.NewName, "in", s.Table)
	case "remove field":
		w = append(w, s.Name, "from", s.Table)
	default:
		if s.Name != "" {
			w = append(w, s.Name)
		}
	}
	if s.singularOK {
		w = append(w, "singular", s.Singular)
	}
	var fs []string
	for _, f := range s.Fields {
		if f.kind != "owner" && s.Verb == "create" {
			fs = append(fs, f.Words)
		}
	}
	if len(fs) > 0 {
		w = append(w, "with", strings.Join(fs, ", "))
	}
	if s.Noun == "page" && s.Title != "" {
		w = append(w, "called", quoteIf(s.Title))
	}
	if s.who != "" {
		w = append(w, "for", s.who)
	}
	if s.Owned {
		w = append(w, "owned by each person")
	}
	if s.Noun == "job" && s.Verb == "create" {
		w = append(w, "every", everyWords(s.Every))
	}
	return strings.Join(w, " ")
}

func quoteIf(s string) string {
	if strings.ContainsAny(s, " \t") {
		return quote(s)
	}
	return s
}

func everyWords(expr string) string {
	for w, u := range units {
		if expr == u {
			return w
		}
	}
	for w, u := range units {
		if n, ok := strings.CutSuffix(expr, " * "+u); ok && !strings.Contains(n, "*") {
			return n + " " + w + "s"
		}
	}
	return expr
}

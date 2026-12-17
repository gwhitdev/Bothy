package main

import (
	"regexp"
	"strings"
	"unicode"
)

// A name of a table, field or action, as Bothy accepts it.
var nameRule = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

var irregular = map[string]string{
	"people": "person", "children": "child", "men": "man", "women": "woman",
	"geese": "goose", "mice": "mouse", "statuses": "status", "buses": "bus", "bonuses": "bonus", "campuses": "campus", "data": "data", "news": "news", "series": "series",
}

// singular makes the singular of a plural name with simple rules. The plan
// shows the result, and the clause "singular" corrects it.
func singular(name string) string {
	head, last := "", name
	if i := strings.LastIndexByte(name, '_'); i >= 0 {
		head, last = name[:i+1], name[i+1:]
	}
	if s, ok := irregular[last]; ok {
		return head + s
	}
	switch {
	case strings.HasSuffix(last, "ies") && len(last) > 3:
		last = last[:len(last)-3] + "y"
	case strings.HasSuffix(last, "sses"), strings.HasSuffix(last, "xes"),
		strings.HasSuffix(last, "ches"), strings.HasSuffix(last, "shes"), strings.HasSuffix(last, "zes"):
		last = last[:len(last)-2]
	case strings.HasSuffix(last, "ss"), strings.HasSuffix(last, "us"), strings.HasSuffix(last, "is"):
	case strings.HasSuffix(last, "s") && len(last) > 1:
		last = last[:len(last)-1]
	}
	return head + last
}

// camel makes the Go name: leaves_on becomes LeavesOn.
func camel(name string) string {
	var b strings.Builder
	for _, p := range strings.Split(name, "_") {
		if p != "" {
			b.WriteString(strings.ToUpper(p[:1]) + p[1:])
		}
	}
	return b.String()
}

// snake is the same function as in Bothy. It finds the column of a Go field.
func snake(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if unicode.IsUpper(r) && i > 0 && (!unicode.IsUpper(rs[i-1]) || i+1 < len(rs) && unicode.IsLower(rs[i+1])) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// title makes a title for a page: old_trips becomes "Old trips".
func title(name string) string {
	s := strings.ReplaceAll(name, "_", " ")
	return strings.ToUpper(s[:1]) + s[1:]
}

// article gives "a" or "an" for a word.
func article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}

// nearest gives the word in list that is nearest to w, if it is near enough
// to be a spelling mistake.
func nearest(w string, list []string) string {
	w = strings.ToLower(w)
	best, bestD := "", len(w)/3+2
	for _, x := range list {
		if d := distance(w, x); d < bestD {
			best, bestD = x, d
		}
	}
	return best
}

func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// list joins words as English does: "a, b or c".
func list(words []string, last string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " " + last + " " + words[len(words)-1]
}

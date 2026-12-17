package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"bothy"
)

// TestKits tests the view kits through its API and its pages. bothy wrote the
// first version. Add your own rules, at the limit and one step after it.
func TestKits(t *testing.T) {
	app := bothy.NewWith(bothy.Config{Name: "Test", DataDir: t.TempDir()})
	defer app.Close()
	accounts := bothy.AddAccounts(app)
	tripsTable := bothy.OpenTable[Trip](app, "trips")
	kits := addKits(app)
	app.Templates(os.DirFS("."), "views")

	ann := kitsPerson(t, accounts, "ann", false)
	bob := kitsPerson(t, accounts, "bob", false)
	app.Tokens = func(token string) (bothy.User, bool) {
		switch token {
		case "ann":
			return bothy.User{ID: ann}, true
		case "bob":
			return bothy.User{ID: bob}, true
		}
		return bothy.User{}, false
	}
	server := httptest.NewServer(app.Handler())
	defer server.Close()
	parentRowTrips, err := tripsTable.Add(nil, Trip{})
	if err != nil {
		t.Fatal(err)
	}
	parentTrips := parentRowTrips.ID

	add := map[string]any{"name": "First", "notes": "Some text", "trip": parentTrips}
	if code, res := kitsCall(t, server.URL, "", "add_kit", add); code != 401 {
		t.Errorf("a program without a token: %d %v, want 401", code, res)
	}
	code, res := kitsCall(t, server.URL, "ann", "add_kit", add)
	if code != 200 {
		t.Fatalf("add_kit: %d %v", code, res)
	}
	id, _ := res["id"].(string)

	change := map[string]any{"id": id, "name": "Second", "notes": "Other text", "trip": parentTrips}
	if code, res := kitsCall(t, server.URL, "bob", "change_kit", change); code == 200 {
		t.Errorf("bob changed the kit of ann: %v", res)
	}
	if code, res := kitsCall(t, server.URL, "ann", "change_kit", change); code != 200 {
		t.Fatalf("change_kit: %d %v", code, res)
	}
	r, _ := kits.Get(nil, id)
	kitsSaved(t, "name", r.Data.Name, change["name"])
	kitsSaved(t, "notes", r.Data.Notes, change["notes"])
	kitsSaved(t, "trip", r.Data.Trip, change["trip"])

	// A program must ask a person before it removes a kit. Nothing changes until then.
	if code, res := kitsCall(t, server.URL, "ann", "remove_kit", map[string]any{"id": id}); code != 202 {
		t.Errorf("remove_kit: %d %v, want 202", code, res)
	}
	if kits.Count(nil, "id = ?", id) != 1 {
		t.Error("the kit went before a person approved")
	}

	// The pages, as a person who signs in sees them.
	client := kitsSignIn(t, server.URL, "ann")
	for _, path := range []string{"/kits", "/kits/" + id} {
		res, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		page, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Errorf("%s: status %d. The log above has the reason.", path, res.StatusCode)
		}
		if !strings.Contains(string(page), html.EscapeString(change["name"].(string))) {
			t.Errorf("%s does not show the kit", path)
		}
	}
}

// kitsSaved checks that a field has the value that the change sent.
func kitsSaved(t *testing.T, field string, got, want any) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("change_kit did not save %s: %v, want %v", field, got, want)
	}
}

// kitsCall calls an action through the JSON API, as a program does.
func kitsCall(t *testing.T, base, token, action string, in map[string]any) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(in)
	req, _ := http.NewRequest("POST", base+"/api/"+action, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	if r, ok := out["result"].(map[string]any); ok {
		return res.StatusCode, r
	}
	return res.StatusCode, out
}

// kitsPerson makes an account with the password "password-for-tests", and gives its ID.
func kitsPerson(t *testing.T, accounts *bothy.Accounts, name string, admin bool) string {
	t.Helper()
	r, err := accounts.People.Add(nil, bothy.Account{Name: name, Admin: admin, Password: bothy.HashPassword("password-for-tests"), Session: name})
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

var kitsHidden = regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)"`)

// kitsSignIn signs in with the form of the app, as a person does, and gives a
// client with the session.
func kitsSignIn(t *testing.T, base, name string) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	res, err := client.Get(base + "/sign-in")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	form := url.Values{"name": {name}, "password": {"password-for-tests"}}
	for _, m := range kitsHidden.FindAllStringSubmatch(string(page), -1) {
		form.Set(html.UnescapeString(m[1]), html.UnescapeString(m[2]))
	}
	req, _ := http.NewRequest("POST", base+"/do/sign_in", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", base)
	if res, err = client.Do(req); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if u, _ := url.Parse(base); len(jar.Cookies(u)) == 0 {
		t.Fatalf("%s cannot sign in: %d", name, res.StatusCode)
	}
	return client
}

package bothy

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// renderForm runs Form as a page does, and returns the panic, if any.
func renderForm(a *App, x AnyAction) (got any) {
	c := a.newCtx(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	defer func() { got = recover() }()
	c.Form(x)
	return nil
}

func TestFormHandles(t *testing.T) {
	a := newApp(t, t.TempDir())
	defer a.Close()
	other := newApp(t, t.TempDir())
	defer other.Close()
	nop := func(*Ctx, struct{}) (int, error) { return 0, nil }

	add := Action(a, "add", "Add.", Public, nop)
	if add.Name() != "add" {
		t.Errorf("name: %q", add.Name())
	}
	machine := Action(a, "sync", "Sync.", Public, nop, MachinesOnly())
	foreign := Action(other, "add", "Add.", Public, nop)
	var unset *Act[struct{}, int]

	if v := renderForm(a, add); v != nil {
		t.Errorf("a correct handle: %v", v)
	}
	for name, c := range map[string]struct {
		x    AnyAction
		want string
	}{
		"nil handle":    {unset, "the handle of the action for this form is nil"},
		"nil interface": {nil, "the handle of the action for this form is nil"},
		"machines only": {machine, "no form for action sync, because it has MachinesOnly"},
		"other app":     {foreign, "the action add is from a different App"},
	} {
		v := renderForm(a, c.x)
		s, _ := v.(string)
		if !strings.Contains(s, c.want) || !strings.Contains(s, "action_test.go:") {
			t.Errorf("%s: %v", name, v)
		}
	}
}

package bothy

import (
	"crypto/rand"
	"reflect"
	"sync"
	"time"

	"bothy/h"
)

const (
	approvalsPath = "/_bothy/approvals"
	approvalLife  = time.Hour
	maxWaiting    = 50
)

// Pending is the reply to a program when a person must decide first.
type Pending struct {
	ApprovalID string `json:"approval_id"`
	Status     string `json:"status"` // waiting, running, done, failed or refused
	Message    string `json:"message,omitempty"`
	Result     any    `json:"result,omitempty"`
}

type approval struct {
	Pending
	user string
	act  *action
	in   reflect.Value
	made time.Time
}

// approvals keeps requests in memory. A restart cancels them.
type approvals struct {
	mu  sync.Mutex
	all map[string]*approval
}

func newApprovals() *approvals      { return &approvals{all: map[string]*approval{}} }
func approvalTopic(u string) string { return "approvals:" + u }

func (s *approvals) clean() { // Call with the lock.
	for id, p := range s.all {
		if time.Since(p.made) > approvalLife {
			delete(s.all, id)
		}
	}
}

func (s *approvals) list(user string) []approval {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clean()
	var out []approval
	for _, p := range s.all {
		if p.user == user && p.Status == "waiting" {
			out = append(out, *p)
		}
	}
	sortBy(out, func(x, y approval) bool { return x.made.Before(y.made) })
	return out
}

func (s *approvals) waiting(user string) int { return len(s.list(user)) }

// take moves a request from "waiting" to a new status. It works one time only,
// so two clicks cannot run the action two times.
func (s *approvals) take(user, id, status string) (approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clean()
	p := s.all[id]
	if p == nil || p.user != user || p.Status != "waiting" {
		return approval{}, Fail(404, "This request does not wait for a decision.")
	}
	p.Status = status
	p.Message = ""
	return *p, nil
}

func (a *App) ask(c *Ctx, x *action, in reflect.Value) (any, error) {
	s := a.approvals
	if s.waiting(c.User.ID) >= maxWaiting {
		return nil, Fail(429, "Too many requests wait for a decision.")
	}
	p := &approval{Pending: Pending{ApprovalID: rand.Text(), Status: "waiting", Message: "A person must approve this call in the app. Use check_approval to read the result."},
		user: c.User.ID, act: x, in: in, made: time.Now()}
	s.mu.Lock()
	s.all[p.ApprovalID] = p
	out := p.Pending
	s.mu.Unlock()
	a.broker.publish(approvalTopic(c.User.ID))
	return out, nil
}

type approvalID struct {
	ID string `name:"approval_id" max:"64"`
}
type none struct{}

func (a *App) addApprovals() {
	s := a.approvals
	Action(a, "check_approval", "Read the status and the result of a call that a person must approve.", SignedIn,
		func(c *Ctx, in approvalID) (Pending, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.clean()
			p := s.all[in.ID]
			if p == nil || p.user != c.User.ID {
				return Pending{}, Fail(404, "This approval does not exist, or it is too old.")
			}
			return p.Pending, nil
		}, MachinesOnly(), ReadOnly())

	approve := Action(a, "approve_request", "Approve a request from a program.", SignedIn, func(c *Ctx, in approvalID) (none, error) {
		p, err := s.take(c.User.ID, in.ID, "running")
		if err != nil {
			return none{}, err
		}
		defer a.broker.publish(approvalTopic(c.User.ID))
		status, msg := "failed", "The action stopped before its end."
		var out any
		defer func() { // Also runs if the action panics.
			s.mu.Lock()
			defer s.mu.Unlock()
			if q := s.all[in.ID]; q != nil {
				q.Status, q.Message, q.Result = status, msg, out
			}
		}()
		// The policy is checked again, because the rights can be different now.
		if err = p.act.allowed(c); err == nil {
			var res any
			if res, err = a.call(c, p.act, p.in.Interface()); err == nil {
				c.goTo = "" // Stay on this page. More requests can wait.
				status, msg, out = "done", "", res
				return none{}, nil
			}
		}
		prob := a.problem(c.r, err)
		msg = prob.Message
		return none{}, Fail(prob.Status, prob.Message)
	}, HumansOnly())

	refuse := Action(a, "refuse_request", "Refuse a request from a program.", SignedIn, func(c *Ctx, in approvalID) (none, error) {
		_, err := s.take(c.User.ID, in.ID, "refused")
		a.broker.publish(approvalTopic(c.User.ID))
		return none{}, err
	}, HumansOnly())

	a.page(approvalsPath, "Requests", SignedIn, func(c *Ctx) (h.Node, error) {
		c.watch(approvalTopic(c.User.ID))
		list := s.list(c.User.ID)
		return h.Group(h.H1("Requests from programs"),
			h.If(len(list) == 0, h.P(h.Class("quiet"), "No requests wait for a decision.")),
			h.Each(list, func(p approval) h.Node {
				var rows []h.Node
				for _, f := range p.act.fields {
					val := show(p.in.FieldByIndex(f.index).Interface())
					if f.Kind == "secret" {
						val = "(secret)"
					}
					rows = append(rows, h.Dt(f.Label), h.Dd(val))
				}
				return h.Article(h.Class("card"), h.Key(p.ApprovalID), h.H2(p.act.title()), h.P(p.act.explain(c, p.in.Interface())),
					h.Details(h.Summary("Exact input"),
						h.Dl(rows)), h.P(h.Class("quiet"), "Sent at "+p.made.Format("15:04:05")),
					h.Div(h.Class("row"),
						c.Form(approve, Fix("approval_id", p.ApprovalID), Button("Approve")),
						c.Form(refuse, Fix("approval_id", p.ApprovalID), Button("Refuse"), FormClass("second"))))
			})), nil
	})
}

package bothy

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func sortBy[T any](s []T, less func(a, b T) bool) {
	sort.SliceStable(s, func(i, j int) bool { return less(s[i], s[j]) })
}

const maxStreams = 30 // Live pages for each client address.

// broker tells live pages when a topic changes.
type broker struct {
	mu      sync.Mutex
	start   uint64
	version map[string]uint64
	subs    map[*sub]bool
	perIP   map[string]int
	done    chan struct{}
	once    sync.Once
}
type sub struct {
	lists   [][]string    // The topics of the page and of each part.
	changed map[int]bool  // The lists that changed. Use the lock of the broker.
	wake    chan struct{} // Holds one signal. More signals join it.
}

func newBroker() *broker {
	return &broker{start: uint64(time.Now().UnixMilli()), version: map[string]uint64{}, subs: map[*sub]bool{}, perIP: map[string]int{}, done: make(chan struct{})}
}
func (b *broker) close() { b.once.Do(func() { close(b.done) }) }

// all returns the versions at this moment.
func (b *broker) all() map[string]uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return maps.Clone(b.version)
}

func (b *broker) at(topic string) uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.start + b.version[topic]
}

func (b *broker) publish(topic string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.version[topic]++
	for s := range b.subs {
		for i, list := range s.lists {
			if slices.Contains(list, topic) {
				s.changed[i] = true
				select {
				case s.wake <- struct{}{}:
				default:
				}
			}
		}
	}
}

// watch records the version before the page reads the data. If the data
// changes before the live stream opens, the stream sees a different version
// and tells the page to load again. Thus no change is lost.
func (c *Ctx) watch(topic string) {
	if c == nil || c.watched == nil {
		return
	}
	if _, ok := c.watched[topic]; !ok {
		if c.tx != nil { // The version from before the first read.
			c.watched[topic] = c.app.broker.start + c.tx.base[topic]
			return
		}
		c.watched[topic] = c.app.broker.at(topic)
	}
}

type syncMap[K comparable, V any] struct{ m sync.Map }

func (s *syncMap[K, V]) get(k K) (v V, ok bool) {
	x, ok := s.m.Load(k)
	if ok {
		v = x.(V)
	}
	return v, ok
}
func (s *syncMap[K, V]) put(k K, v V) { s.m.Store(k, v) }

// liveToken names the topics of a page. It is signed for one user.
func (a *App) liveToken(c *Ctx) string {
	if len(c.watched) == 0 {
		return ""
	}
	var topics []string
	var sum uint64
	for t, v := range c.watched {
		topics = append(topics, url.QueryEscape(t))
		sum += v
	}
	sort.Strings(topics)
	t := strings.Join(topics, ",")
	return t + "~" + a.sign("live", c.User.ID+"\x00"+t) + "~" + strconv.FormatUint(sum, 10)
}

func (a *App) serveLive(w http.ResponseWriter, r *http.Request) {
	// One stream serves the page and each part that loaded later. Each has its
	// own token, with the topics and the version that it shows.
	tokens := r.URL.Query()["l"]
	user := a.sessionUser(r).ID
	s := &sub{changed: map[int]bool{}, wake: make(chan struct{}, 1)}
	var sums []string
	for _, tok := range tokens {
		p := strings.Split(tok, "~")
		if len(p) != 3 || !a.signedOK("live", user+"\x00"+p[0], p[1]) {
			http.Error(w, "This live address is not valid.", 403)
			return
		}
		list := strings.Split(p[0], ",")
		for i, t := range list {
			list[i], _ = url.QueryUnescape(t)
		}
		s.lists, sums = append(s.lists, list), append(sums, p[2])
	}
	if len(s.lists) == 0 || len(s.lists) > 50 {
		http.Error(w, "This live address is not valid.", 400)
		return
	}
	ip, b := a.clientIP(r), a.broker
	b.mu.Lock()
	if b.perIP[ip] >= maxStreams {
		b.mu.Unlock()
		http.Error(w, "Too many live pages.", 429)
		return
	}
	b.perIP[ip]++
	b.subs[s] = true
	for i, list := range s.lists {
		var sum uint64
		for _, t := range list {
			sum += b.start + b.version[t]
		}
		if strconv.FormatUint(sum, 10) != sums[i] {
			s.changed[i] = true
		}
	}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs, s)
		if b.perIP[ip]--; b.perIP[ip] <= 0 {
			delete(b.perIP, ip)
		}
	}()

	rc := http.NewResponseController(w)
	rc.SetReadDeadline(time.Time{}) // The server limit is for normal requests.
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	send := func(msg string) bool {
		rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := fmt.Fprint(w, msg); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	// The event has the positions of the tokens that changed, such as "0,2".
	change := func() string {
		b.mu.Lock()
		defer b.mu.Unlock()
		var n []string
		for i := range s.lists {
			if s.changed[i] {
				n = append(n, strconv.Itoa(i))
			}
		}
		clear(s.changed)
		if n == nil {
			return ": open\n\n"
		}
		return "event: change\ndata: " + strings.Join(n, ",") + "\n\n"
	}
	first := change()
	if !send(first) {
		return
	}
	beat := time.NewTicker(20 * time.Second)
	defer beat.Stop()
	for {
		msg := ""
		select {
		case <-r.Context().Done():
			return
		case <-b.done:
			return
		case <-s.wake:
			msg = change()
		case <-beat.C:
			if a.sessionUser(r).ID != user { // Signed out, or deleted.
				return
			}
			msg = ": beat\n\n"
		}
		if !send(msg) {
			return
		}
	}
}

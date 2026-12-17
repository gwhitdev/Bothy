package bothy

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const sessionLife = 7 * 24 * time.Hour

// User is a person, or a program that acts for a person.
type User struct {
	ID    string
	Name  string
	Roles []string
	// Session is a value that you can change to end all sessions of the user.
	Session string
}

// Policy says who can open a page or do an action. There is no default. If you
// do not set one, the app does not start.
type Policy struct {
	name  string
	check func(c *Ctx) bool
}

var (
	// Public permits everyone, also people who are not signed in.
	Public = Policy{"public", func(*Ctx) bool { return true }}
	// SignedIn permits each known user.
	SignedIn = Policy{"signed-in", func(c *Ctx) bool { return c.User.ID != "" }}
)

// Role permits users who have the role.
func Role(role string) Policy {
	return Policy{"role:" + role, func(c *Ctx) bool { return c.User.ID != "" && slices.Contains(c.User.Roles, role) }}
}

// Allow makes your own policy. The name shows in "describe".
func Allow(name string, check func(c *Ctx) bool) Policy { return Policy{name, check} }

func (p Policy) mustBeSet(what string) {
	if p.check == nil || p.name == "" {
		mistake("bothy: " + what + " has no policy. Use Public, SignedIn, Role or Allow.")
	}
}
func (p Policy) allows(c *Ctx) bool { return p.check(c) }

func (a *App) sign(purpose, s string) string {
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte(purpose + "\x00" + s))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *App) signedOK(purpose, s, sig string) bool {
	return hmac.Equal([]byte(a.sign(purpose, s)), []byte(sig))
}

func cookieName(r *http.Request) string {
	if isLocal(r.Host) {
		return "bothy"
	}
	return "__Host-bothy"
}

func (c *Ctx) setCookie(value string, age int) {
	http.SetCookie(c.w, &http.Cookie{Name: cookieName(c.r), Value: value, Path: "/", MaxAge: age,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: !isLocal(c.r.Host)})
}

// SignIn starts a browser session for a user. Check the password first.
func (c *Ctx) SignIn(userID string) error {
	if c.app.Users == nil {
		return errors.New("SignIn needs App.Users")
	}
	if c.Machine || c.page || c.w == nil {
		return errors.New("SignIn works only in an action that a person sends")
	}
	u, ok := c.app.Users(userID)
	if !ok || userID == "" {
		return errors.New("SignIn: App.Users does not know this user")
	}
	s := base64.RawURLEncoding.EncodeToString([]byte(userID)) + "." + strconv.FormatInt(time.Now().Add(sessionLife).Unix(), 10)
	c.setCookie(s+"."+c.app.sign("session", s+"\x00"+u.Session), int(sessionLife.Seconds()))
	return nil
}

// SignOut ends the browser session on this device.
func (c *Ctx) SignOut() {
	if c.w != nil {
		c.setCookie("", -1)
	}
}

func (a *App) sessionUser(r *http.Request) User {
	ck, err := r.Cookie(cookieName(r))
	if err != nil || a.Users == nil {
		return User{}
	}
	i := strings.LastIndexByte(ck.Value, '.')
	if i < 0 {
		return User{}
	}
	id64, exp, _ := strings.Cut(ck.Value[:i], ".")
	t, err := strconv.ParseInt(exp, 10, 64)
	id, err2 := base64.RawURLEncoding.DecodeString(id64)
	if err != nil || err2 != nil || time.Now().Unix() > t {
		return User{}
	}
	u, ok := a.Users(string(id))
	if !ok || !a.signedOK("session", ck.Value[:i]+"\x00"+u.Session, ck.Value[i+1:]) {
		return User{}
	}
	u.ID = string(id)
	return u
}

func (a *App) newCtx(w http.ResponseWriter, r *http.Request) *Ctx {
	c := &Ctx{Context: r.Context(), app: a, w: w, r: r, readOnly: true, page: true, wantPart: r.Header.Get("Bothy-Part"), watched: map[string]uint64{}, User: a.sessionUser(r)}
	c.form, _ = r.Context().Value(formKey{}).(*formState)
	return c
}

// machineCtx reads the bearer token. It never reads the cookie, so a browser
// session cannot call the API and a token cannot approve a request.
func (a *App) machineCtx(w http.ResponseWriter, r *http.Request) (*Ctx, error) {
	c := &Ctx{Context: r.Context(), app: a, r: r, readOnly: true, Machine: true, watched: map[string]uint64{}}
	hd := r.Header.Get("Authorization")
	if hd == "" {
		return c, nil
	}
	kind, tok, _ := strings.Cut(hd, " ")
	if strings.EqualFold(kind, "bearer") && tok != "" && a.Tokens != nil {
		if u, ok := a.Tokens(strings.TrimSpace(tok)); ok && u.ID != "" {
			c.User = u
			return c, nil
		}
	}
	w.Header().Set("WWW-Authenticate", "Bearer")
	return nil, Fail(401, "The token is not valid.")
}

// NewToken makes a token for a program. Show the token one time. Keep the hash.
func NewToken() (token, hash string) {
	token = "bothy_" + rand.Text() + rand.Text()
	return token, HashToken(token)
}

// HashToken returns the hash to look for in your data.
func HashToken(token string) string {
	s := sha256.Sum256([]byte(token))
	return hex.EncodeToString(s[:])
}

const pbkdf2Rounds = 600_000

// HashPassword returns a hash that is safe to keep (PBKDF2, SHA-256).
func HashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	k, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Rounds, 32)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(salt) + "." + hex.EncodeToString(k)
}

// CheckPassword compares a password with a hash. Call it with hash "" when the
// user does not exist. It then uses the same time and returns false.
func CheckPassword(hash, password string) bool {
	s, k, ok := strings.Cut(hash, ".")
	salt, e1 := hex.DecodeString(s)
	want, e2 := hex.DecodeString(k)
	if !ok || e1 != nil || e2 != nil || len(want) != 32 {
		salt, want, ok = make([]byte, 16), make([]byte, 32), false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Rounds, 32)
	return subtle.ConstantTimeCompare(got, want) == 1 && ok && err == nil
}

// limiter counts requests in fixed windows.
type limiter struct {
	mu   sync.Mutex
	seen map[string]*window
	next time.Time
}
type window struct {
	n   int
	end time.Time
}

func newLimiter() *limiter { return &limiter{seen: map[string]*window{}} }

func (l *limiter) allow(key string, n int, per time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.After(l.next) {
		for k, w := range l.seen {
			if now.After(w.end) {
				delete(l.seen, k)
			}
		}
		l.next = now.Add(time.Minute)
	}
	w := l.seen[key]
	if w == nil || now.After(w.end) {
		w = &window{end: now.Add(per)}
		l.seen[key] = w
	}
	w.n++
	return w.n <= n
}

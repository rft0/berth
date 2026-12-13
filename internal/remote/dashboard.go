package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"berth/internal/proto"
)

// Dashboard reaches a server through its web dashboard, with the login of an
// account instead of SSH.
type Dashboard struct {
	URL   string // such as https://berth.example.com
	Token string
}

// ErrLoggedOut means that the server does not accept the token.
var ErrLoggedOut = errors.New("not logged in")

// IsURL tells the address of a dashboard from an SSH destination.
func IsURL(s string) bool { return strings.Contains(s, "://") }

// CleanURL turns what people type into the address of a dashboard.
func CleanURL(s string) (string, error) {
	if !IsURL(s) {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return "", fmt.Errorf("invalid address %q: use the domain of your dashboard, such as berth.example.com", s)
	}
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return "", errors.New("the address must start with https://, or anybody on the way could read your password")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// A redirect could carry a password or a token to another site.
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// send makes one request. The caller closes the body of the answer.
func (d *Dashboard) send(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, d.URL+"/api/"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "berth")
	req.Header.Set(proto.VersionHeader, strconv.Itoa(proto.Version))
	if d.Token != "" {
		req.Header.Set("Authorization", "Bearer "+d.Token)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", d.URL, errors.Unwrap(err)) // without the long URL
	}
	if res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	var answer struct{ Error string }
	if json.Unmarshal(raw, &answer) != nil || answer.Error == "" {
		return nil, &statusError{res.StatusCode, fmt.Sprintf("%s did not answer like a berth dashboard (%s)", d.URL, res.Status)}
	}
	if res.StatusCode == http.StatusUnauthorized {
		return nil, ErrLoggedOut
	}
	return nil, &statusError{res.StatusCode, answer.Error}
}

// statusError is an answer that is not a success.
type statusError struct {
	code int
	text string
}

func (e *statusError) Error() string { return e.text }

// Check makes sure that there is a dashboard, before anybody types a password.
func (d *Dashboard) Check(ctx context.Context) error {
	res, err := (&Dashboard{URL: d.URL}).send(ctx, http.MethodGet, "session", nil)
	if err == nil {
		res.Body.Close()
		return fmt.Errorf("%s did not answer like a berth dashboard", d.URL)
	}
	if errors.Is(err, ErrLoggedOut) {
		return nil
	}
	return err
}

// Login gets a token and returns the name of the account.
func (d *Dashboard) Login(ctx context.Context, name, password string) (string, error) {
	body, err := json.Marshal(map[string]any{"name": name, "password": password, "cli": true})
	if err != nil {
		return "", err
	}
	res, err := d.send(ctx, http.MethodPost, "login", body)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var answer proto.Login
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil || answer.Token == "" {
		return "", errors.New("the berth on the server is too old for this: run its install command again to update it")
	}
	d.Token = answer.Token
	return answer.Name, nil
}

// Logout makes the token useless.
func (d *Dashboard) Logout(ctx context.Context) error {
	res, err := d.send(ctx, http.MethodPost, "logout", nil)
	if err == nil {
		res.Body.Close()
	}
	return err
}

// Call runs a method on the server, like Target.Call.
func (d *Dashboard) Call(ctx context.Context, method string, params any, payload func(io.Writer) error, h Handler, out any) error {
	err := d.call(ctx, method, params, payload, h, out)
	if errors.Is(err, ErrLoggedOut) {
		return fmt.Errorf("you are not logged in to %s: run `berth login`", d.URL)
	}
	return err
}

func (d *Dashboard) call(ctx context.Context, method string, params any, payload func(io.Writer) error, h Handler, out any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	path := "call/" + method
	if payload != nil {
		u := &upload{ctx: ctx, to: d, id: rand.Text()}
		if err := payload(u); err != nil {
			return err
		}
		if err := u.flush(); err != nil {
			return err
		}
		path += "?upload=" + u.id
	}
	res, err := d.send(ctx, http.MethodPost, path, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	answer, err := receive(res.Body, h)
	if err != nil {
		return err
	}
	if answer == nil {
		return fmt.Errorf("lost the connection to %s. The server finishes what it started: look with `berth ls`", d.URL)
	}
	return answer.decode(out)
}

// upload collects what is written to it and sends it in parts.
type upload struct {
	ctx  context.Context
	to   *Dashboard
	id   string
	buf  []byte
	sent int64
}

func (u *upload) Write(p []byte) (n int, err error) {
	for n < len(p) {
		if u.buf == nil {
			u.buf = make([]byte, 0, proto.UploadPart)
		}
		k := min(len(p)-n, cap(u.buf)-len(u.buf))
		u.buf = append(u.buf, p[n:n+k]...)
		if len(u.buf) == cap(u.buf) {
			if err := u.flush(); err != nil {
				return n, err
			}
		}
		n += k
	}
	return n, nil
}

// RetryAfter is how long to wait before sending a part again.
var RetryAfter = []time.Duration{time.Second, 3 * time.Second, 10 * time.Second}

// flush sends the current part. Short interruptions do not matter: the server
// accepts the same part twice.
func (u *upload) flush() error {
	if len(u.buf) == 0 {
		return nil
	}
	path := fmt.Sprintf("upload/%s?offset=%d", u.id, u.sent)
	for try := 0; ; try++ {
		res, err := u.to.send(u.ctx, http.MethodPut, path, u.buf)
		if err == nil {
			res.Body.Close()
			u.sent += int64(len(u.buf))
			u.buf = u.buf[:0]
			return nil
		}
		var status *statusError
		refused := errors.Is(err, ErrLoggedOut) || errors.As(err, &status) && status.code < 500
		if refused || try == len(RetryAfter) {
			return fmt.Errorf("upload: %w", err)
		}
		select {
		case <-u.ctx.Done():
			return u.ctx.Err()
		case <-time.After(RetryAfter[try]):
		}
	}
}

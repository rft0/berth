// Package remote runs requests on the server: through the ssh program of this
// PC, which brings its keys, agent, config and known hosts along, or through the
// dashboard of the server.
package remote

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"berth/internal/agent"
	"berth/internal/proto"
)

// Server is something that answers calls: a Target or a Dashboard.
type Server interface {
	// Call runs a method on the server. payload, if not nil, writes the data that
	// goes with the request. The answer is decoded into out, if out is not nil.
	Call(ctx context.Context, method string, params any, payload func(io.Writer) error, h Handler, out any) error
}

// Target is the machine that runs the apps: an SSH destination, or "" for this
// machine.
type Target string

// Handler receives what the server says before the final answer.
type Handler struct {
	Event  func(text string)
	Output func(data []byte)
}

// Error is an error the server reported.
type Error struct {
	Text string
	Log  []byte // last lines the app printed, if it failed to start
}

func (e *Error) Error() string { return e.Text }

// These commands pass through the quoting rules of Windows, ssh and the login
// shell of the server, so they use neither double quotes nor backslashes.
const (
	runAgent = `sh -c 'b=/usr/local/bin/berth; [ -x $b ] || exit 127; ` +
		`if [ $(id -u) = 0 ]; then exec $b agent; else exec sudo -n $b agent; fi'`
	install = `sh -c 't=$(mktemp) || exit 1; s=; [ $(id -u) = 0 ] || s=sudo; gzip -dc > $t && ` +
		`$s install -o root -g root -m 755 $t /usr/local/bin/.berth.new && $s mv /usr/local/bin/.berth.new /usr/local/bin/berth; ` +
		`r=$?; rm -f $t; exit $r'`
)

func (t Target) command(ctx context.Context, remote string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "ssh", "-T", "-o", "ConnectTimeout=15", "-o", "ServerAliveInterval=15", "--", string(t), remote)
	cmd.Stderr = os.Stderr
	return cmd
}

// CheckHost validates an SSH destination.
func CheckHost(host string) error {
	if IsURL(host) {
		return fmt.Errorf("this is the address of a dashboard: run `berth login %s`", host)
	}
	if host == "" || strings.HasPrefix(host, "-") || strings.ContainsAny(host, " \t\r\n'\"") {
		return fmt.Errorf("invalid SSH destination %q: use user@host", host)
	}
	return nil
}

// Arch asks the server for its CPU type, in Go's terms.
func (t Target) Arch(ctx context.Context) (string, error) {
	out, err := t.command(ctx, "uname -sm").Output()
	if err != nil {
		return "", fmt.Errorf("cannot connect to %s: %w", t, err)
	}
	switch s := strings.TrimSpace(string(out)); s {
	case "Linux x86_64":
		return "amd64", nil
	case "Linux aarch64":
		return "arm64", nil
	default:
		return "", fmt.Errorf("unsupported server: %s", s)
	}
}

// Install copies a berth binary to the server.
func (t Target) Install(ctx context.Context, binary io.Reader) error {
	cmd := t.command(ctx, install)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	zw := gzip.NewWriter(stdin)
	_, copyErr := io.Copy(zw, binary)
	copyErr = errors.Join(copyErr, zw.Close(), stdin.Close())
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("install berth on %s: %w", t, err)
	}
	return copyErr
}

// Call runs a method on the server over SSH.
func (t Target) Call(ctx context.Context, method string, params any, payload func(io.Writer) error, h Handler, out any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	head, err := json.Marshal(proto.Request{Version: proto.Version, Method: method, Params: raw})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stdin, stdout, wait, err := t.open(ctx)
	if err != nil {
		return err
	}

	// Send and receive at the same time: the server may refuse an upload
	// halfway, and its reason matters more than the broken pipe here.
	sent := make(chan error, 1)
	go func() {
		_, err := stdin.Write(append(head, '\n'))
		if err == nil && payload != nil {
			err = payload(stdin)
			if err != nil {
				// Never let a half-sent payload look complete.
				cancel()
			}
		}
		if payload != nil {
			stdin.Close()
		}
		sent <- err
	}()

	answer, err := receive(stdout, h)
	stdin.Close()
	if err == nil && answer == nil {
		waitErr := wait()
		select {
		case err := <-sent:
			if err != nil && payload != nil && ctx.Err() != nil {
				return err
			}
		default:
		}
		var exit *exec.ExitError
		if errors.As(waitErr, &exit) && exit.ExitCode() == 127 {
			return fmt.Errorf("berth is not installed on %s: run `berth setup %s`", t, t)
		}
		if waitErr != nil {
			return fmt.Errorf("lost the connection to %s: %w", t, waitErr)
		}
		return fmt.Errorf("lost the connection to %s", t)
	}
	if err != nil {
		cancel()
		wait()
		return err
	}
	wait()
	return answer.decode(out)
}

// final is the last frame of an answer.
type final proto.Frame

func (f *final) decode(out any) error {
	if f.Type == proto.Error {
		return &Error{Text: f.Text, Log: f.Data}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(f.Value, out)
}

// open starts an agent and returns its two ends.
func (t Target) open(ctx context.Context) (io.WriteCloser, io.Reader, func() error, error) {
	if t == "" {
		inR, inW := io.Pipe()
		outR, outW := io.Pipe()
		go func() {
			agent.Serve(ctx, inR, outW)
			inR.Close()
			outW.Close()
		}()
		return inW, outR, func() error { return nil }, nil
	}
	cmd := t.command(ctx, runAgent)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, nil, fmt.Errorf("start ssh: %w", err)
	}
	return stdin, stdout, cmd.Wait, nil
}

// receive passes frames on until the final one, which it returns. nil means
// that the stream ended without one.
func receive(r io.Reader, h Handler) (*final, error) {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if err != nil {
			return nil, nil
		}
		// Login scripts sometimes print to stdout. Skip what is not ours.
		if !bytes.HasPrefix(line, []byte("{")) {
			continue
		}
		var f proto.Frame
		if err := json.Unmarshal(line, &f); err != nil {
			return nil, fmt.Errorf("bad answer from the server: %w", err)
		}
		switch f.Type {
		case proto.Event:
			if h.Event != nil {
				h.Event(f.Text)
			}
		case proto.Output:
			if h.Output != nil {
				h.Output(f.Data)
			}
		case proto.Result, proto.Error:
			return (*final)(&f), nil
		}
	}
}

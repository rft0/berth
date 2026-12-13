// Package docker is a small client for the parts of the Docker Engine API that
// berth needs. Talking to the API directly keeps the binary small and keeps
// secrets out of command lines.
package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Labels put on everything berth creates.
const (
	LabelApp        = "berth.app"
	LabelDeployment = "berth.deployment"
)

// Client talks to the Docker daemon on this machine.
type Client struct {
	http *http.Client
	base string
}

// New returns a client for the local Docker socket, or for DOCKER_HOST.
func New() *Client {
	network, addr := "unix", "/var/run/docker.sock"
	if h := os.Getenv("DOCKER_HOST"); h != "" {
		if n, a, ok := strings.Cut(h, "://"); ok {
			network, addr = n, a
		}
	}
	return &Client{
		base: "http://docker",
		http: &http.Client{Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, network, addr)
			},
		}},
	}
}

// Error is an error answer from the daemon.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return "docker: " + e.Message }

// IsNotFound reports whether the daemon said that the object does not exist.
func IsNotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

func (c *Client) do(ctx context.Context, method, path string, q url.Values, body any) (*http.Response, error) {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var r io.Reader
	contentType := ""
	switch b := body.(type) {
	case nil:
	case io.Reader:
		r, contentType = b, "application/x-tar"
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			return nil, err
		}
		r, contentType = bytes.NewReader(buf), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, u, r)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach Docker: %w", err)
	}
	if res.StatusCode >= 400 {
		defer res.Body.Close()
		var e struct{ Message string }
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		if json.Unmarshal(raw, &e) != nil || e.Message == "" {
			e.Message = fmt.Sprintf("%s %s: %s", method, path, res.Status)
		}
		return nil, &Error{Status: res.StatusCode, Message: e.Message}
	}
	return res, nil
}

// call runs a request and decodes the answer into out, if out is not nil.
func (c *Client) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	res, err := c.do(ctx, method, path, q, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// Version describes the daemon.
type Version struct{ Version, Os, Arch string }

// Version asks the daemon for its version and platform.
func (c *Client) Version(ctx context.Context) (Version, error) {
	var v Version
	return v, c.call(ctx, "GET", "/version", nil, nil, &v)
}

// progress reads the JSON stream that load and pull answer with. Docker sends
// failures inside the stream with status 200, so it has to be read to the end.
func progress(r io.Reader, report func(string)) error {
	dec := json.NewDecoder(r)
	for {
		var m struct {
			Stream, Status, ID, Error string
		}
		if err := dec.Decode(&m); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if m.Error != "" {
			return &Error{Status: 500, Message: m.Error}
		}
		// Messages with an ID are per-layer noise.
		if s := strings.TrimSpace(m.Stream + m.Status); s != "" && m.ID == "" {
			report(s)
		}
	}
}

// LoadImage loads a `docker save` archive.
func (c *Client) LoadImage(ctx context.Context, tar io.Reader, report func(string)) error {
	res, err := c.do(ctx, "POST", "/images/load", url.Values{"quiet": {"1"}}, tar)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return progress(res.Body, report)
}

// PullImage pulls an image from a registry.
func (c *Client) PullImage(ctx context.Context, ref string, report func(string)) error {
	q := url.Values{"fromImage": {ref}}
	// Without a tag the API would pull every tag of the repository.
	if last := ref[strings.LastIndex(ref, "/")+1:]; !strings.ContainsAny(last, ":@") {
		q.Set("tag", "latest")
	}
	res, err := c.do(ctx, "POST", "/images/create", q, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return progress(res.Body, report)
}

// TagImage gives an image a second name.
func (c *Client) TagImage(ctx context.Context, src, repo, tag string) error {
	return c.call(ctx, "POST", "/images/"+src+"/tag", url.Values{"repo": {repo}, "tag": {tag}}, nil, nil)
}

// Image is what berth needs to know about an image.
type Image struct {
	ID           string `json:"Id"`
	Os           string
	Architecture string
	Config       struct{ ExposedPorts map[string]struct{} }
}

// InspectImage looks up an image on the server.
func (c *Client) InspectImage(ctx context.Context, ref string) (*Image, error) {
	var i Image
	return &i, c.call(ctx, "GET", "/images/"+ref+"/json", nil, nil, &i)
}

// RemoveImage removes an image tag, and its layers once nothing uses them.
func (c *Client) RemoveImage(ctx context.Context, ref string) error {
	err := c.call(ctx, "DELETE", "/images/"+ref, nil, nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// ContainerSpec describes a container to create.
type ContainerSpec struct {
	Name     string
	Image    string
	Labels   map[string]string
	Env      []string
	Port     int // container port, 0 = publish nothing
	HostPort int
	MemoryMB int
	CPUs     float64
	Volumes  []string // name:/path
	Network  string
	Alias    string // DNS name inside the network
}

// CreateContainer creates, but does not start, a container.
func (c *Client) CreateContainer(ctx context.Context, s ContainerSpec) (string, error) {
	type binding struct{ HostIp, HostPort string }
	type object = map[string]any
	host := object{
		"Memory":      int64(s.MemoryMB) << 20,
		"NanoCpus":    int64(s.CPUs * 1e9),
		"PidsLimit":   1024,
		"Binds":       s.Volumes,
		"NetworkMode": s.Network,
		"SecurityOpt": []string{"no-new-privileges"},
		"LogConfig":   object{"Type": "local", "Config": object{"max-size": "10m", "max-file": "3"}},
	}
	body := object{
		"Image":            s.Image,
		"Env":              s.Env,
		"Labels":           s.Labels,
		"HostConfig":       host,
		"NetworkingConfig": object{"EndpointsConfig": object{s.Network: object{"Aliases": []string{s.Alias}}}},
	}
	if s.Port > 0 {
		port := fmt.Sprintf("%d/tcp", s.Port)
		body["ExposedPorts"] = object{port: object{}}
		// Only on loopback: ports that Docker publishes bypass ufw.
		host["PortBindings"] = map[string][]binding{port: {{"127.0.0.1", strconv.Itoa(s.HostPort)}}}
	}
	var out struct{ Id string }
	err := c.call(ctx, "POST", "/containers/create", url.Values{"name": {s.Name}}, body, &out)
	return out.Id, err
}

// StartContainer starts a container.
func (c *Client) StartContainer(ctx context.Context, id string) error {
	return c.call(ctx, "POST", "/containers/"+id+"/start", nil, nil, nil)
}

// StopContainer asks a container to exit and kills it after the grace period.
func (c *Client) StopContainer(ctx context.Context, id string, grace time.Duration) error {
	return c.call(ctx, "POST", "/containers/"+id+"/stop", url.Values{"t": {strconv.Itoa(int(grace.Seconds()))}}, nil, nil)
}

// RestartContainer stops and starts a container.
func (c *Client) RestartContainer(ctx context.Context, id string, grace time.Duration) error {
	return c.call(ctx, "POST", "/containers/"+id+"/restart", url.Values{"t": {strconv.Itoa(int(grace.Seconds()))}}, nil, nil)
}

// RemoveContainer force-removes a container. A missing one is not an error.
func (c *Client) RemoveContainer(ctx context.Context, id string) error {
	err := c.call(ctx, "DELETE", "/containers/"+id, url.Values{"force": {"1"}, "v": {"1"}}, nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// KeepRunning makes Docker restart the container after a crash or a reboot.
func (c *Client) KeepRunning(ctx context.Context, id string) error {
	return c.call(ctx, "POST", "/containers/"+id+"/update", nil,
		map[string]any{"RestartPolicy": map[string]any{"Name": "unless-stopped"}}, nil)
}

// State is the state of a container.
type State struct {
	Status    string // created, running, restarting, exited, ...
	Running   bool
	OOMKilled bool
	ExitCode  int
	Error     string
}

// ContainerState looks up the state of a container.
func (c *Client) ContainerState(ctx context.Context, id string) (State, error) {
	var out struct{ State State }
	return out.State, c.call(ctx, "GET", "/containers/"+id+"/json", nil, nil, &out)
}

// Container is one entry of a container list.
type Container struct {
	ID     string `json:"Id"`
	State  string
	Labels map[string]string
}

// Containers lists berth's containers, running or not. app "" means all apps.
func (c *Client) Containers(ctx context.Context, app string) ([]Container, error) {
	label := LabelApp
	if app != "" {
		label += "=" + app
	}
	f, _ := json.Marshal(map[string][]string{"label": {label}})
	var out []Container
	return out, c.call(ctx, "GET", "/containers/json", url.Values{"all": {"1"}, "filters": {string(f)}}, nil, &out)
}

// Usage returns the memory a container uses, in bytes and without the page
// cache that the kernel can drop at any time, and the CPU time it has used since
// it started, in nanoseconds.
func (c *Client) Usage(ctx context.Context, id string) (mem int64, cpu uint64, err error) {
	var out struct {
		CPUStats struct {
			Usage struct {
				Total uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
		} `json:"cpu_stats"`
		MemoryStats struct {
			Usage int64
			Stats map[string]int64
		} `json:"memory_stats"`
	}
	err = c.call(ctx, "GET", "/containers/"+id+"/stats", url.Values{"stream": {"false"}, "one-shot": {"true"}}, nil, &out)
	m := out.MemoryStats
	cache, ok := m.Stats["inactive_file"] // cgroup v2
	if !ok {
		cache = m.Stats["total_inactive_file"] // cgroup v1
	}
	return max(m.Usage-cache, 0), out.CPUStats.Usage.Total, err
}

// EnsureNetwork creates a bridge network unless it exists.
func (c *Client) EnsureNetwork(ctx context.Context, name string) error {
	err := c.call(ctx, "GET", "/networks/"+name, nil, nil, nil)
	if !IsNotFound(err) {
		return err
	}
	return c.call(ctx, "POST", "/networks/create", nil, map[string]any{"Name": name, "Driver": "bridge"}, nil)
}

// RemoveVolume deletes a volume and its data.
func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	err := c.call(ctx, "DELETE", "/volumes/"+name, nil, nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// Logs copies a container's output to w until ctx ends or, without follow,
// until the last line.
func (c *Client) Logs(ctx context.Context, id string, tail int, follow bool, w io.Writer) error {
	q := url.Values{"stdout": {"1"}, "stderr": {"1"}, "tail": {strconv.Itoa(tail)}}
	if follow {
		q.Set("follow", "1")
	}
	res, err := c.do(ctx, "GET", "/containers/"+id+"/logs", q, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return demux(res.Body, w)
}

// demux unpacks Docker's log framing: an 8 byte header (stream, 0, 0, 0,
// big-endian length) before every chunk.
func demux(r io.Reader, w io.Writer) error {
	br := bufio.NewReader(r)
	var head [8]byte
	for {
		if _, err := io.ReadFull(br, head[:]); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if _, err := io.CopyN(w, br, int64(binary.BigEndian.Uint32(head[4:]))); err != nil {
			return err
		}
	}
}

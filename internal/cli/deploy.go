package cli

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"berth/internal/core"
)

// settingFlags are shared by deploy and set.
type settingFlags struct {
	port   int
	worker bool
	memory string
	cpus   float64
	health string
	spa    bool
}

func (f *settingFlags) register(cmd *cobra.Command) {
	fl := cmd.Flags()
	fl.IntVar(&f.port, "port", 0, "port the app listens on (default: the image's EXPOSE)")
	fl.BoolVar(&f.worker, "worker", false, "the app has no web port, for example a bot or a queue worker")
	fl.StringVar(&f.memory, "memory", "", "memory limit such as 256m or 1g (new apps get 512m)")
	fl.Float64Var(&f.cpus, "cpus", 0, "CPU limit such as 0.5 (0 = no limit)")
	fl.StringVar(&f.health, "health", "", "path that must answer with success before traffic moves, such as /health")
	fl.BoolVar(&f.spa, "spa", false, "static sites: serve index.html for unknown paths")
}

// settings returns only what was passed, so everything else stays as it is.
func (f *settingFlags) settings(cmd *cobra.Command) (s core.Settings, changed bool, err error) {
	set := func(name string) bool {
		c := cmd.Flags().Changed(name)
		changed = changed || c
		return c
	}
	if set("port") {
		s.Port = &f.port
	}
	if set("worker") {
		s.Worker = &f.worker
	}
	if set("memory") {
		mb, err := parseMemory(f.memory)
		if err != nil {
			return s, false, err
		}
		s.MemoryMB = &mb
	}
	if set("cpus") {
		s.CPUs = &f.cpus
	}
	if set("health") {
		s.Health = &f.health
	}
	if set("spa") {
		s.SPA = &f.spa
	}
	return s, changed, nil
}

var memoryRe = regexp.MustCompile(`^(\d{1,6})(m|mb|g|gb)?$`)

func parseMemory(s string) (int, error) {
	m := memoryRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m == nil {
		return 0, fmt.Errorf("invalid memory limit %q: use something like 256m or 1g", s)
	}
	n, err := strconv.Atoi(m[1])
	if strings.HasPrefix(m[2], "g") {
		n *= 1024
	}
	return n, err
}

var notName = regexp.MustCompile(`[^a-z0-9]+`)

// nameFrom turns a folder name into an app name.
func nameFrom(dir string) string {
	return strings.Trim(notName.ReplaceAllString(strings.ToLower(filepath.Base(dir)), "-"), "-")
}

func deployCmd() *cobra.Command {
	var (
		flags              settingFlags
		domains, buildArgs []string
		dir, file, image   string
		envFile            string
		static             bool
	)
	cmd := &cobra.Command{
		Use:   "deploy [app]",
		Short: "Build the current folder and put it online",
		Long: `Build the Dockerfile in the current folder on this PC, send the image to the
server and switch the traffic over once the new version answers.

The app is created on its first deployment. Without a name it is called like
the folder. Settings you pass are remembered on the server, so you need them
only once.`,
		Example: `  berth deploy blog --domain blog.example.com
  berth deploy docs --static --dir ./dist --domain docs.example.com
  berth deploy cache --image redis:7-alpine --worker`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			abs, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			req := core.DeployRequest{Trigger: trigger(), Domains: domains}
			if len(args) == 1 {
				req.App = args[0]
			} else {
				req.App = nameFrom(abs)
			}
			if err := core.CheckName(req.App); err != nil {
				return err
			}
			if req.Settings, _, err = flags.settings(cmd); err != nil {
				return err
			}
			if static && image != "" {
				return errors.New("--static and --image do not go together")
			}
			if envFile != "" {
				if req.Env, err = readEnvFile(envFile); err != nil {
					return err
				}
			}
			here, err := isLocal()
			if err != nil {
				return err
			}

			var payload func(io.Writer) error
			switch {
			case image != "":
				req.Source, req.Ref = core.SourceRegistry, image
			case static:
				req.Source = core.SourceStatic
				payload = func(w io.Writer) error { return sendDir(w, abs) }
			default:
				warnEnvInImage(abs)
				if req.Ref, err = build(cmd, req.App, abs, file, buildArgs); err != nil {
					return err
				}
				if here {
					req.Source = core.SourceLocal // built by the Docker that runs it
					break
				}
				req.Source = core.SourceUpload
				// The build cache keeps the layers, only the name goes away.
				defer exec.Command("docker", "image", "rm", req.Ref).Run()
				payload = func(w io.Writer) error { return sendImage(cmd, w, req.Ref) }
			}

			var res core.DeployResult
			if err := callPayload(cmd, "deploy", req, payload, &res); err != nil {
				return err
			}
			printLive(res)
			return nil
		},
	}
	flags.register(cmd)
	fl := cmd.Flags()
	fl.StringArrayVarP(&domains, "domain", "d", nil, "hostname for the app (repeatable)")
	fl.StringVar(&dir, "dir", ".", "folder to deploy")
	fl.StringVarP(&file, "file", "f", "", "Dockerfile (default: Dockerfile in the folder)")
	fl.StringVar(&envFile, "env-file", "", "also store the variables of this .env file as secrets")
	fl.StringArrayVar(&buildArgs, "build-arg", nil, "KEY=value for the Docker build (repeatable)")
	fl.StringVar(&image, "image", "", "deploy an image from a registry instead of building")
	fl.BoolVar(&static, "static", false, "serve the folder as a static site, without a container")
	return cmd
}

func printLive(res core.DeployResult) {
	done("%s is live (deployment %d)", res.App, res.Deployment)
	for _, d := range res.Domains {
		fmt.Println("https://" + d)
	}
}

// build runs docker build on this PC for the CPU type of the server.
func build(cmd *cobra.Command, app, dir, file string, buildArgs []string) (string, error) {
	dockerfile := file
	if dockerfile == "" {
		dockerfile = filepath.Join(dir, "Dockerfile")
	}
	if _, err := os.Stat(dockerfile); err != nil {
		hint := "add one"
		if _, err := os.Stat(filepath.Join(dir, "index.html")); err == nil {
			hint = "add one, or use --static to serve the folder as a website"
		}
		return "", fmt.Errorf("no Dockerfile at %s: %s", dockerfile, hint)
	}
	var info core.Info
	if err := call(cmd, "info", nil, &info); err != nil {
		return "", err
	}
	var id [3]byte
	rand.Read(id[:])
	tag := fmt.Sprintf("berth/%s:%s-%s", app, time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(id[:]))

	step("Building for linux/%s", info.Arch)
	args := []string{"build", "--platform", "linux/" + info.Arch, "-t", tag, "-f", dockerfile}
	for _, a := range buildArgs {
		args = append(args, "--build-arg", a)
	}
	c := exec.CommandContext(cmd.Context(), "docker", append(args, dir)...)
	// Attestations would add a second, useless manifest to the upload.
	c.Env = append(os.Environ(), "BUILDX_NO_DEFAULT_ATTESTATIONS=1")
	c.Stdout, c.Stderr = os.Stderr, os.Stderr
	if err := c.Run(); err != nil {
		return "", fmt.Errorf("docker build: %w", err)
	}
	return tag, nil
}

// sendImage streams the image through gzip straight into the connection.
func sendImage(cmd *cobra.Command, w io.Writer, tag string) error {
	c := exec.CommandContext(cmd.Context(), "docker", "save", tag)
	c.Stderr = os.Stderr
	p := newProgress(w)
	zw, err := gzip.NewWriterLevel(p, gzip.BestSpeed)
	if err != nil {
		return err
	}
	c.Stdout = zw
	if err := c.Run(); err != nil {
		return fmt.Errorf("docker save: %w", err)
	}
	if err := zw.Close(); err != nil {
		return err
	}
	p.finish()
	return nil
}

// sendDir streams a folder as a gzipped tar. Hidden files stay behind: they
// are things like .git and .env that must not end up on a website.
func sendDir(w io.Writer, dir string) error {
	p := newProgress(w)
	zw := gzip.NewWriter(p)
	tw := tar.NewWriter(zw)
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		if strings.HasPrefix(e.Name(), ".") && e.Name() != ".well-known" {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil || e.IsDir() {
			return err
		}
		f, err := os.Open(path) // follows links
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		h := &tar.Header{Typeflag: tar.TypeReg, Name: filepath.ToSlash(rel), Size: info.Size(), Mode: 0o644, ModTime: info.ModTime()}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		_, err = io.Copy(tw, f)
		return err
	})
	if err = errors.Join(err, tw.Close()); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	p.finish()
	return nil
}

// progress counts uploaded bytes and shows them on a terminal.
type progress struct {
	w     io.Writer
	n     int64
	start time.Time
	last  time.Time
	tty   bool
}

func newProgress(w io.Writer) *progress {
	return &progress{w: w, start: time.Now(), tty: term.IsTerminal(int(os.Stderr.Fd()))}
}

func (p *progress) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.n += int64(n)
	if p.tty && time.Since(p.last) > 200*time.Millisecond {
		p.last = time.Now()
		fmt.Fprintf(os.Stderr, "\r→ Uploading %s   ", p)
	}
	return n, err
}

func (p *progress) String() string {
	mb := float64(p.n) / (1 << 20)
	return fmt.Sprintf("%.1f MB (%.1f MB/s)", mb, mb/max(time.Since(p.start).Seconds(), 0.001))
}

func (p *progress) finish() {
	if p.tty {
		fmt.Fprint(os.Stderr, "\r\x1b[K")
	}
	step("Uploaded %s", p)
}

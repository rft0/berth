package core

import (
	"context"
	"log"
	"math"
	"runtime"
	"strconv"
	"sync"
	"time"

	"berth/internal/docker"
)

const (
	sampleEvery = 30 * time.Second
	samplesKept = int(24 * time.Hour / sampleEvery)
	chartPoints = 120
)

// Metrics remembers the CPU and memory use of the last 24 hours. It lives in
// the memory of the dashboard, so that measuring never writes to the disk.
type Metrics struct {
	core *Core

	mu      sync.Mutex
	samples []sample // oldest first

	// the counters of the previous look, only used by the goroutine in Run
	host       cpuTime
	containers map[string]cpuCounter
}

type cpuTime struct{ busy, total uint64 }

type cpuCounter struct {
	ns uint64
	at time.Time
}

// usage has the CPU as a share of the whole server in percent, or NaN when it
// is not known yet, and the memory in bytes.
type usage struct {
	cpu float64
	mem int64
}

type sample struct {
	at   int64
	host usage
	apps []appUsage
}

type appUsage struct {
	name string
	usage
}

func NewMetrics(c *Core) *Metrics {
	return &Metrics{core: c, containers: map[string]cpuCounter{}}
}

// Run measures until ctx ends.
func (m *Metrics) Run(ctx context.Context) {
	m.measure(ctx)
	// CPU use is the difference between two looks: take the second one soon.
	next := time.NewTimer(2 * time.Second)
	defer next.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-next.C:
			m.measure(ctx)
			next.Reset(sampleEvery)
		}
	}
}

func (m *Metrics) measure(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, sampleEvery/2)
	defer cancel()

	s := sample{at: time.Now().Unix(), host: usage{cpu: math.NaN()}}
	total, available, _ := memory()
	s.host.mem = total - available
	now := hostCPU()
	if d := now.total - m.host.total; m.host.total > 0 && now.total > m.host.total && now.busy >= m.host.busy {
		s.host.cpu = 100 * float64(now.busy-m.host.busy) / float64(d)
	}
	m.host = now

	list, err := m.core.Docker.Containers(ctx, "")
	if err != nil && ctx.Err() == nil {
		log.Printf("metrics: %v", err)
	}
	seen := map[string]cpuCounter{}
	byApp := map[string]usage{}
	for _, ct := range list {
		if ct.State != "running" {
			continue
		}
		mem, ns, err := m.core.Docker.Usage(ctx, ct.ID)
		if err != nil {
			continue // it may have just exited
		}
		at := time.Now()
		seen[ct.ID] = cpuCounter{ns, at}
		u := usage{cpu: math.NaN(), mem: mem}
		if old, ok := m.containers[ct.ID]; ok && ns >= old.ns {
			u.cpu = 100 * float64(ns-old.ns) / float64(at.Sub(old.at).Nanoseconds()) / float64(runtime.NumCPU())
		}
		// Two versions run side by side for a moment during a deployment.
		name := ct.Labels[docker.LabelApp]
		if other, ok := byApp[name]; ok {
			u = usage{cpu: sum(u.cpu, other.cpu), mem: u.mem + other.mem}
		}
		byApp[name] = u
	}
	m.containers = seen
	for name, u := range byApp {
		s.apps = append(s.apps, appUsage{name, u})
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.samples) >= samplesKept {
		m.samples = append(m.samples[:0], m.samples[len(m.samples)-samplesKept+1:]...)
	}
	m.samples = append(m.samples, s)
}

// sum adds two values of which one may be unknown.
func sum(a, b float64) float64 {
	switch {
	case math.IsNaN(a):
		return b
	case math.IsNaN(b):
		return a
	}
	return a + b
}

// Now is the latest measurement of the server or of one app.
type Now struct {
	CPU *float64 `json:"cpu"`
	Mem int64    `json:"mem"`
}

// Series is one line of a chart. A point is nil when nothing was measured.
type Series struct {
	Points  []*float64 `json:"points"`
	Average *float64   `json:"average"`
	Peak    *float64   `json:"peak"`
}

// MetricsView is what the dashboard draws. The last point ends at To, and every
// point covers Step seconds.
type MetricsView struct {
	To   int64          `json:"to"`
	Step int64          `json:"step"`
	CPU  Series         `json:"cpu"`
	Mem  Series         `json:"mem"`
	Host Now            `json:"host"`
	Apps map[string]Now `json:"apps"`
}

// View summarizes the last minutes of the server, or of one app.
func (m *Metrics) View(app string, minutes int) *MetricsView {
	return m.view(app, minutes, time.Now().Unix())
}

func (m *Metrics) view(app string, minutes int, now int64) *MetricsView {
	span := int64(min(max(minutes, 10), 24*60)) * 60
	step := max(span/chartPoints, int64(sampleEvery/time.Second))
	// Fixed borders, so that points do not change shape at every refresh.
	v := &MetricsView{To: (now/step + 1) * step, Step: step, Apps: map[string]Now{}}
	n := int(span / step)
	from := v.To - int64(n)*step
	cpu, mem := newBuckets(n), newBuckets(n)

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.samples {
		if s.at < from || s.at >= v.To {
			continue
		}
		u, found := s.host, true
		if app != "" {
			u, found = s.app(app)
		}
		if found {
			i := int((s.at - from) / step)
			cpu.add(i, u.cpu)
			mem.add(i, float64(u.mem))
		}
	}
	v.CPU, v.Mem = cpu.series(), mem.series()
	if len(m.samples) > 0 {
		last := m.samples[len(m.samples)-1]
		v.Host = last.host.now()
		for _, a := range last.apps {
			v.Apps[a.name] = a.now()
		}
	}
	return v
}

func (s sample) app(name string) (usage, bool) {
	for _, a := range s.apps {
		if a.name == name {
			return a.usage, true
		}
	}
	return usage{}, false
}

func (u usage) now() Now {
	n := Now{Mem: u.mem}
	if !math.IsNaN(u.cpu) {
		n.CPU = &u.cpu
	}
	return n
}

// buckets averages the samples that fall into the same point of a chart, and
// keeps the real peak, which an average would hide.
type buckets struct {
	sums   []float64
	counts []int
	peak   float64
}

func newBuckets(n int) *buckets {
	return &buckets{sums: make([]float64, n), counts: make([]int, n)}
}

func (b *buckets) add(i int, v float64) {
	if math.IsNaN(v) {
		return
	}
	b.sums[i] += v
	b.counts[i]++
	b.peak = max(b.peak, v)
}

func (b *buckets) series() Series {
	s := Series{Points: make([]*float64, len(b.sums))}
	total, count := 0.0, 0
	for i, n := range b.counts {
		if n == 0 {
			continue
		}
		v := b.sums[i] / float64(n)
		s.Points[i] = &v
		total, count = total+b.sums[i], count+n
	}
	if count > 0 {
		average := total / float64(count)
		s.Average, s.Peak = &average, &b.peak
	}
	return s
}

// parseCPU reads the first line of /proc/stat:
// cpu user nice system idle iowait irq softirq steal guest guest_nice
func parseCPU(fields []string) (t cpuTime) {
	for i, f := range fields {
		v, err := strconv.ParseUint(f, 10, 64)
		if err != nil || i > 7 { // guest time is already part of user time
			break
		}
		t.total += v
		if i != 3 && i != 4 {
			t.busy += v
		}
	}
	return t
}

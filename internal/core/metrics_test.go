package core

import (
	"math"
	"strings"
	"testing"
)

func TestParseCPU(t *testing.T) {
	got := parseCPU(strings.Fields("100 5 45 800 50 0 10 2 99 99"))
	if got != (cpuTime{busy: 162, total: 1012}) {
		t.Fatalf("got %+v", got)
	}
}

func TestMetricsView(t *testing.T) {
	const now = 1_800_000_000
	m := &Metrics{}
	add := func(ago int64, cpu float64, blog *usage) {
		s := sample{at: now - ago, host: usage{cpu, 1000}}
		if blog != nil {
			s.apps = []appUsage{{"blog", *blog}}
		}
		m.samples = append(m.samples, s)
	}
	add(7200, 99, nil) // before the range
	add(600, math.NaN(), nil)
	add(90, 10, &usage{4, 70})
	add(0, 30, &usage{math.NaN(), 90})

	v := m.view("", 60, now)
	if len(v.CPU.Points) != 120 || v.Step != 30 || v.To <= now {
		t.Fatalf("got %d points, step %d, to %d", len(v.CPU.Points), v.Step, v.To)
	}
	if p := v.CPU.Points[119]; p == nil || *p != 30 {
		t.Errorf("the newest point is %v", p)
	}
	if v.CPU.Points[0] != nil || *v.CPU.Average != 20 || *v.CPU.Peak != 30 {
		t.Errorf("cpu: %+v", v.CPU)
	}
	if v.Apps["blog"].CPU != nil || v.Apps["blog"].Mem != 90 {
		t.Errorf("blog now: %+v", v.Apps["blog"])
	}

	// over a day several samples share a point, and the peak survives
	v = m.view("blog", 1440, now)
	if v.Step != 720 || *v.CPU.Average != 4 || *v.Mem.Average != 80 || *v.Mem.Peak != 90 {
		t.Errorf("blog: step %d, %+v %+v", v.Step, v.CPU, v.Mem)
	}
	if v = m.view("none", 60, now); v.CPU.Average != nil || v.Mem.Points[119] != nil {
		t.Errorf("an unknown app has data: %+v", v)
	}
}

//go:build !linux

package core

// The server side only runs on Linux. These keep the client compiling.
func memory() (total, available, swap int64) { return }
func disk(path string) (total, free int64)   { return }
func hostCPU() (t cpuTime)                   { return }

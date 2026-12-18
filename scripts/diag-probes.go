//go:build ignore

package main

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"syscall"
	"time"
)

func cpu() time.Duration {
	var u syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

var sink int

func allocs() {
	for round := range 160 {
		m := make(map[int][]byte, 4096)
		for i := range 20000 {
			b := make([]byte, 64)
			b[0] = byte(i + round)
			m[i%4096] = b
		}
		sink += len(m)
	}
}
func sorts() {
	for round := range 160 {
		keys := make([]int, 0, 50000)
		for i := range 50000 {
			keys = append(keys, (i*7919+round)%100003)
		}
		slices.Sort(keys)
		sink += keys[0]
	}
}
func hashes() {
	for round := range 160 {
		h := sha256.New()
		for k := range 20000 {
			h.Write([]byte{byte(k), byte(k >> 8)})
		}
		sink += int(h.Sum(nil)[0]) + round
	}
}

// pointer chasing over a 64 MB table (memory latency)
func chase() {
	n := 1 << 23
	t := make([]int32, n)
	for i := range t {
		t[i] = int32((i*1103515245 + 12345) & (n - 1))
	}
	p := int32(0)
	for range 40_000_000 {
		p = t[p]
	}
	sink += int(p)
}

// integer/branch heavy loop (interpreter-like)
func branchy() {
	x := uint32(1)
	s := 0
	for i := range 400_000_000 {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		if x&3 == 0 {
			s += i
		} else if x&3 == 1 {
			s -= int(x)
		}
	}
	sink += s
}

func main() {
	for _, f := range []struct {
		n string
		f func()
	}{{"alloc", allocs}, {"sort", sorts}, {"sha", hashes}, {"chase", chase}, {"branchy", branchy}} {
		best := time.Duration(1 << 62)
		for range 3 {
			s := cpu()
			f.f()
			best = min(best, cpu()-s)
		}
		fmt.Printf("%s=%.3f ", f.n, best.Seconds())
	}
	fmt.Println()
}

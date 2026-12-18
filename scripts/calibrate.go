//go:build ignore

// calibrate prints the CPU seconds of a fixed workload (allocating small
// buffers into maps, what Go tests spend their time on), the best of three
// runs. scripts/test-budget.py scales the time budgets by this figure against
// the one recorded when they were set, so a slower or busier machine (GitHub's
// runners are four CPU generations, up to 2x apart) does not fail them and a
// faster one does not hide a slowdown. Measured on eight runners, this
// workload predicts the CPU of the test binaries within 2 to 5 %. The sort and
// hash loops this file had before were dominated by branch misprediction and
// predicted them within 8 to 10 %, and are gone.
//
//	go run scripts/calibrate.go
package main

import (
	"fmt"
	"os"
	"syscall"
	"time"
)

func cpu() time.Duration {
	var u syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

var sink int

func work() {
	for round := range 480 {
		m := make(map[int][]byte, 4096)
		for i := range 20000 {
			b := make([]byte, 64)
			b[0] = byte(i + round)
			m[i%4096] = b
		}
		sink += len(m)
	}
}

func main() {
	best := time.Duration(1 << 62)
	rounds := 3
	if len(os.Args) > 1 && os.Args[1] == "1" { // scripts/cpu-exec.py: one quick round
		rounds = 1
	}
	for range rounds {
		start := cpu()
		work()
		best = min(best, cpu()-start)
	}
	fmt.Printf("%.3f\n", best.Seconds())
}

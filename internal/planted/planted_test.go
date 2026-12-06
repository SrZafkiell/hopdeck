package planted

import (
	"sync"
	"testing"
)

// A test that fails: the run must fail.
func TestPlantedFailure(t *testing.T) {
	t.Fatal("a planted failure: this test must fail")
}

// Two goroutines write one variable without a lock: the race detector must fail the run.
func TestPlantedRace(t *testing.T) {
	counter := 0
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			counter = Count(counter)
		}()
	}
	wg.Wait()
	_ = counter
}

package tcppc

import (
	"sync"
	"testing"
)

func TestSessionCounter(t *testing.T) {
	c := NewSessionCounter()
	if got := c.count(); got != 0 {
		t.Fatalf("initial count = %d, want 0", got)
	}

	const n = 100
	var wg sync.WaitGroup

	for range n {
		wg.Go(c.inc)
	}
	wg.Wait()
	if got := c.count(); got != n {
		t.Errorf("count after inc = %d, want %d", got, n)
	}

	for range n - 1 {
		wg.Go(c.dec)
	}
	wg.Wait()
	if got := c.count(); got != 1 {
		t.Errorf("count after dec = %d, want 1", got)
	}
}

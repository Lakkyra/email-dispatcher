package dispatcher

import (
	"testing"
	"time"
)

func TestComputeBackoff(t *testing.T) {
	d1 := ComputeBackoff(1)
	if d1 < 10*time.Second || d1 > 13*time.Second {
		t.Errorf("attempt 1 backoff out of expected range [10s, 13s], got %v", d1)
	}

	d2 := ComputeBackoff(2)
	if d2 < 20*time.Second || d2 > 23*time.Second {
		t.Errorf("attempt 2 backoff out of expected range [20s, 23s], got %v", d2)
	}

	d3 := ComputeBackoff(3)
	if d3 < 40*time.Second || d3 > 43*time.Second {
		t.Errorf("attempt 3 backoff out of expected range [40s, 43s], got %v", d3)
	}
}

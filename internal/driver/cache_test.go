package driver_test

import (
	"strconv"
	"testing"

	"github.com/Supporterino/tarn/internal/driver"
)

// scenario: Capacity 500
func TestNewCacheCapacity500(t *testing.T) {
	c := driver.NewCache()
	for i := range 501 {
		c.Add(strconv.Itoa(i), i)
	}
	if got := c.Len(); got != 500 {
		t.Errorf("Len() after 501 adds = %d, want 500", got)
	}
	if c.Contains("0") {
		t.Errorf("Contains(%q) = true after eviction, want false", "0")
	}
	if !c.Contains("500") {
		t.Errorf("Contains(%q) = false, want true", "500")
	}
}

// scenario: Independent caches
func TestNewCacheIndependent(t *testing.T) {
	a, b := driver.NewCache(), driver.NewCache()
	a.Add("k", 1)
	if b.Contains("k") {
		t.Error("second NewCache() contains key added to the first, want independent caches")
	}
}

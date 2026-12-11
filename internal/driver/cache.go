package driver

import (
	lru "github.com/hashicorp/golang-lru/v2"
)

// maxCacheEntries is the size of the shared cache, bin/democratic-csi's `max: 500`.
const maxCacheEntries = 500

// NewCache returns a new LRU cache holding at most 500 entries, like bin/democratic-csi's
// `new LRU({ max: 500 })`. Each call returns an independent cache.
func NewCache() *lru.Cache[string, any] {
	c, err := lru.New[string, any](maxCacheEntries)
	if err != nil {
		// lru.New fails only for a size <= 0, which maxCacheEntries never is.
		panic("driver: creating LRU cache: " + err.Error())
	}
	return c
}

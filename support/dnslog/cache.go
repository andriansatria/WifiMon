package dnslog

import (
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// Cache keeps upstream answers in memory for their record TTL, clamped to [MinTTL, MaxTTL].
// NXDOMAIN and empty answers are kept for at most NegTTL. A nil *Cache caches nothing.
type Cache struct {
	MaxEntries int
	MinTTL     time.Duration
	MaxTTL     time.Duration
	NegTTL     time.Duration
	Now        func() time.Time

	mu      sync.Mutex
	entries map[cacheKey]cacheEntry
}

type cacheKey struct {
	name   string
	qtype  uint16
	qclass uint16
	do     bool
}

type cacheEntry struct {
	msg     *dns.Msg
	stored  time.Time
	expires time.Time
}

// NewCache returns a cache, or nil (no caching) when maxEntries is not positive.
func NewCache(maxEntries int, minTTL, maxTTL, negTTL time.Duration) *Cache {
	if maxEntries <= 0 {
		return nil
	}
	return &Cache{MaxEntries: maxEntries, MinTTL: minTTL, MaxTTL: maxTTL, NegTTL: negTTL}
}

// Get returns a copy of the cached answer for req with its TTLs counted down, or nil.
func (c *Cache) Get(req *dns.Msg) *dns.Msg {
	key, ok := keyFor(req)
	if c == nil || !ok {
		return nil
	}
	now := c.now()

	c.mu.Lock()
	e, found := c.entries[key]
	if found && !now.Before(e.expires) {
		delete(c.entries, key)
		found = false
	}
	c.mu.Unlock()
	if !found {
		return nil
	}

	resp := e.msg.Copy()
	resp.Id = req.Id
	elapsed := uint32(now.Sub(e.stored) / time.Second)
	for _, section := range [][]dns.RR{resp.Answer, resp.Ns, resp.Extra} {
		for _, rr := range section {
			if rr.Header().Rrtype == dns.TypeOPT {
				continue
			}
			if rr.Header().Ttl > elapsed {
				rr.Header().Ttl -= elapsed
			} else {
				rr.Header().Ttl = 0
			}
		}
	}
	return resp
}

// Put stores resp as the answer to req when it is cacheable.
func (c *Cache) Put(req, resp *dns.Msg) {
	key, ok := keyFor(req)
	if c == nil || !ok || resp == nil || resp.Truncated {
		return
	}
	ttl, ok := c.ttlFor(resp)
	if !ok || ttl <= 0 {
		return
	}
	now := c.now()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[cacheKey]cacheEntry)
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.MaxEntries {
		c.evict(now)
	}
	c.entries[key] = cacheEntry{msg: resp.Copy(), stored: now, expires: now.Add(ttl)}
}

// Len reports how many answers are cached, expired ones included until they are touched.
func (c *Cache) Len() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func (c *Cache) ttlFor(resp *dns.Msg) (time.Duration, bool) {
	negative := resp.Rcode == dns.RcodeNameError || (resp.Rcode == dns.RcodeSuccess && len(resp.Answer) == 0)
	if resp.Rcode != dns.RcodeSuccess && resp.Rcode != dns.RcodeNameError {
		return 0, false
	}

	if negative {
		ttl := c.NegTTL
		for _, rr := range resp.Ns {
			if soa, ok := rr.(*dns.SOA); ok {
				if d := time.Duration(min(soa.Hdr.Ttl, soa.Minttl)) * time.Second; d < ttl {
					ttl = d
				}
			}
		}
		return ttl, true
	}

	lowest := uint32(0)
	for i, rr := range resp.Answer {
		if i == 0 || rr.Header().Ttl < lowest {
			lowest = rr.Header().Ttl
		}
	}
	ttl := time.Duration(lowest) * time.Second
	ttl = max(ttl, c.MinTTL)
	if c.MaxTTL > 0 {
		ttl = min(ttl, c.MaxTTL)
	}
	return ttl, true
}

// evict drops expired answers, then the one closest to expiring if the cache is still full.
func (c *Cache) evict(now time.Time) {
	var soonest cacheKey
	var soonestAt time.Time
	for k, e := range c.entries {
		if !now.Before(e.expires) {
			delete(c.entries, k)
			continue
		}
		if soonestAt.IsZero() || e.expires.Before(soonestAt) {
			soonest, soonestAt = k, e.expires
		}
	}
	if len(c.entries) >= c.MaxEntries && !soonestAt.IsZero() {
		delete(c.entries, soonest)
	}
}

func (c *Cache) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func keyFor(req *dns.Msg) (cacheKey, bool) {
	if req == nil || len(req.Question) != 1 || req.Opcode != dns.OpcodeQuery {
		return cacheKey{}, false
	}
	q := req.Question[0]
	do := false
	if opt := req.IsEdns0(); opt != nil {
		do = opt.Do()
	}
	return cacheKey{name: strings.ToLower(q.Name), qtype: q.Qtype, qclass: q.Qclass, do: do}, true
}

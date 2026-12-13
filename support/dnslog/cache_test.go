package dnslog

import (
	"context"
	"net"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock               { return &clock{t: time.Date(2026, 12, 13, 20, 0, 0, 0, time.UTC)} }
func testCache(size int, c *clock) *Cache {
	cache := NewCache(size, 10*time.Second, time.Hour, 30*time.Second)
	cache.Now = c.now
	return cache
}

func question(name string) *dns.Msg {
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), dns.TypeA)
	return m
}

func TestCacheServesUntilTTLAndCountsDown(t *testing.T) {
	c := newClock()
	cache := testCache(10, c)
	req := question("example.com")
	cache.Put(req, answerTTL(req, 120))

	c.add(50 * time.Second)
	again := question("EXAMPLE.com")
	got := cache.Get(again)
	if got == nil {
		t.Fatal("want cached answer")
	}
	if got.Id != again.Id {
		t.Errorf("answer id %d, want request id %d", got.Id, again.Id)
	}
	if ttl := got.Answer[0].Header().Ttl; ttl != 70 {
		t.Errorf("ttl %d, want 70", ttl)
	}

	c.add(71 * time.Second)
	if cache.Get(req) != nil {
		t.Error("answer should have expired")
	}
}

func TestCacheClampsTTL(t *testing.T) {
	c := newClock()
	cache := testCache(10, c)

	short := question("short.example")
	cache.Put(short, answerTTL(short, 1))
	c.add(5 * time.Second)
	if cache.Get(short) == nil {
		t.Error("1s TTL should be raised to the 10s minimum")
	}

	long := question("long.example")
	cache.Put(long, answerTTL(long, 86400))
	c.add(time.Hour)
	if cache.Get(long) != nil {
		t.Error("1 day TTL should be capped at 1 hour")
	}
}

func TestCacheNegativeAnswers(t *testing.T) {
	c := newClock()
	cache := testCache(10, c)

	req := question("missing.example")
	nx := new(dns.Msg)
	nx.SetRcode(req, dns.RcodeNameError)
	soa, _ := dns.NewRR("example. 300 IN SOA ns.example. host.example. 1 7200 900 1209600 5")
	nx.Ns = append(nx.Ns, soa)
	cache.Put(req, nx)

	c.add(4 * time.Second)
	if got := cache.Get(req); got == nil || got.Rcode != dns.RcodeNameError {
		t.Fatal("want cached NXDOMAIN")
	}
	c.add(2 * time.Second)
	if cache.Get(req) != nil {
		t.Error("NXDOMAIN should follow the 5s SOA minimum")
	}

	bad := question("broken.example")
	fail := new(dns.Msg)
	fail.SetRcode(bad, dns.RcodeServerFailure)
	cache.Put(bad, fail)
	if cache.Get(bad) != nil {
		t.Error("SERVFAIL must not be cached")
	}
}

func TestCacheSizeLimit(t *testing.T) {
	c := newClock()
	cache := testCache(2, c)
	for i, name := range []string{"a.example", "b.example", "c.example"} {
		req := question(name)
		cache.Put(req, answerTTL(req, uint32(100+i*100)))
	}
	if n := cache.Len(); n != 2 {
		t.Fatalf("cache holds %d answers, want 2", n)
	}
	if cache.Get(question("a.example")) != nil {
		t.Error("the answer closest to expiring should be evicted")
	}
	if cache.Get(question("c.example")) == nil {
		t.Error("newest answer should be kept")
	}
}

func TestNilCacheIsOff(t *testing.T) {
	var cache *Cache = NewCache(0, 0, 0, 0)
	req := question("example.com")
	cache.Put(req, answerTTL(req, 60))
	if cache.Get(req) != nil || cache.Len() != 0 {
		t.Error("size 0 should disable the cache")
	}
}

func TestServerAnswersRepeatsFromCacheAndStillRecordsThem(t *testing.T) {
	var asked atomic.Int32
	upstream := startUpstreamWith(t, func(w dns.ResponseWriter, r *dns.Msg) {
		asked.Add(1)
		_ = w.WriteMsg(answerTTL(r, 300))
	})

	buf := NewBuffer(10)
	listen := runServer(t, &Server{Upstreams: []string{upstream}, Cache: NewCache(100, 10*time.Second, time.Hour, 30*time.Second), Buffer: buf})

	for range 2 {
		if resp := ask(t, listen, "youtube.com"); len(resp.Answer) != 1 {
			t.Fatalf("want 1 answer, got %d", len(resp.Answer))
		}
	}

	if n := asked.Load(); n != 1 {
		t.Errorf("upstream asked %d times, want 1", n)
	}
	got, _ := buf.Drain()
	if len(got) != 2 {
		t.Errorf("site history has %d entries, want 2 (cache hits are recorded too)", len(got))
	}
}

func TestServerFallsBackToNextUpstream(t *testing.T) {
	dead := freeUDPAddr(t)
	refusing := startUpstreamWith(t, func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeServerFailure)
		_ = w.WriteMsg(m)
	})
	modem := startUpstreamWith(t, func(w dns.ResponseWriter, r *dns.Msg) { _ = w.WriteMsg(answerTTL(r, 60)) })

	listen := runServer(t, &Server{Upstreams: []string{dead, refusing, modem}, Buffer: NewBuffer(10)})
	resp := ask(t, listen, "example.com")
	if resp.Rcode != dns.RcodeSuccess || len(resp.Answer) != 1 {
		t.Fatalf("want answer from the last upstream, got rcode %s with %d answers", dns.RcodeToString[resp.Rcode], len(resp.Answer))
	}
}

func TestParseUpstreams(t *testing.T) {
	got := ParseUpstreams(" 192.0.2.53, 198.51.100.53:5353 ,,192.168.1.1:53")
	want := []string{"192.0.2.53:53", "198.51.100.53:5353", "192.168.1.1:53"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseUpstreams = %v, want %v", got, want)
	}
}

func answerTTL(req *dns.Msg, ttl uint32) *dns.Msg {
	m := new(dns.Msg)
	m.SetReply(req)
	m.Answer = append(m.Answer, &dns.A{
		Hdr: dns.RR_Header{Name: req.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: ttl},
		A:   net.ParseIP("192.0.2.1"),
	})
	return m
}

func startUpstreamWith(t *testing.T, h dns.HandlerFunc) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &dns.Server{PacketConn: pc, Handler: h}
	go func() { _ = srv.ActivateAndServe() }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	return pc.LocalAddr().String()
}

func runServer(t *testing.T, srv *Server) string {
	t.Helper()
	srv.Listen = freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = srv.Run(ctx) }()
	return srv.Listen
}

func ask(t *testing.T, listen, name string) *dns.Msg {
	t.Helper()
	var lastErr error
	for range 50 {
		resp, _, err := (&dns.Client{Timeout: 3 * time.Second}).Exchange(question(name), listen)
		if err == nil {
			return resp
		}
		lastErr = err
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("query %s failed: %v", name, lastErr)
	return nil
}

func freeUDPAddr(t *testing.T) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := pc.LocalAddr().String()
	_ = pc.Close()
	return addr
}

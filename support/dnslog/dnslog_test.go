package dnslog

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestServerForwardsAndRecords(t *testing.T) {
	upstream := startUpstream(t)

	listen := freeAddr(t)
	buf := NewBuffer(10)
	srv := &Server{Listen: listen, Upstreams: []string{upstream}, Buffer: buf}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Run(ctx) }()

	var resp *dns.Msg
	var err error
	for range 50 {
		m := new(dns.Msg)
		m.SetQuestion("Example.COM.", dns.TypeA)
		resp, _, err = (&dns.Client{Timeout: time.Second}).Exchange(m, listen)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}
	if len(resp.Answer) != 1 {
		t.Fatalf("want 1 answer, got %d", len(resp.Answer))
	}

	got, dropped := buf.Drain()
	if dropped != 0 || len(got) != 1 {
		t.Fatalf("want 1 recorded query, got %d (dropped %d)", len(got), dropped)
	}
	if got[0].Domain != "example.com" || got[0].Type != "A" || got[0].ClientIP != "127.0.0.1" {
		t.Errorf("unexpected record %+v", got[0])
	}
}

func TestInteresting(t *testing.T) {
	for domain, want := range map[string]bool{
		"youtube.com":            true,
		"1.0.0.127.in-addr.arpa": false,
		"wpad":                   false,
		"printer.local":          false,
		"":                       false,
		"i.ytimg.com":            true,
	} {
		if got := Interesting(domain); got != want {
			t.Errorf("Interesting(%q) = %v, want %v", domain, got, want)
		}
	}
}

func startUpstream(t *testing.T) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(r)
		rr, _ := dns.NewRR(r.Question[0].Name + " 60 IN A 192.0.2.1")
		m.Answer = append(m.Answer, rr)
		_ = w.WriteMsg(m)
	})}
	go func() { _ = srv.ActivateAndServe() }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	return pc.LocalAddr().String()
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

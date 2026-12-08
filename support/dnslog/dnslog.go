// Package dnslog is a small forwarding DNS server that records which client asked for which name.
package dnslog

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// Query is one recorded lookup.
type Query struct {
	At       time.Time
	ClientIP string
	Domain   string
	Type     string
}

// Buffer collects queries in memory until a flush writes them to the database.
type Buffer struct {
	ch      chan Query
	mu      sync.Mutex
	dropped int
}

// NewBuffer returns a buffer that keeps at most size unflushed lookups.
func NewBuffer(size int) *Buffer {
	return &Buffer{ch: make(chan Query, size)}
}

// Record keeps the query unless the buffer is full; DNS answers never wait on the database...
func (b *Buffer) Record(q Query) {
	select {
	case b.ch <- q:
	default:
		b.mu.Lock()
		b.dropped++
		b.mu.Unlock()
	}
}

// Drain returns every buffered query and how many were dropped since the last drain.
func (b *Buffer) Drain() ([]Query, int) {
	var out []Query
	for {
		select {
		case q := <-b.ch:
			out = append(out, q)
		default:
			b.mu.Lock()
			dropped := b.dropped
			b.dropped = 0
			b.mu.Unlock()
			return out, dropped
		}
	}
}

// Server forwards every query to Upstream and records the asked name.
type Server struct {
	Listen   string
	Upstream string
	Buffer   *Buffer
	Now      func() time.Time
}

// Run serves UDP and TCP until ctx ends.
func (s *Server) Run(ctx context.Context) error {
	handler := dns.HandlerFunc(s.handle)
	servers := []*dns.Server{
		{Addr: s.Listen, Net: "udp", Handler: handler},
		{Addr: s.Listen, Net: "tcp", Handler: handler},
	}

	errs := make(chan error, len(servers))
	for _, srv := range servers {
		go func() { errs <- srv.ListenAndServe() }()
	}

	select {
	case <-ctx.Done():
	case err := <-errs:
		for _, srv := range servers {
			_ = srv.Shutdown()
		}
		return err
	}

	for _, srv := range servers {
		_ = srv.Shutdown()
	}
	return nil
}

func (s *Server) handle(w dns.ResponseWriter, req *dns.Msg) {
	if len(req.Question) > 0 {
		q := req.Question[0]
		if domain := Normalize(q.Name); Interesting(domain) {
			s.Buffer.Record(Query{
				At:       s.now(),
				ClientIP: clientIP(w.RemoteAddr()),
				Domain:   domain,
				Type:     dns.TypeToString[q.Qtype],
			})
		}
	}

	resp, err := s.forward(req, w.RemoteAddr().Network())
	if err != nil {
		slog.Debug("dns forward failed", "error", err)
		fail := new(dns.Msg)
		fail.SetRcode(req, dns.RcodeServerFailure)
		_ = w.WriteMsg(fail)
		return
	}
	_ = w.WriteMsg(resp)
}

func (s *Server) forward(req *dns.Msg, network string) (*dns.Msg, error) {
	c := &dns.Client{Net: "udp", Timeout: 4 * time.Second}
	if network == "tcp" {
		c.Net = "tcp"
	}

	resp, _, err := c.Exchange(req, s.Upstream)
	if err == nil && resp.Truncated && c.Net == "udp" {
		c.Net = "tcp"
		resp, _, err = c.Exchange(req, s.Upstream)
	}
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, errors.New("dnslog: empty upstream answer")
	}
	return resp, nil
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func clientIP(addr net.Addr) string {
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}

// Normalize lowercases a query name and drops the trailing root dot.
func Normalize(name string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
}

// Interesting skips reverse lookups and single-label or local names, which aren't sites.
func Interesting(domain string) bool {
	switch {
	case domain == "" || !strings.Contains(domain, "."):
		return false
	case strings.HasSuffix(domain, ".arpa"), strings.HasSuffix(domain, ".local"), strings.HasSuffix(domain, ".lan"), strings.HasSuffix(domain, ".home"):
		return false
	}
	return true
}

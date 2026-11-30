package servers

import (
	"context"
	"net"
	"testing"
	"time"
)

type stubConn struct{ net.Conn }

func (stubConn) Close() error                       { return nil }
func (stubConn) Read([]byte) (int, error)           { return 0, net.ErrClosed }
func (stubConn) Write([]byte) (int, error)          { return 0, net.ErrClosed }
func (stubConn) LocalAddr() net.Addr                { return nil }
func (stubConn) RemoteAddr() net.Addr               { return nil }
func (stubConn) SetDeadline(time.Time) error        { return nil }
func (stubConn) SetReadDeadline(time.Time) error    { return nil }
func (stubConn) SetWriteDeadline(time.Time) error   { return nil }

func TestProbeSuccessSetsRealLatency(t *testing.T) {
	lookup := func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("203.0.113.10")}, nil
	}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "203.0.113.10:56002" {
			t.Fatalf("addr %s", address)
		}
		select {
		case <-time.After(25 * time.Millisecond):
			return stubConn{}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	r := Probe(context.Background(), "vpn.example.com", []int{56002}, time.Second, lookup, dial)
	if !r.Reachable || r.LatencyMS == nil || *r.LatencyMS < 20 {
		t.Fatalf("%+v", r)
	}
	if r.ResolvedAddrs[0] != "203.0.113.10" || r.Method != "tcp/56002" {
		t.Fatalf("%+v", r)
	}
}

func TestProbeTimeoutHasNoFakeLatency(t *testing.T) {
	lookup := func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("203.0.113.10")}, nil
	}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	r := Probe(context.Background(), "vpn.example.com", []int{56002}, 30*time.Millisecond, lookup, dial)
	if r.Reachable || r.LatencyMS != nil {
		t.Fatalf("must not invent latency: %+v", r)
	}
	if r.Error == "" {
		t.Fatal("expected error")
	}
}

func TestProbeRefusedStillCountsAsReachable(t *testing.T) {
	lookup := func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("203.0.113.10")}, nil
	}
	dial := func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: mockRefused{}}
	}
	r := Probe(context.Background(), "h", []int{56002}, time.Second, lookup, dial)
	if !r.Reachable || r.LatencyMS == nil {
		t.Fatalf("%+v", r)
	}
	if r.Method != "tcp-refused/56002" {
		t.Fatalf("%+v", r)
	}
}

type mockRefused struct{}

func (mockRefused) Error() string { return "connection refused" }

func TestProbeResolveFailure(t *testing.T) {
	lookup := func(context.Context, string) ([]net.IP, error) {
		return nil, context.DeadlineExceeded
	}
	r := Probe(context.Background(), "nope.invalid", []int{56002}, time.Second, lookup, nil)
	if r.Reachable || r.LatencyMS != nil || r.Error == "" {
		t.Fatalf("%+v", r)
	}
}

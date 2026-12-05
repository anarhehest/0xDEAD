package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/anarhehest/0xDEAD/pkg/dead"
)

const (
	// idleTimeout is the maximum silence allowed from a client before
	// the server drops the connection. Prevents goroutine and fd leaks.
	idleTimeout = 30 * time.Second
)

var quotes = []string{
	"There is no place like 127.0.0.1",
	"0xDEAD beef is better than raw packets.",
	"To err is human; to really foul things up requires root.",
}

// registry tracks live connections and the handler goroutines serving
// them, so shutdown can wait for in-flight requests and force-close
// stragglers after a grace period.
type registry struct {
	mu   sync.Mutex
	live map[net.Conn]struct{}
	wg   sync.WaitGroup
}

func newRegistry() *registry {
	return &registry{live: make(map[net.Conn]struct{})}
}

// add registers a connection and bumps the WaitGroup. Call before
// spawning the handler goroutine; pair with remove via defer.
func (r *registry) add(conn net.Conn) {
	r.wg.Add(1)
	r.mu.Lock()
	r.live[conn] = struct{}{}
	r.mu.Unlock()
}

// remove unregisters the connection and signals the WaitGroup.
func (r *registry) remove(conn net.Conn) {
	r.mu.Lock()
	delete(r.live, conn)
	r.mu.Unlock()
	r.wg.Done()
}

// drain waits up to grace for handlers to finish on their own, then
// force-closes the remaining connections so blocked ReadPacket calls
// unblock and their handlers can return.
func (r *registry) drain(grace time.Duration) {
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return
	case <-time.After(grace):
	}

	r.mu.Lock()
	n := len(r.live)
	for conn := range r.live {
		_ = conn.Close()
	}
	r.mu.Unlock()

	if n > 0 {
		log.Printf("[*] drain: force-closed %d connection(s) after %v", n, grace)
	}
	<-done
}

// connLimiter caps total concurrent connections and concurrent
// connections per remote IP.
type connLimiter struct {
	total    chan struct{}
	perIPMax int
	mu       sync.Mutex
	perIP    map[string]int
}

func newConnLimiter(total, perIPMax int) *connLimiter {
	return &connLimiter{
		total:    make(chan struct{}, total),
		perIPMax: perIPMax,
		perIP:    make(map[string]int),
	}
}

func (l *connLimiter) acquire(ip string) bool {
	select {
	case l.total <- struct{}{}:
	default:
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.perIP[ip] >= l.perIPMax {
		<-l.total
		return false
	}
	l.perIP[ip]++
	return true
}

func (l *connLimiter) release(ip string) {
	l.mu.Lock()
	if l.perIP[ip] <= 1 {
		delete(l.perIP, ip)
	} else {
		l.perIP[ip]--
	}
	l.mu.Unlock()
	<-l.total
}

var (
	rejectedTotal atomic.Uint64
	lastRejectLog atomic.Int64
)

func logReject(ip, reason string) {
	rejectedTotal.Add(1)
	now := time.Now().UnixNano()
	last := lastRejectLog.Load()
	if now-last < int64(time.Second) {
		return
	}
	if lastRejectLog.CompareAndSwap(last, now) {
		log.Printf("[!] rejected %s: %s (total rejected: %d)",
			ip, reason, rejectedTotal.Load())
	}
}

func remoteIP(conn net.Conn) string {
	host, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil {
		return conn.RemoteAddr().String()
	}
	return host
}

func handleClient(conn net.Conn, limiter *connLimiter, ip string) {
	defer conn.Close()
	defer limiter.release(ip)
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[!] panic in handleClient (%s): %v", conn.RemoteAddr(), r)
		}
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(idleTimeout))

		op, payload, err := dead.ReadPacket(conn)
		if err != nil {
			var ne net.Error
			switch {
			case errors.As(err, &ne) && ne.Timeout():
				log.Printf("[*] %s: idle timeout", conn.RemoteAddr())
			case errors.Is(err, io.EOF), errors.Is(err, syscall.ECONNRESET):
				// Normal termination: peer closed or reset without 0xFF.
			default:
				log.Printf("[!] %s: read error: %v", conn.RemoteAddr(), err)
			}
			return
		}

		var respOp uint8
		var respData []byte

		switch op {
		case dead.OpPing:
			respOp = dead.OpPong
			respData = []byte("ALIVE")
		case dead.OpEcho:
			respOp = dead.OpEcho
			respData = make([]byte, len(payload))
			for i := range payload {
				respData[i] = payload[len(payload)-1-i]
			}
		case dead.OpFortune:
			respOp = dead.OpFortune
			respData = []byte(quotes[rand.Intn(len(quotes))])
		case dead.OpBye:
			log.Printf("[*] %s: client sent 0xFF (RIP); closing", conn.RemoteAddr())
			return
		default:
			respOp = dead.OpError
			respData = dead.EncodeError(dead.ErrUnknownOpcode, dead.ErrUnknownOpcode.String())
		}

		_ = conn.SetWriteDeadline(time.Now().Add(idleTimeout))
		if err := dead.WritePacket(conn, respOp, respData); err != nil {
			log.Printf("[!] %s: write error: %v", conn.RemoteAddr(), err)
			return
		}
	}
}

func main() {
	addr := flag.String("addr", fmt.Sprintf("127.0.0.1:%d", dead.DefaultPort), "Listen address")
	maxConns := flag.Int("max-conns", 256, "Max concurrent connections")
	maxConnsPerIP := flag.Int("max-conns-per-ip", 8, "Max concurrent connections per IP")
	gracePeriod := flag.Duration("grace", 2*time.Second, "Grace period for in-flight requests on shutdown")
	flag.Parse()

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	limiter := newConnLimiter(*maxConns, *maxConnsPerIP)
	reg := newRegistry()

	log.Printf("[*] 0xDEAD server (v%d) listening on %s (max %d conns, %d per IP)",
		dead.Version, *addr, *maxConns, *maxConnsPerIP)

	go func() {
		<-ctx.Done()
		log.Printf("[*] shutdown: signal received; closing listener")
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				reg.drain(*gracePeriod)
				log.Printf("[*] server stopped cleanly")
				return
			}
			log.Printf("accept: %v", err)
			time.Sleep(50 * time.Millisecond)
			continue
		}

		ip := remoteIP(conn)
		if !limiter.acquire(ip) {
			logReject(ip, "connection limit")
			conn.Close()
			continue
		}

		reg.add(conn)
		go func() {
			defer reg.remove(conn)
			handleClient(conn, limiter, ip)
		}()
	}
}

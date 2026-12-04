package main

import (
	"dead/pkg/dead"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"time"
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

func handleClient(conn net.Conn) {
	defer conn.Close()
	log.Printf("[+] connection from %s", conn.RemoteAddr())

	for {
		// Each iteration is one request/response. Deadlines are refreshed
		// per step so that a slow response does not eat the next read's
		// budget, and an idle client is dropped after idleTimeout.
		_ = conn.SetReadDeadline(time.Now().Add(idleTimeout))

		op, payload, err := dead.ReadPacket(conn)
		if err != nil {
			var ne net.Error
			switch {
			case errors.As(err, &ne) && ne.Timeout():
				log.Printf("[*] %s: idle timeout", conn.RemoteAddr())
			case errors.Is(err, io.EOF):
				// Normal termination: peer closed without 0xFF.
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
			respData = []byte("UNKNOWN_OPCODE")
		}

		_ = conn.SetWriteDeadline(time.Now().Add(idleTimeout))
		if err := dead.WritePacket(conn, respOp, respData); err != nil {
			log.Printf("[!] %s: write error: %v", conn.RemoteAddr(), err)
			return
		}
	}
}

func main() {
	// Derive the port from the shared constant so client and server
	// cannot drift if DefaultPort changes.
	addr := flag.String("addr", fmt.Sprintf("127.0.0.1:%d", dead.DefaultPort), "Listen address")
	flag.Parse()
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	log.Printf("[*] 0xDEAD server listening on %s", *addr)
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("accept: %v", err)
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go handleClient(conn)
	}
}

package main

import (
	"dead/pkg/dead"
	"fmt"
	"io"
	"math/rand"
	"net"
)

var quotes = []string{
	"There is no place like 127.0.0.1",
	"0xDEAD beef is better than raw packets.",
	"To err is human; to really foul things up requires root.",
}

func handleClient(conn net.Conn) {
	defer conn.Close()
	fmt.Printf("[+] connection from %s\n", conn.RemoteAddr())

	for {
		op, payload, err := dead.ReadPacket(conn)
		if err != nil {
			if err != io.EOF {
				fmt.Println("[!] error:", err)
			}
			break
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
			fmt.Println("[*] client set 0xFF (RIP); closing")
			return
		default:
			respOp = dead.OpError
			respData = []byte("UNKNOWN_OPCODE")
		}

		if err := dead.WritePacket(conn, respOp, respData); err != nil {
			fmt.Println("[!] write error:", err)
			break
		}
	}
}

func main() {
	addr := fmt.Sprintf("127.0.0.1:%d", dead.DefaultPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		panic(err)
	}
	defer ln.Close()

	fmt.Printf("[*] 0xDEAD server listening on %s...\n", addr)
	for {
		conn, err := ln.Accept()
		if err != nil {
			continue
		}
		go handleClient(conn)
	}
}

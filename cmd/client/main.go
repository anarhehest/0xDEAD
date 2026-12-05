package main

import (
	"bufio"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/anarhehest/0xDEAD/pkg/dead"
)

const requestTimeout = 5 * time.Second

func printHelp() {
	fmt.Println(`Available commands:
  ping              - Send 0x01 (PING) and measure RTT
  echo <text>       - Send 0x10 (ECHO) with payload and get it reversed
  fortune           - Send 0x42 (FORTUNE) to get a quote
  raw <hex> [text]  - Send custom OpCode (e.g. "raw 99 test")
  help              - Show this message
  exit / quit       - Send 0xFF (RIP) and disconnect`)
}

func executeCommand(conn net.Conn, line string, showHex bool) bool {
	parts := strings.SplitN(strings.TrimSpace(line), " ", 2)
	cmd := strings.ToLower(parts[0])
	arg := ""
	if len(parts) > 1 {
		arg = parts[1]
	}

	var op uint8
	var payload []byte

	switch cmd {
	case "":
		return true
	case "help", "?":
		printHelp()
		return true
	case "ping":
		op = dead.OpPing
	case "echo":
		op = dead.OpEcho
		payload = []byte(arg)
	case "fortune":
		op = dead.OpFortune
	case "raw":
		sub := strings.SplitN(arg, " ", 2)
		var customOp uint8
		if _, err := fmt.Sscanf(sub[0], "%x", &customOp); err != nil {
			fmt.Println("[!] invalid hex opcode; usage: raw <hex> [payload]")
			return true
		}
		op = customOp
		if len(sub) > 1 {
			payload = []byte(sub[1])
		}
	case "exit", "quit", "rip":
		_ = dead.WritePacket(conn, dead.OpBye, nil)
		fmt.Println("[*] sent 0xFF (RIP); connection closed")
		return false
	default:
		fmt.Printf("[!] unknown command %s; type 'help' for list\n", cmd)
		return true
	}

	_ = conn.SetWriteDeadline(time.Now().Add(requestTimeout))
	start := time.Now()
	if err := dead.WritePacket(conn, op, payload); err != nil {
		fmt.Println("[!] send error:", err)
		return false
	}

	_ = conn.SetReadDeadline(time.Now().Add(requestTimeout))
	respOp, respData, err := dead.ReadPacket(conn)
	rtt := time.Since(start)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			fmt.Printf("[!] receive error: timeout (no reply in %v)\n", requestTimeout)
		} else {
			fmt.Println("[!] receive error:", err)
		}
		return false
	}

	if respOp == dead.OpError {
		code, text, err := dead.DecodeError(respData)
		if err != nil {
			fmt.Printf("[!] server error: malformed payload (%d bytes)\n", len(respData))
		} else {
			fmt.Printf("[!] server error [%s]: %s\n", code, text)
		}
		return true
	}

	fmt.Printf("[OpCode: 0X%02X | %d bytes | %v]\n", respOp, len(respData), rtt.Round(time.Microsecond))
	if len(respData) > 0 {
		fmt.Printf(" Text: %s\n", string(respData))
		if showHex {
			fmt.Printf(" Hex: %s\n", hex.EncodeToString(respData))
		}
	}
	return true
}

func main() {
	host := flag.String("host", "127.0.0.1", "Target host")
	port := flag.Int("port", dead.DefaultPort, "Target port (default 57005 / 0xDEAD)")
	cmd := flag.String("cmd", "", "Run single command and exit")
	showHex := flag.Bool("hex", false, "Print payload in hex format")
	flag.Parse()

	addr := fmt.Sprintf("%s:%d", *host, *port)
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		fmt.Printf("[!] failed to connect to %s: %v\n", addr, err)
		os.Exit(1)
	}
	defer conn.Close()

	if *cmd != "" {
		if executeCommand(conn, *cmd, *showHex) {
			_ = dead.WritePacket(conn, dead.OpBye, nil)
		}
		return
	}

	fmt.Printf("connected to 0xDEAD server at %s\ntype 'help' for commands\n\n", addr)
	scanner := bufio.NewScanner(os.Stdin)
	// 128 KiB > 64 KiB payload limit + command prefix, so an echo with a
	// near-limit payload does not fail in Scanner.Err() before WritePacket
	// gets a chance to report "payload too large".
	scanner.Buffer(make([]byte, 0, 64*1024), 128*1024)

	for {
		fmt.Print("0xDEAD> ")
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				fmt.Fprintf(os.Stderr, "\n[!] input error: %v\n", err)
			} else {
				_ = dead.WritePacket(conn, dead.OpBye, nil)
				fmt.Println("\n[*] EOF received; sent 0xFF (RIP)")
			}
			break
		}
		if !executeCommand(conn, scanner.Text(), *showHex) {
			break
		}
	}
}

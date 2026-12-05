package status

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"runtime"
	"strings"
	"time"
)

// The running app answers on a Unix domain socket beside its config, one
// question per connection: a line naming the command, then one line of JSON
// back. A socket rather than a TCP port keeps it off the network entirely,
// and Windows 10 and later support them as well.
//
// The commands only read: "status" returns the latest report, and "refresh"
// collects again first and returns the result.
const (
	CommandStatus  = "status"
	CommandRefresh = "refresh"
)

// Answer is the reply to a command.
type Answer struct {
	Report *Report `json:"report,omitempty"`
	// Error explains a command that could not be carried out. A refresh that
	// is still running when the app stops waiting reports it here, alongside
	// the report as it stands.
	Error string `json:"error,omitempty"`
}

// Handler answers one command.
type Handler func(command string) Answer

// Listen claims the socket at path. Another app already answering there is
// an error: two copies of usagebat should not fight over it. A socket left
// behind by one that has exited is removed and reused.
func Listen(path string) (net.Listener, error) {
	if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
		conn.Close()
		return nil, fmt.Errorf("another usagebat is already answering on %s", path)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	// The socket only answers its owner. The report names accounts and
	// their usage, which is nobody else's business on a shared machine. On
	// Windows the per-user profile directory it sits in already does this,
	// and a mode cannot be set on a socket there.
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o600); err != nil {
			ln.Close()
			return nil, err
		}
	}
	return ln, nil
}

// Serve answers connections until the listener is closed.
func Serve(ln net.Listener, handle Handler) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				log.Printf("status socket: %v", err)
			}
			return
		}
		go answer(conn, handle)
	}
}

// commandLimit bounds a command line. The longest real one is "refresh".
const commandLimit = 64

func answer(conn net.Conn, handle Handler) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := bufio.NewReader(io.LimitReader(conn, commandLimit)).ReadString('\n')
	if err != nil && line == "" {
		return
	}
	var reply Answer
	switch command := strings.TrimSpace(line); command {
	case CommandStatus, CommandRefresh:
		reply = handle(command)
	default:
		reply = Answer{Error: fmt.Sprintf("unknown command %q", command)}
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = json.NewEncoder(conn).Encode(reply)
}

// ErrNotRunning means nothing answered at the socket.
var ErrNotRunning = errors.New("usagebat is not running")

// Ask sends one command to the running app and waits up to timeout for its
// answer.
func Ask(path, command string, timeout time.Duration) (Answer, error) {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return Answer{}, ErrNotRunning
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := io.WriteString(conn, command+"\n"); err != nil {
		return Answer{}, err
	}
	var reply Answer
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return Answer{}, fmt.Errorf("reading the answer from usagebat: %w", err)
	}
	return reply, nil
}

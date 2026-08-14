package esk

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

// Server exposes the kernel over TCP so clients other than a terminal can
// evaluate against the running process — an editor plugin sending the enclosing
// form, a TUI, or just `nc localhost 7777`.
//
// Every connection gets its own goroutine, but none of them touch kernel state:
// they all go through Run, which hands work to the tick goroutine over a
// channel. Concurrent clients are safe for free.
type Server struct {
	kernel   Kernel
	listener net.Listener

	// Timeout bounds how long a client waits for a result. A hung game loop
	// should fail the client rather than blocking it forever.
	Timeout time.Duration

	mu      sync.Mutex
	conns   map[net.Conn]struct{}
	closing bool
}

// Protocol: newline-delimited text, deliberately netcat-friendly.
//
//	=> value    a result
//	!! message  an error
//	..          the form is incomplete; send more lines
//
// The prefixes are stable enough for an editor plugin to parse while staying
// readable to a human typing into nc.
const (
	prefixValue    = "=> "
	prefixError    = "!! "
	prefixContinue = ".."
)

func NewServer(k Kernel) *Server {
	return &Server{
		kernel:  k,
		Timeout: 10 * time.Second,
		conns:   make(map[net.Conn]struct{}),
	}
}

// Listen starts accepting connections on addr and returns immediately. The
// resolved address is returned, so passing ":0" gives a free port.
func (s *Server) Listen(addr string) (string, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}
	s.listener = ln

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				s.mu.Lock()
				closing := s.closing
				s.mu.Unlock()
				if closing {
					return
				}
				log.Println("accept error:", err)
				continue
			}
			s.track(conn)
			go s.serve(conn)
		}
	}()

	return ln.Addr().String(), nil
}

func (s *Server) track(c net.Conn) {
	s.mu.Lock()
	s.conns[c] = struct{}{}
	s.mu.Unlock()
}

func (s *Server) untrack(c net.Conn) {
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
}

// Close stops accepting and drops every open connection.
func (s *Server) Close() error {
	s.mu.Lock()
	s.closing = true
	conns := make([]net.Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.conns = make(map[net.Conn]struct{})
	s.mu.Unlock()

	for _, c := range conns {
		c.Close()
	}
	if s.listener != nil {
		return s.listener.Close()
	}
	return nil
}

func (s *Server) serve(conn net.Conn) {
	defer func() {
		s.untrack(conn)
		conn.Close()
	}()

	// A panic in one connection must not take down the process.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic serving %s: %v", conn.RemoteAddr(), r)
		}
	}()

	w := bufio.NewWriter(conn)
	fmt.Fprintf(w, "; esk repl — %s\n", conn.RemoteAddr())
	w.Flush()

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024) // allow pasting a whole file

	// Accumulation happens server-side so a plain `nc` session can paste
	// multi-line forms without the client needing to count parens.
	var buf strings.Builder

	for scanner.Scan() {
		line := scanner.Text()

		if buf.Len() == 0 && strings.TrimSpace(line) == "" {
			continue
		}

		buf.WriteString(line)
		buf.WriteString("\n")

		done, err := Complete(buf.String())
		if err != nil {
			fmt.Fprint(w, prefixError, err.Error(), "\n")
			w.Flush()
			buf.Reset()
			continue
		}
		if !done {
			fmt.Fprint(w, prefixContinue, "\n") // more lines needed
			w.Flush()
			continue
		}

		src := buf.String()
		buf.Reset()
		s.evalAndReply(w, src)
	}

	// A client hanging up, or the server closing the conn during shutdown, is
	// normal — don't log it as an error.
	if err := scanner.Err(); err != nil && err != io.EOF && !isClosedConn(err) {
		log.Printf("connection %s: %v", conn.RemoteAddr(), err)
	}
}

func isClosedConn(err error) bool {
	return errors.Is(err, net.ErrClosed) || strings.Contains(err.Error(), "use of closed network connection")
}

func (s *Server) evalAndReply(w *bufio.Writer, src string) {
	type outcome struct {
		v   Value
		err error
	}
	ch := make(chan outcome, 1)
	go func() {
		v, err := s.kernel.Run(src)
		ch <- outcome{v, err}
	}()

	select {
	case o := <-ch:
		if o.err != nil {
			fmt.Fprint(w, prefixError, o.err.Error(), "\n")
		} else {
			// Render multi-line values readably by prefixing every line.
			for _, line := range strings.Split(o.v.String(), "\n") {
				fmt.Fprint(w, prefixValue, line, "\n")
			}
		}
	case <-time.After(s.Timeout):
		fmt.Fprint(w, prefixError, "timed out waiting for the tick loop — is the game loop running?\n")
	}
	w.Flush()
}

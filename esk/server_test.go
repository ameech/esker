package esk

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// startTestServer spins a kernel, a tick loop, and a socket server on a free port.
func startTestServer(t *testing.T) (*Server, string, func()) {
	t.Helper()
	k := NewKernel()
	s := NewServer(k)
	s.Timeout = 3 * time.Second

	addr, err := s.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		facts := Facts{DT: 0.016, World: &World{Foo: "world"}}
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				facts.Frame++
				k.Tick(&facts)
			}
		}
	}()

	return s, addr, func() {
		close(stop)
		wg.Wait()
		s.Close()
	}
}

type client struct {
	conn net.Conn
	r    *bufio.Reader
}

func dial(t *testing.T, addr string) *client {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(conn)
	if _, err := r.ReadString('\n'); err != nil { // banner
		t.Fatal(err)
	}
	return &client{conn, r}
}

func (c *client) send(t *testing.T, line string) string {
	t.Helper()
	if _, err := c.conn.Write([]byte(line + "\n")); err != nil {
		t.Fatal(err)
	}
	resp, err := c.r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimRight(resp, "\n")
}

func (c *client) close() { c.conn.Close() }

func TestSocketEval(t *testing.T) {
	_, addr, stop := startTestServer(t)
	defer stop()

	c := dial(t, addr)
	defer c.close()

	cases := []struct{ send, want string }{
		{"(+ 1 2)", "=> 3"},
		{`(debug-log "hi")`, "=> nil"},
		{"(define x 10)", "=> nil"},
		{"(* x 4)", "=> 40"},
		{"(nope)", "!! undefined symbol: nope"},
		{"(mod -1 360)", "=> 359"},
	}
	for _, tc := range cases {
		if got := c.send(t, tc.send); got != tc.want {
			t.Errorf("%s -> %q, want %q", tc.send, got, tc.want)
		}
	}
}

// Multi-line forms accumulate server-side, so a plain nc session works.
func TestSocketMultiLineForm(t *testing.T) {
	_, addr, stop := startTestServer(t)
	defer stop()

	c := dial(t, addr)
	defer c.close()

	if got := c.send(t, "(define (fact n)"); got != ".." {
		t.Fatalf("got %q, want a continuation marker", got)
	}
	if got := c.send(t, "  (if (<= n 1)"); got != ".." {
		t.Fatalf("got %q, want a continuation marker", got)
	}
	if got := c.send(t, "      1"); got != ".." {
		t.Fatalf("got %q, want a continuation marker", got)
	}
	if got := c.send(t, "      (* n (fact (- n 1)))))"); got != "=> nil" {
		t.Fatalf("got %q, want completion", got)
	}
	if got := c.send(t, "(fact 10)"); got != "=> 3628800" {
		t.Errorf("got %q", got)
	}
}

// An unmatched ')' can never be completed, so it must be an error rather than
// leaving the connection stuck accumulating forever.
func TestSocketUnbalancedCloseParen(t *testing.T) {
	_, addr, stop := startTestServer(t)
	defer stop()

	c := dial(t, addr)
	defer c.close()

	got := c.send(t, "(+ 1 2))")
	if !strings.HasPrefix(got, "!!") {
		t.Fatalf("got %q, want an error", got)
	}
	// The buffer must be clear afterward.
	if got := c.send(t, "(+ 1 2)"); got != "=> 3" {
		t.Errorf("connection did not recover: %q", got)
	}
}

// Two clients share one kernel and one global env — the point of a socket REPL.
func TestSocketConcurrentClientsShareState(t *testing.T) {
	_, addr, stop := startTestServer(t)
	defer stop()

	a := dial(t, addr)
	defer a.close()
	b := dial(t, addr)
	defer b.close()

	if got := a.send(t, "(define shared 99)"); got != "=> nil" {
		t.Fatal(got)
	}
	if got := b.send(t, "shared"); got != "=> 99" {
		t.Errorf("second client saw %q, want 99", got)
	}
}

// Hammer the kernel from several connections at once; the race detector should
// stay quiet because everything funnels through the request channel.
func TestSocketConcurrentEvalIsRaceFree(t *testing.T) {
	_, addr, stop := startTestServer(t)
	defer stop()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			c := dial(t, addr)
			defer c.close()
			for j := 0; j < 20; j++ {
				if got := c.send(t, "(+ 1 1)"); got != "=> 2" {
					t.Errorf("client %d: got %q", n, got)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

// A tick handler registered over the socket runs on the game loop, and
// redefining it from a different connection hot-swaps it.
func TestSocketHandlerHotSwap(t *testing.T) {
	_, addr, stop := startTestServer(t)
	defer stop()

	a := dial(t, addr)
	defer a.close()

	a.send(t, "(define counter 0)")
	a.send(t, "(define (bump dt) (set! counter (+ counter 1)))")
	a.send(t, "(on-tick 'bump)")

	time.Sleep(100 * time.Millisecond)
	first := a.send(t, "counter")
	if first == "=> 0" {
		t.Fatal("handler never ran")
	}

	// A different connection redefines it to count by 10.
	b := dial(t, addr)
	defer b.close()
	b.send(t, "(define (bump dt) (set! counter (+ counter 10)))")

	before := a.send(t, "counter")
	time.Sleep(100 * time.Millisecond)
	after := a.send(t, "counter")
	if before == after {
		t.Fatal("handler stopped running after redefinition")
	}
	a.send(t, "(off-tick 'bump)")
}

// If nothing is calling Tick, a client gets a timeout rather than hanging forever.
func TestSocketTimeoutWhenLoopStopped(t *testing.T) {
	k := NewKernel()
	s := NewServer(k)
	s.Timeout = 200 * time.Millisecond
	addr, err := s.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	c := dial(t, addr) // no tick loop running at all
	defer c.close()

	got := c.send(t, "(+ 1 2)")
	if !strings.Contains(got, "timed out") {
		t.Errorf("got %q, want a timeout error", got)
	}
}

// Boot loads source before the tick loop exists. Run would deadlock there,
// waiting for a Tick that never comes.
func TestBootBeforeLoopThenRunAfter(t *testing.T) {
	k := NewKernel()

	if _, err := k.Boot(`(define answer 42)`); err != nil {
		t.Fatal(err)
	}

	// Once ticking has started, Boot is refused — Run is the correct path.
	k.Tick(&Facts{})
	if _, err := k.Boot(`(define late 1)`); err == nil {
		t.Error("Boot should be refused after the loop starts")
	}
}

// The startup deadlock, as a regression test: loading a file with Run before
// any Tick blocks forever.
func TestRunBeforeLoopBlocks(t *testing.T) {
	k := NewKernel()
	done := make(chan struct{})
	go func() {
		k.Run(`(define x 1)`)
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("Run returned with no tick loop — the queue was bypassed")
	case <-time.After(150 * time.Millisecond):
		// Expected: it is waiting for a Tick. Boot exists for this case.
	}
}

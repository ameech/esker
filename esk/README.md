# ESK

Esker Scripting Kernel

File extension: .esk

```go
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"forge.meech.cloud/ameech/lisker/esk"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:7777", "REPL socket address")
	noStdin := flag.Bool("no-stdin", false, "disable the stdin REPL (socket only)")
	flag.Parse()

	kernel := esk.NewKernel()

	// Load files named on the command line BEFORE the tick loop starts, so this
	// must use Boot. Run would block forever waiting for a Tick that has not
	// happened yet — a startup deadlock with no error message.
	for _, path := range flag.Args() {
		if err := bootFile(kernel, path); err != nil {
			fmt.Println("load error:", err)
		} else {
			fmt.Println("loaded", path)
		}
	}

	server := esk.NewServer(kernel)
	actual, err := server.Listen(*addr)
	if err != nil {
		log.Fatal("listen:", err)
	}
	defer server.Close()
	fmt.Printf("repl listening on %s — connect with: nc %s\n", actual, strings.Replace(actual, ":", " ", 1))

	if !*noStdin {
		go stdinREPL(kernel)
	}

	// The game loop owns the main goroutine. When this becomes Ebitengine,
	// ebiten.RunGame takes this spot: it must hold the main OS thread.
	runLoop(kernel)
}

func runLoop(kernel esk.Kernel) {
	const period = 50 * time.Millisecond
	ticker := time.NewTicker(period)
	defer ticker.Stop()

	facts := esk.Facts{World: &esk.World{Foo: "world"}}
	last := time.Now()

	for now := range ticker.C {
		// Clamp dt. Without this, the first frame after a pause or a
		// breakpoint gets a dt of however long you sat there, which blows up
		// anything integrating over it.
		dt := now.Sub(last).Seconds()
		if dt > 0.25 {
			dt = 0.25
		}
		facts.DT = dt
		facts.Frame++
		last = now

		effects, err := kernel.Tick(&facts)
		if err != nil {
			fmt.Println("tick error:", err)
		}
		for _, effect := range effects {
			effect.Execute()
		}
	}
}

func stdinREPL(kernel esk.Kernel) {
	scratch := openScratch("scratch.lisp")
	if scratch != nil {
		defer scratch.Close()
	}

	scanner := bufio.NewScanner(os.Stdin)
	var buf strings.Builder

	prompt := func() {
		if buf.Len() == 0 {
			fmt.Print("> ")
		} else {
			fmt.Print(".. ")
		}
	}

	prompt()
	for scanner.Scan() {
		line := scanner.Text()

		if buf.Len() == 0 {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				prompt()
				continue
			}
			if strings.HasPrefix(trimmed, ":load ") {
				path := strings.TrimSpace(strings.TrimPrefix(trimmed, ":load "))
				if err := loadFile(kernel, path); err != nil {
					fmt.Println("load error:", err)
				} else {
					fmt.Println("loaded", path)
				}
				prompt()
				continue
			}
		}

		buf.WriteString(line)
		buf.WriteString("\n")

		done, err := esk.Complete(buf.String())
		if err != nil {
			fmt.Println("read error:", err)
			buf.Reset()
			prompt()
			continue
		}
		if !done {
			prompt()
			continue
		}

		src := buf.String()
		buf.Reset()

		logScratch(scratch, src)
		v, err := kernel.Run(src)
		if err != nil {
			fmt.Println("eval error:", err)
		} else if v.Kind != esk.KindNil {
			fmt.Println(v)
		}
		prompt()
	}
}

// bootFile loads a file synchronously at startup, before the loop is running.
func bootFile(k esk.Kernel, path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, err = k.Boot(string(src))
	return err
}

// loadFile loads a file into a RUNNING process, via the tick boundary. This is
// what :load uses — the process is already ticking, so Run is correct there.
func loadFile(k esk.Kernel, path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, err = k.Run(string(src))
	return err
}

func openScratch(path string) *os.File {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Println("scratch log unavailable:", err)
		return nil
	}
	fmt.Fprintf(f, "\n; --- session start %s ---\n", time.Now().Format(time.RFC3339))
	f.Sync()
	return f
}

func logScratch(f *os.File, src string) {
	if f == nil {
		return
	}
	fmt.Fprintf(f, "; %s\n%s", time.Now().Format("15:04:05"), src)
	f.Sync()
}

```
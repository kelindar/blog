package tcp

import (
	"errors"
	"net"
	"testing"
	"time"
)

// Observes entry to Accept without changing its behavior.
type observedListener struct {
	net.Listener
	entered chan struct{}
}

func (l *observedListener) Accept() (net.Conn, error) {
	close(l.entered)
	return l.Listener.Accept()
}

func TestShutdownExample(t *testing.T) {
	for i := 0; i < 10; i++ {
		raw, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listener := &observedListener{raw, make(chan struct{})}
		server := &Server{OnAccept: func(c net.Conn) { c.Close() }}
		done := make(chan error, 1)
		go func() { done <- server.Serve(listener) }()

		select {
		case <-listener.entered:
		case <-time.After(time.Second):
			listener.Close()
			t.Fatal("Accept was not entered")
		}
		if err := server.Close(); err != nil {
			listener.Close()
			t.Fatal(err)
		}
		select {
		case err := <-done:
			listener.Close()
			t.Fatalf("Serve returned before listener closed: %v", err)
		case <-time.After(20 * time.Millisecond):
			// Closing the signal did not release Accept.
		}
		if err := listener.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if !errors.Is(err, ErrServerClosed) {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("Serve did not return")
		}
	}
	t.Log("10/10: Close alone did not return from Serve in 20ms; listener.Close released Serve within 1s with ErrServerClosed")
}

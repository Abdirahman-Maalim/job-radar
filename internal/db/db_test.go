package db

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// A refused first connection must not end the program: Open tries again.
func TestOpenRetries(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tries := make(chan struct{}, 100)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close() // not a database: every try fails
			tries <- struct{}{}
		}
	}()
	go func() {
		<-tries
		time.Sleep(1500 * time.Millisecond) // past the pause between two rounds
		cancel()
	}()

	start := time.Now()
	_, err = Open(ctx, "postgres://user:hunter2@"+ln.Addr().String()+"/x?sslmode=disable", "test")
	if err == nil {
		t.Fatal("Open succeeded without a database")
	}
	if time.Since(start) < time.Second || len(tries) == 0 {
		t.Fatalf("Open gave up after the first try: %v", err)
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("the error contains the password")
	}
}

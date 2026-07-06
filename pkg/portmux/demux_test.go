package portmux

import (
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestTCPDemuxHTTPRouting(t *testing.T) {
	plan := &Plan{
		TCPMerged:       true,
		TCPMembers:      tcpMembers{HTTP: true, ICE: true},
		TURNExternalTLS: false,
	}

	base, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()

	d := newTCPDemux(base, plan)
	d.start()
	defer d.close()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}),
	}
	go srv.Serve(d.HTTPListener()) //nolint:errcheck
	defer srv.Close()

	time.Sleep(50 * time.Millisecond)

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + base.Addr().String())
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "ok" {
		t.Fatalf("body=%q", body)
	}
}

func TestQueuedListenerDeliver(t *testing.T) {
	ln := newQueuedListener(&net.TCPAddr{Port: 1234})
	go func() {
		c1, c2 := net.Pipe()
		_ = c1.Close()
		ln.push(c2)
	}()
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
}

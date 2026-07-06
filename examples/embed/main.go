// Example: embed LiveKit in a host process that owns HTTP routing.
//
// Build:
//   go build -o bin/livekit-embed ./examples/embed
// Run:
//   ./bin/livekit-embed --config config-sample.yaml
package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/livekit/protocol/logger"

	"github.com/livekit/livekit-server/pkg/config"
	"github.com/livekit/livekit-server/pkg/portmux"
	"github.com/livekit/livekit-server/pkg/routing"
	"github.com/livekit/livekit-server/pkg/service"
	"github.com/livekit/livekit-server/pkg/telemetry/prometheus"
)

func main() {
	configFile := "config-sample.yaml"
	if len(os.Args) > 2 && os.Args[1] == "--config" {
		configFile = os.Args[2]
	}

	body, err := os.ReadFile(configFile)
	if err != nil {
		panic(err)
	}

	conf, err := config.NewConfig(string(body), true, nil, nil)
	if err != nil {
		panic(err)
	}
	conf.Development = true
	if len(conf.Keys) == 0 {
		conf.Keys = map[string]string{"devkey": "secret"}
	}

	if _, err := portmux.Init(conf); err != nil {
		panic(err)
	}
	defer func() { _ = portmux.Close() }()

	node, err := routing.NewLocalNode(conf)
	if err != nil {
		panic(err)
	}
	if err := prometheus.Init(string(node.NodeID()), node.NodeType()); err != nil {
		panic(err)
	}

	lk, err := service.InitializeServer(conf, node)
	if err != nil {
		panic(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("host ok"))
	})
	mux.Handle("/", lk.HTTPHandler())

	var ln net.Listener
	merged, err := portmux.HTTPListeners(conf)
	if err != nil {
		panic(err)
	}
	if len(merged) > 0 {
		ln = merged[0]
	} else {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", conf.Port))
		if err != nil {
			panic(err)
		}
	}

	go func() {
		logger.Infow("host http listening", "addr", ln.Addr())
		err := (&http.Server{Handler: mux}).Serve(ln)
		if err != nil && err != http.ErrServerClosed {
			panic(err)
		}
	}()

	go func() {
		if err := lk.StartEmbedded(portmux.EmbeddedOpts{SkipHTTPListen: true}); err != nil {
			panic(err)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	lk.Stop(true)
}

// welive-server: host process embedding LiveKit with path-based routing.
//
//   /welive/*  -> welive host API
//   /*         -> LiveKit (HTTP API, WebSocket /rtc, WHIP, etc.)
//
// Build:  go build -o ../../bin/welive-server .
// Config: ../../config-welive-48443.yaml (all ports merged on 48443)
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/livekit/protocol/logger"

	"github.com/livekit/livekit-server/pkg/config"
	"github.com/livekit/livekit-server/pkg/portmux"
	"github.com/livekit/livekit-server/pkg/routing"
	"github.com/livekit/livekit-server/pkg/service"
	"github.com/livekit/livekit-server/pkg/telemetry/prometheus"
)

func main() {
	configFile := "config-welive-48443.yaml"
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

	plan, err := portmux.Init(conf)
	if err != nil {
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

	root := http.NewServeMux()
	root.HandleFunc("/welive", weliveHandler)
	root.HandleFunc("/welive/", weliveHandler)
	root.Handle("/", lk.HTTPHandler())

	var ln net.Listener
	merged, err := portmux.HTTPListeners(conf)
	if err != nil {
		panic(err)
	}
	if len(merged) > 0 {
		ln = merged[0]
		logger.Infow("welive-server using portmux merged HTTP listener", "addr", ln.Addr(), "plan", plan.Mode)
	} else {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", conf.Port))
		if err != nil {
			panic(err)
		}
	}

	go func() {
		logger.Infow("welive-server http listening", "addr", ln.Addr())
		err := (&http.Server{Handler: root}).Serve(ln)
		if err != nil && err != http.ErrServerClosed {
			logger.Errorw("welive-server http failed", err)
			os.Exit(1)
		}
	}()

	go func() {
		if err := lk.StartEmbedded(portmux.EmbeddedOpts{SkipHTTPListen: true}); err != nil {
			logger.Errorw("livekit embedded start failed", err)
			os.Exit(1)
		}
	}()

	time.Sleep(300 * time.Millisecond)
	logger.Infow("welive-server ready",
		"welive", fmt.Sprintf("http://127.0.0.1:%d/welive", conf.Port),
		"livekit", fmt.Sprintf("http://127.0.0.1:%d/", conf.Port),
	)

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	lk.Stop(true)
}

func weliveHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"service": "welive-server",
		"path":    r.URL.Path,
		"time":    time.Now().UTC().Format(time.RFC3339),
		"hint":    "non-/welive paths are handled by LiveKit",
	})
}

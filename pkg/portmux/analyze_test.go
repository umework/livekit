package portmux

import (
	"testing"

	"github.com/livekit/livekit-server/pkg/config"
	"github.com/livekit/mediatransportutil/pkg/rtcconfig"
)

func TestAnalyzeSplitDefault(t *testing.T) {
	conf := &config.Config{
		Port: 7880,
		RTC: config.RTCConfig{
			RTCConfig: rtcconfig.RTCConfig{
				TCPPort: 7881,
				UDPPort: rtcconfig.PortRange{Start: 7882},
			},
		},
	}

	plan := Analyze(conf)
	if plan.Mode != ModeSplit {
		t.Fatalf("expected split mode, got %v", plan.Mode)
	}
	if plan.TCPMerged || plan.UDPMerged {
		t.Fatalf("expected no merged groups: %+v", plan)
	}
}

func TestAnalyzeMergedTCP(t *testing.T) {
	conf := &config.Config{
		Port: 443,
		RTC: config.RTCConfig{
			RTCConfig: rtcconfig.RTCConfig{TCPPort: 443},
		},
		TURN: config.TURNConfig{
			Enabled: true,
			TLSPort: 443,
			Domain:  "turn.example.com",
		},
	}

	plan := Analyze(conf)
	if !plan.TCPMerged || plan.MergedTCPPort != 443 {
		t.Fatalf("expected merged tcp on 443, got %+v", plan)
	}
	if !plan.TCPMembers.HTTP || !plan.TCPMembers.ICE || !plan.TCPMembers.TURN {
		t.Fatalf("expected all tcp members, got %+v", plan.TCPMembers)
	}
}

func TestAnalyzeMergedUDP(t *testing.T) {
	conf := &config.Config{
		Port: 7880,
		RTC: config.RTCConfig{
			RTCConfig: rtcconfig.RTCConfig{
				TCPPort: 7881,
				UDPPort: rtcconfig.PortRange{Start: 443},
			},
		},
		TURN: config.TURNConfig{
			Enabled: true,
			UDPPort: 443,
		},
	}

	plan := Analyze(conf)
	if !plan.UDPMerged {
		t.Fatalf("expected merged udp, got %+v", plan)
	}
	if !plan.UDPMembers.RTC || !plan.UDPMembers.TURN {
		t.Fatalf("expected rtc+turn udp members, got %+v", plan.UDPMembers)
	}
}

func TestAnalyzeProdRangeNoMerge(t *testing.T) {
	conf := &config.Config{
		Port: 7880,
		RTC: config.RTCConfig{
			RTCConfig: rtcconfig.RTCConfig{
				TCPPort:           7881,
				ICEPortRangeStart: 50000,
				ICEPortRangeEnd:   60000,
			},
		},
		TURN: config.TURNConfig{
			Enabled:             true,
			UDPPort:             3478,
			RelayPortRangeStart: 30000,
			RelayPortRangeEnd:   40000,
		},
	}

	plan := Analyze(conf)
	if plan.UDPMerged {
		t.Fatalf("expected split udp for prod ranges, got %+v", plan)
	}
}

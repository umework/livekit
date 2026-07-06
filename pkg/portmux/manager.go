package portmux

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"

	"github.com/livekit/livekit-server/pkg/config"
	"github.com/livekit/mediatransportutil/pkg/rtcconfig"
	"github.com/livekit/protocol/logger"
)

var (
	globalMu sync.RWMutex
	global   *Manager
)

// Manager owns merged listeners derived from a config plan.
type Manager struct {
	plan *Plan
	conf *config.Config

	tcpDemuxers []*tcpDemux
	udpDemuxers []*udpDemux

	udpPacketConn net.PacketConn
}

// Init analyzes config and starts merged listeners when required.
func Init(conf *config.Config) (*Plan, error) {
	globalMu.Lock()
	defer globalMu.Unlock()

	if global != nil {
		_ = global.close()
		global = nil
	}

	plan := Analyze(conf)
	m := &Manager{plan: plan, conf: conf}

	if err := m.start(plan, conf); err != nil {
		_ = m.close()
		return plan, err
	}

	global = m
	if plan.Mode == ModeMerged {
		logger.Infow("portmux enabled",
			"mode", plan.Mode,
			"tcpMerged", plan.TCPMerged,
			"udpMerged", plan.UDPMerged,
			"tcpPort", plan.MergedTCPPort,
			"udpKey", plan.MergedUDPKey,
		)
	}
	return plan, nil
}

// ActivePlan returns the active plan, if initialized.
func ActivePlan() *Plan {
	globalMu.RLock()
	defer globalMu.RUnlock()
	if global == nil {
		return nil
	}
	return global.plan
}

// Close shuts down merged listeners.
func Close() error {
	globalMu.Lock()
	defer globalMu.Unlock()
	if global == nil {
		return nil
	}
	err := global.close()
	global = nil
	return err
}

func (m *Manager) start(plan *Plan, conf *config.Config) error {
	if plan.TCPMerged {
		addrs := bindAddrs(conf.BindAddresses)
		for _, addr := range addrs {
			ln, err := net.Listen("tcp", net.JoinHostPort(addr, strconv.Itoa(plan.MergedTCPPort)))
			if err != nil {
				return fmt.Errorf("portmux tcp listen %s:%d: %w", addr, plan.MergedTCPPort, err)
			}
			d := newTCPDemux(ln, plan)
			d.start()
			m.tcpDemuxers = append(m.tcpDemuxers, d)
		}
	}

	if plan.UDPMerged {
		addrs := bindAddrs(conf.BindAddresses)
		pc, err := openMergedUDP(addrs, plan.MergedUDPKey)
		if err != nil {
			return fmt.Errorf("portmux udp listen %s: %w", plan.MergedUDPKey, err)
		}
		m.udpPacketConn = pc
		d := newUDPDemux(pc, plan)
		d.start()
		m.udpDemuxers = append(m.udpDemuxers, d)
	}

	return nil
}

func (m *Manager) close() error {
	for _, d := range m.tcpDemuxers {
		d.close()
	}
	for _, d := range m.udpDemuxers {
		d.close()
	}
	if m.udpPacketConn != nil {
		_ = m.udpPacketConn.Close()
	}
	return nil
}

func bindAddrs(addrs []string) []string {
	if len(addrs) == 0 {
		return []string{""}
	}
	return addrs
}

func active() *Manager {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return global
}

// AdjustRTCConfig clears ports on a copy bound for rtcconfig when portmux owns them.
func AdjustRTCConfig(rtc *rtcconfig.RTCConfig) {
	m := active()
	if m == nil || m.plan == nil {
		return
	}

	if m.plan.TCPMerged && int(rtc.TCPPort) == m.plan.MergedTCPPort {
		rtc.TCPPort = 0
	}

	if m.plan.UDPMerged {
		key := PortKey{}
		if rtc.ICEPortRangeStart != 0 && rtc.ICEPortRangeEnd != 0 {
			key = PortKey{Start: int(rtc.ICEPortRangeStart), End: int(rtc.ICEPortRangeEnd)}
		} else if rtc.UDPPort.Valid() {
			end := rtc.UDPPort.End
			if end == 0 {
				end = rtc.UDPPort.Start
			}
			key = PortKey{Start: rtc.UDPPort.Start, End: end}
		}
		if key.Equal(m.plan.MergedUDPKey) {
			rtc.UDPPort = rtcconfig.PortRange{}
			rtc.ICEPortRangeStart = 0
			rtc.ICEPortRangeEnd = 0
		}
	}
}

// InjectRTC injects merged ICE listeners/muxes into a WebRTC config.
func InjectRTC(conf *config.Config, wc *rtcconfig.WebRTCConfig) error {
	m := active()
	if m == nil || m.plan == nil || wc == nil {
		return nil
	}

	if m.plan.TCPMerged && len(m.tcpDemuxers) > 0 {
		if wc.TCPMuxListener != nil {
			_ = wc.TCPMuxListener.Close()
			wc.TCPMuxListener = nil
		}

		iceLn := m.tcpDemuxers[0].ICEListener()
		tcpMux := ice.NewTCPMuxDefault(ice.TCPMuxParams{
			Listener:        iceLn,
			ReadBufferSize:  50,
			WriteBufferSize: 4 * 1024 * 1024,
		})
		wc.SettingEngine.SetICETCPMux(tcpMux)
		// Lifecycle is owned by portmux; leave TCPMuxListener nil.
		wc.TCPMuxListener = nil
	}

	if m.plan.UDPMerged && len(m.udpDemuxers) > 0 {
		if wc.UDPMux != nil {
			_ = wc.UDPMux.Close()
		}

		pc := m.udpDemuxers[0].ICEPacketConn()
		udpMux := ice.NewUDPMuxDefault(ice.UDPMuxParams{
			UDPConn: pc,
		})
		wc.SettingEngine.SetICEUDPMux(udpMux)
		wc.UDPMux = udpMux

		networkTypes := []webrtc.NetworkType{
			webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6,
		}
		if m.plan.TCPMerged || conf.RTC.TCPPort != 0 {
			networkTypes = append(networkTypes, webrtc.NetworkTypeTCP4, webrtc.NetworkTypeTCP6)
		}
		wc.SettingEngine.SetNetworkTypes(networkTypes)
	}

	return nil
}

// TurnListenerResult carries optional merged listeners for TURN.
type TurnListenerResult struct {
	TLSListener net.Listener
	UDPConn     net.PacketConn
	Merged      bool
}

// TurnListenerForAddress returns merged TURN listeners for a bind address.
func TurnListenerForAddress(conf *config.Config, addr string, tlsPort, udpPort int) TurnListenerResult {
	m := active()
	if m == nil || m.plan == nil {
		return TurnListenerResult{}
	}

	res := TurnListenerResult{}
	if m.plan.TCPMerged && tlsPort == m.plan.MergedTCPPort && m.plan.TCPMembers.TURN {
		for _, d := range m.tcpDemuxers {
			if matchesAddr(d.base.Addr(), addr) {
				res.TLSListener = d.TurnListener()
				res.Merged = true
				break
			}
		}
		if res.TLSListener == nil && len(m.tcpDemuxers) > 0 {
			res.TLSListener = m.tcpDemuxers[0].TurnListener()
			res.Merged = true
		}
	}

	if m.plan.UDPMerged && udpPort == m.plan.MergedUDPKey.Start && len(m.udpDemuxers) > 0 {
		res.UDPConn = m.udpDemuxers[0].TURNPacketConn()
		res.Merged = true
	}

	return res
}

func matchesAddr(lnAddr net.Addr, bindAddr string) bool {
	if bindAddr == "" {
		return true
	}
	host, _, err := net.SplitHostPort(lnAddr.String())
	if err != nil {
		return false
	}
	if host == bindAddr {
		return true
	}
	ip := net.ParseIP(host)
	bindIP := net.ParseIP(bindAddr)
	return ip != nil && bindIP != nil && ip.Equal(bindIP)
}

// HTTPListeners returns HTTP branch listeners when TCP is merged, otherwise nil.
func HTTPListeners(conf *config.Config) ([]net.Listener, error) {
	m := active()
	if m == nil || m.plan == nil || !m.plan.TCPMerged {
		return nil, nil
	}
	if int(conf.Port) != m.plan.MergedTCPPort {
		return nil, errors.New("portmux: config port does not match merged tcp port")
	}

	out := make([]net.Listener, 0, len(m.tcpDemuxers))
	for _, d := range m.tcpDemuxers {
		out = append(out, d.HTTPListener())
	}
	return out, nil
}

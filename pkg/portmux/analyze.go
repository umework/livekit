package portmux

import (
	"github.com/livekit/livekit-server/pkg/config"
)

// Analyze derives a port binding plan from an existing LiveKit config without
// mutating it.
func Analyze(conf *config.Config) *Plan {
	if conf == nil {
		return &Plan{Mode: ModeSplit}
	}

	plan := &Plan{
		Mode:            ModeSplit,
		HTTPPort:        conf.Port,
		TCPPort:         conf.RTC.TCPPort,
		TURNExternalTLS: conf.TURN.ExternalTLS,
	}

	turnTLSPort := 0
	if conf.TURN.Enabled && conf.TURN.TLSPort > 0 {
		turnTLSPort = conf.TURN.TLSPort
	}

	tcpPorts := map[int]tcpMembers{}
	addTCP := func(port int, fn func(*tcpMembers)) {
		if port <= 0 {
			return
		}
		m := tcpPorts[port]
		fn(&m)
		tcpPorts[port] = m
	}

	addTCP(int(conf.Port), func(m *tcpMembers) { m.HTTP = true })
	addTCP(int(conf.RTC.TCPPort), func(m *tcpMembers) { m.ICE = true })
	addTCP(turnTLSPort, func(m *tcpMembers) { m.TURN = true })

	for port, members := range tcpPorts {
		count := 0
		if members.HTTP {
			count++
		}
		if members.ICE {
			count++
		}
		if members.TURN {
			count++
		}
		if count > 1 {
			plan.Mode = ModeMerged
			plan.TCPMerged = true
			plan.MergedTCPPort = port
			plan.TCPMembers = members
			break
		}
	}

	rtcKey := rtcUDPKey(conf)
	turnUDPKey := turnUDPKey(conf)
	relayKey := relayUDPKey(conf)

	udpKeys := map[PortKey]udpMembers{}
	addUDP := func(key PortKey, fn func(*udpMembers)) {
		if key.Start <= 0 {
			return
		}
		m := udpKeys[key]
		fn(&m)
		udpKeys[key] = m
	}

	addUDP(rtcKey, func(m *udpMembers) { m.RTC = true })
	addUDP(turnUDPKey, func(m *udpMembers) { m.TURN = true })
	addUDP(relayKey, func(m *udpMembers) { m.Relay = true })

	for key, members := range udpKeys {
		count := 0
		if members.RTC {
			count++
		}
		if members.TURN {
			count++
		}
		if members.Relay {
			count++
		}
		if count > 1 {
			plan.Mode = ModeMerged
			plan.UDPMerged = true
			plan.MergedUDPKey = key
			plan.UDPMembers = members
			break
		}
	}

	return plan
}

func rtcUDPKey(conf *config.Config) PortKey {
	rtc := conf.RTC
	if rtc.ICEPortRangeStart != 0 && rtc.ICEPortRangeEnd != 0 {
		return PortKey{Start: int(rtc.ICEPortRangeStart), End: int(rtc.ICEPortRangeEnd)}
	}
	if rtc.UDPPort.Valid() {
		end := rtc.UDPPort.End
		if end == 0 {
			end = rtc.UDPPort.Start
		}
		return PortKey{Start: rtc.UDPPort.Start, End: end}
	}
	return PortKey{}
}

func turnUDPKey(conf *config.Config) PortKey {
	if !conf.TURN.Enabled || conf.TURN.UDPPort <= 0 {
		return PortKey{}
	}
	return PortKey{Start: conf.TURN.UDPPort, End: conf.TURN.UDPPort}
}

func relayUDPKey(conf *config.Config) PortKey {
	if !conf.TURN.Enabled {
		return PortKey{}
	}
	start := int(conf.TURN.RelayPortRangeStart)
	end := int(conf.TURN.RelayPortRangeEnd)
	if start <= 0 {
		return PortKey{}
	}
	if end == 0 {
		end = start
	}
	return PortKey{Start: start, End: end}
}

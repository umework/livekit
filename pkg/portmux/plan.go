package portmux

import (
	"fmt"
)

// Mode describes whether portmux merged listeners are active.
type Mode int

const (
	ModeSplit Mode = iota
	ModeMerged
)

func (m Mode) String() string {
	if m == ModeMerged {
		return "merged"
	}
	return "split"
}

// PortKey identifies a UDP bind target (single port or inclusive range).
type PortKey struct {
	Start int
	End   int
}

func (k PortKey) String() string {
	if k.End == 0 || k.End == k.Start {
		return fmt.Sprintf("%d", k.Start)
	}
	return fmt.Sprintf("%d-%d", k.Start, k.End)
}

func (k PortKey) IsRange() bool {
	return k.End != 0 && k.End > k.Start
}

func (k PortKey) Equal(o PortKey) bool {
	return k.Start == o.Start && k.End == o.End
}

// Plan is the outcome of analyzing a LiveKit config.
type Plan struct {
	Mode Mode

	HTTPPort uint32
	TCPPort  uint32

	TCPMerged    bool
	UDPMerged    bool
	TURNExternalTLS bool

	MergedTCPPort int
	MergedUDPKey  PortKey

	TCPMembers tcpMembers
	UDPMembers udpMembers
}

type tcpMembers struct {
	HTTP bool
	ICE  bool
	TURN bool
}

type udpMembers struct {
	RTC   bool
	TURN  bool
	Relay bool
}

func (p *Plan) HasMergedTCP() bool {
	return p != nil && p.TCPMerged
}

func (p *Plan) HasMergedUDP() bool {
	return p != nil && p.UDPMerged
}

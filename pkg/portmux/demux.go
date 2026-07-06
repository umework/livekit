package portmux

import (
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/livekit/protocol/logger"
)

type tcpDemux struct {
	base   net.Listener
	httpLn *queuedListener
	iceLn  *queuedListener
	turnLn *queuedListener
	plan   *Plan
	wg     sync.WaitGroup
	closed atomic.Bool
}

func newTCPDemux(base net.Listener, plan *Plan) *tcpDemux {
	addr := base.Addr()
	return &tcpDemux{
		base:   base,
		httpLn: newQueuedListener(addr),
		iceLn:  newQueuedListener(addr),
		turnLn: newQueuedListener(addr),
		plan:   plan,
	}
}

func (d *tcpDemux) start() {
	d.wg.Add(1)
	go d.acceptLoop()
}

func (d *tcpDemux) acceptLoop() {
	defer d.wg.Done()

	for {
		conn, err := d.base.Accept()
		if err != nil {
			if d.closed.Load() {
				return
			}
			logger.Warnw("portmux tcp demux accept failed", err)
			continue
		}

		go d.routeConn(conn)
	}
}

func (d *tcpDemux) routeConn(conn net.Conn) {
	peek, err := readPeek(conn)
	if err != nil {
		_ = conn.Close()
		return
	}

	wrapped := newPeekedConn(conn, peek)
	switch classifyTCP(peek) {
	case tcpProtoHTTP:
		if !d.httpLn.push(wrapped) {
			_ = wrapped.Close()
		}
	case tcpProtoTLS:
		if d.plan.TCPMembers.TURN {
			if !d.turnLn.push(wrapped) {
				_ = wrapped.Close()
			}
			return
		}
		if !d.httpLn.push(wrapped) {
			_ = wrapped.Close()
		}
	default:
		if d.plan.TCPMembers.TURN && d.plan.TURNExternalTLS {
			if !d.turnLn.push(wrapped) {
				_ = wrapped.Close()
			}
			return
		}
		if d.plan.TCPMembers.ICE {
			if !d.iceLn.push(wrapped) {
				_ = wrapped.Close()
			}
			return
		}
		if !d.httpLn.push(wrapped) {
			_ = wrapped.Close()
		}
	}
}

func (d *tcpDemux) HTTPListener() net.Listener {
	return d.httpLn
}

func (d *tcpDemux) ICEListener() net.Listener {
	return d.iceLn
}

func (d *tcpDemux) TurnListener() net.Listener {
	return d.turnLn
}

func (d *tcpDemux) close() {
	if !d.closed.CompareAndSwap(false, true) {
		return
	}
	_ = d.base.Close()
	_ = d.httpLn.Close()
	_ = d.iceLn.Close()
	_ = d.turnLn.Close()
	d.wg.Wait()
}

type udpDemux struct {
	conn   net.PacketConn
	plan   *Plan
	icePC  *sharedPacketConn
	turnPC *sharedPacketConn
	wg     sync.WaitGroup
	closed atomic.Bool
}

func newUDPDemux(conn net.PacketConn, plan *Plan) *udpDemux {
	return &udpDemux{
		conn:   conn,
		plan:   plan,
		icePC:  newSharedPacketConn(conn, "ice"),
		turnPC: newSharedPacketConn(conn, "turn"),
	}
}

func (d *udpDemux) start() {
	d.wg.Add(1)
	go d.readLoop()
}

func (d *udpDemux) readLoop() {
	defer d.wg.Done()

	buf := make([]byte, 2048)
	for {
		n, addr, err := d.conn.ReadFrom(buf)
		if err != nil {
			if d.closed.Load() {
				return
			}
			logger.Warnw("portmux udp demux read failed", err)
			continue
		}

		pkt := packetCopy{data: append([]byte(nil), buf[:n]...), addr: addr}
		switch classifyUDP(pkt.data) {
		case udpProtoTURN:
			d.turnPC.deliver(pkt)
		default:
			d.icePC.deliver(pkt)
		}
	}
}

func (d *udpDemux) ICEPacketConn() net.PacketConn {
	return d.icePC
}

func (d *udpDemux) TURNPacketConn() net.PacketConn {
	return d.turnPC
}

func (d *udpDemux) close() {
	if !d.closed.CompareAndSwap(false, true) {
		return
	}
	_ = d.conn.Close()
	d.icePC.close()
	d.turnPC.close()
	d.wg.Wait()
}

type packetCopy struct {
	data []byte
	addr net.Addr
}

type sharedPacketConn struct {
	parent *net.PacketConn
	name   string
	addr   net.Addr
	ch     chan packetCopy
	done   chan struct{}
	once   sync.Once
}

func newSharedPacketConn(parent net.PacketConn, name string) *sharedPacketConn {
	return &sharedPacketConn{
		parent: &parent,
		name:   name,
		addr:   parent.LocalAddr(),
		ch:     make(chan packetCopy, 256),
		done:   make(chan struct{}),
	}
}

func (p *sharedPacketConn) deliver(pkt packetCopy) {
	select {
	case <-p.done:
	case p.ch <- pkt:
	default:
	}
}

func (p *sharedPacketConn) ReadFrom(b []byte) (int, net.Addr, error) {
	select {
	case <-p.done:
		return 0, nil, net.ErrClosed
	case pkt := <-p.ch:
		n := copy(b, pkt.data)
		return n, pkt.addr, nil
	}
}

func (p *sharedPacketConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	if p.parent == nil || *p.parent == nil {
		return 0, io.ErrClosedPipe
	}
	return (*p.parent).WriteTo(b, addr)
}

func (p *sharedPacketConn) Close() error {
	p.close()
	return nil
}

func (p *sharedPacketConn) close() {
	p.once.Do(func() {
		close(p.done)
	})
}

func (p *sharedPacketConn) LocalAddr() net.Addr {
	return p.addr
}

func (p *sharedPacketConn) SetDeadline(t time.Time) error {
	if p.parent == nil || *p.parent == nil {
		return nil
	}
	return (*p.parent).SetDeadline(t)
}

func (p *sharedPacketConn) SetReadDeadline(t time.Time) error {
	if p.parent == nil || *p.parent == nil {
		return nil
	}
	return (*p.parent).SetReadDeadline(t)
}

func (p *sharedPacketConn) SetWriteDeadline(t time.Time) error {
	if p.parent == nil || *p.parent == nil {
		return nil
	}
	return (*p.parent).SetWriteDeadline(t)
}

func openMergedUDP(addrs []string, key PortKey) (net.PacketConn, error) {
	port := key.Start
	if len(addrs) == 0 {
		addrs = []string{""}
	}
	return net.ListenPacket("udp", net.JoinHostPort(addrs[0], strconv.Itoa(port)))
}

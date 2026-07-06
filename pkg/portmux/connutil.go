package portmux

import (
	"bufio"
	"io"
	"net"
)

type peekedConn struct {
	net.Conn
	br *bufio.Reader
}

func wrapPeekConn(conn net.Conn) (net.Conn, tcpProtocol, error) {
	br := bufio.NewReader(conn)
	peek, err := br.Peek(peekSize)
	if err != nil && err != io.EOF {
		return nil, tcpProtoICE, err
	}
	return &peekedConn{Conn: conn, br: br}, classifyTCP(peek), nil
}

func (c *peekedConn) Read(b []byte) (int, error) {
	return c.br.Read(b)
}

type singleConnListener struct {
	conn chan net.Conn
	done chan struct{}
}

func newSingleConnListener() *singleConnListener {
	return &singleConnListener{
		conn: make(chan net.Conn, 1),
		done: make(chan struct{}),
	}
}

func (l *singleConnListener) push(conn net.Conn) bool {
	select {
	case <-l.done:
		return false
	case l.conn <- conn:
		return true
	}
}

func (l *singleConnListener) Accept() (net.Conn, error) {
	select {
	case <-l.done:
		return nil, net.ErrClosed
	case conn := <-l.conn:
		if conn == nil {
			return nil, net.ErrClosed
		}
		return conn, nil
	}
}

func (l *singleConnListener) Close() error {
	select {
	case <-l.done:
		return nil
	default:
		close(l.done)
	}
	return nil
}

func (l *singleConnListener) Addr() net.Addr {
	return &net.TCPAddr{Port: 0}
}

type queuedListener struct {
	addr net.Addr
	conn chan net.Conn
	done chan struct{}
}

func newQueuedListener(addr net.Addr) *queuedListener {
	return &queuedListener{
		addr: addr,
		conn: make(chan net.Conn, 128),
		done: make(chan struct{}),
	}
}

func (l *queuedListener) push(conn net.Conn) bool {
	select {
	case <-l.done:
		return false
	case l.conn <- conn:
		return true
	default:
		_ = conn.Close()
		return false
	}
}

func (l *queuedListener) Accept() (net.Conn, error) {
	select {
	case <-l.done:
		return nil, net.ErrClosed
	case conn, ok := <-l.conn:
		if !ok {
			return nil, net.ErrClosed
		}
		return conn, nil
	}
}

func (l *queuedListener) Close() error {
	select {
	case <-l.done:
		return nil
	default:
		close(l.done)
		close(l.conn)
	}
	return nil
}

func (l *queuedListener) Addr() net.Addr {
	if l.addr != nil {
		return l.addr
	}
	return &net.TCPAddr{Port: 0}
}

type nopCloser struct {
	io.Reader
}

func (nopCloser) Close() error { return nil }

package portmux

import (
	"bufio"
	"bytes"
	"io"
)

const peekSize = 8

func classifyTCP(peek []byte) tcpProtocol {
	if len(peek) == 0 {
		return tcpProtoICE
	}

	if peek[0] == 0x16 {
		return tcpProtoTLS
	}

	if isHTTPPrefix(peek) {
		return tcpProtoHTTP
	}

	return tcpProtoICE
}

func isHTTPPrefix(peek []byte) bool {
	if len(peek) >= 3 && string(peek[:3]) == "PRI" {
		return true
	}

	switch peek[0] {
	case 'G', 'H', 'O', 'D', 'C', 'T':
		return true
	case 'P':
		return len(peek) >= 4 && (string(peek[:4]) == "POST" || string(peek[:4]) == "PUT ")
	}
	return false
}

type tcpProtocol int

const (
	tcpProtoHTTP tcpProtocol = iota
	tcpProtoTLS
	tcpProtoICE
)

func readPeek(conn io.Reader) ([]byte, error) {
	br := bufio.NewReader(conn)
	peek, err := br.Peek(peekSize)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return append([]byte(nil), peek...), nil
}

func stunMethod(data []byte) (uint16, bool) {
	if len(data) < 8 {
		return 0, false
	}
	if !bytes.Equal(data[4:8], []byte{0x21, 0x12, 0xA4, 0x42}) {
		return 0, false
	}
	return uint16(data[0])<<8 | uint16(data[1]), true
}

func isTurnMethod(method uint16) bool {
	switch method & 0x3EEF {
	case 0x0003, 0x0004, 0x0006, 0x0007, 0x0008, 0x0009, 0x000a:
		return true
	default:
		return false
	}
}

func classifyUDP(data []byte) udpProtocol {
	method, ok := stunMethod(data)
	if !ok {
		return udpProtoICE
	}
	if isTurnMethod(method) {
		return udpProtoTURN
	}
	return udpProtoICE
}

type udpProtocol int

const (
	udpProtoICE udpProtocol = iota
	udpProtoTURN
)

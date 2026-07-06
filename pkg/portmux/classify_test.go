package portmux

import "testing"

func TestClassifyTCP(t *testing.T) {
	cases := []struct {
		in   []byte
		want tcpProtocol
	}{
		{[]byte("GET /"), tcpProtoHTTP},
		{[]byte("POST /"), tcpProtoHTTP},
		{[]byte("PRI * HT"), tcpProtoHTTP},
		{[]byte{0x16, 0x03, 0x01}, tcpProtoTLS},
		{[]byte{0x00, 0x01}, tcpProtoICE},
	}

	for _, tc := range cases {
		if got := classifyTCP(tc.in); got != tc.want {
			t.Fatalf("classifyTCP(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestClassifyUDP(t *testing.T) {
	binding := []byte{0x00, 0x01, 0x00, 0x00, 0x21, 0x12, 0xA4, 0x42}
	allocate := []byte{0x00, 0x03, 0x00, 0x00, 0x21, 0x12, 0xA4, 0x42}

	if classifyUDP(binding) != udpProtoICE {
		t.Fatalf("expected binding to route to ICE")
	}
	if classifyUDP(allocate) != udpProtoTURN {
		t.Fatalf("expected allocate to route to TURN")
	}
}

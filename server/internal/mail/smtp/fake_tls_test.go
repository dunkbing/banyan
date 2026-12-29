package smtp

import (
	"errors"
	"net"
)

type fakeTls struct{ fail bool }

func (f fakeTls) Accept(conn net.Conn) (net.Conn, TlsInfo, error) {
	if f.fail {
		return nil, TlsInfo{}, errors.New("handshake refused")
	}
	return conn, TlsInfo{Version: "TLSv1.3", Cipher: "TEST"}, nil
}

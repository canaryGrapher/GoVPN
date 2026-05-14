// Package handshake implements the four-message authenticated key exchange
// described in chapter 4 of the report.
//
//	MSG 1  ClientHello  C -> S   magic(2) version(1) clientPub(32)
//	MSG 2  ServerHello  S -> C   serverPub(32) challenge(16)
//	MSG 3  ClientAuth   C -> S   hmac(32)
//	MSG 4  ServerAck    S -> C   sessionID(8) vpnIP(4)
package handshake

import (
	"encoding/binary"
	"errors"
	"io"

	"github.com/yash/govpn/internal/crypto"
)

// Magic identifies the GoVPN wire protocol.
const Magic uint16 = 0x6756

// Version is the current protocol version.
const Version uint8 = 0x01

// ChallengeSize is the byte length of the server's random challenge nonce.
const ChallengeSize = 16

// HMACSize is the byte length of the client's HMAC-SHA256 proof.
const HMACSize = 32

// SessionIDSize is the byte length of the server-assigned session id.
const SessionIDSize = 8

// ClientHello is MSG 1.
type ClientHello struct {
	Magic     uint16
	Version   uint8
	ClientPub [crypto.KeySize]byte
}

// ServerHello is MSG 2.
type ServerHello struct {
	ServerPub [crypto.KeySize]byte
	Challenge [ChallengeSize]byte
}

// ClientAuth is MSG 3.
type ClientAuth struct {
	HMAC [HMACSize]byte
}

// ServerAck is MSG 4.
type ServerAck struct {
	SessionID [SessionIDSize]byte
	VPNIP     [4]byte
}

// ---- encoders ----

// WriteClientHello serialises and writes MSG 1.
func WriteClientHello(w io.Writer, m ClientHello) error {
	buf := make([]byte, 2+1+crypto.KeySize)
	binary.BigEndian.PutUint16(buf[0:2], m.Magic)
	buf[2] = m.Version
	copy(buf[3:], m.ClientPub[:])
	_, err := w.Write(buf)
	return err
}

// WriteServerHello serialises and writes MSG 2.
func WriteServerHello(w io.Writer, m ServerHello) error {
	buf := make([]byte, crypto.KeySize+ChallengeSize)
	copy(buf[0:crypto.KeySize], m.ServerPub[:])
	copy(buf[crypto.KeySize:], m.Challenge[:])
	_, err := w.Write(buf)
	return err
}

// WriteClientAuth serialises and writes MSG 3.
func WriteClientAuth(w io.Writer, m ClientAuth) error {
	_, err := w.Write(m.HMAC[:])
	return err
}

// WriteServerAck serialises and writes MSG 4.
func WriteServerAck(w io.Writer, m ServerAck) error {
	buf := make([]byte, SessionIDSize+4)
	copy(buf[0:SessionIDSize], m.SessionID[:])
	copy(buf[SessionIDSize:], m.VPNIP[:])
	_, err := w.Write(buf)
	return err
}

// ---- decoders ----

// ReadClientHello reads MSG 1.
func ReadClientHello(r io.Reader) (ClientHello, error) {
	var buf [2 + 1 + crypto.KeySize]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return ClientHello{}, err
	}
	m := ClientHello{
		Magic:   binary.BigEndian.Uint16(buf[0:2]),
		Version: buf[2],
	}
	copy(m.ClientPub[:], buf[3:])
	if m.Magic != Magic {
		return ClientHello{}, errors.New("handshake: bad magic")
	}
	if m.Version != Version {
		return ClientHello{}, errors.New("handshake: unsupported version")
	}
	return m, nil
}

// ReadServerHello reads MSG 2.
func ReadServerHello(r io.Reader) (ServerHello, error) {
	var buf [crypto.KeySize + ChallengeSize]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return ServerHello{}, err
	}
	var m ServerHello
	copy(m.ServerPub[:], buf[0:crypto.KeySize])
	copy(m.Challenge[:], buf[crypto.KeySize:])
	return m, nil
}

// ReadClientAuth reads MSG 3.
func ReadClientAuth(r io.Reader) (ClientAuth, error) {
	var m ClientAuth
	if _, err := io.ReadFull(r, m.HMAC[:]); err != nil {
		return ClientAuth{}, err
	}
	return m, nil
}

// ReadServerAck reads MSG 4.
func ReadServerAck(r io.Reader) (ServerAck, error) {
	var buf [SessionIDSize + 4]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return ServerAck{}, err
	}
	var m ServerAck
	copy(m.SessionID[:], buf[0:SessionIDSize])
	copy(m.VPNIP[:], buf[SessionIDSize:])
	return m, nil
}

package tunnelx

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestReadSocksAddr(t *testing.T) {
	ipv4 := []byte{127, 0, 0, 1, 0x1f, 0x90}
	host, port, err := readSocksAddr(bufio.NewReader(bytes.NewReader(ipv4)), 1)
	if err != nil {
		t.Fatal(err)
	}
	if host != "127.0.0.1" || port != 8080 {
		t.Fatalf("ipv4 = %s:%d", host, port)
	}

	domain := append([]byte{9}, []byte("localhost")...)
	domain = append(domain, 0x00, 0x50)
	host, port, err = readSocksAddr(bufio.NewReader(bytes.NewReader(domain)), 3)
	if err != nil {
		t.Fatal(err)
	}
	if host != "localhost" || port != 80 {
		t.Fatalf("domain = %s:%d", host, port)
	}

	ipv6 := append(make([]byte, 15), 1)
	ipv6 = append(ipv6, 0x00, 0x16)
	host, port, err = readSocksAddr(bufio.NewReader(bytes.NewReader(ipv6)), 4)
	if err != nil {
		t.Fatal(err)
	}
	if host != "::1" || port != 22 {
		t.Fatalf("ipv6 = %s:%d", host, port)
	}
}

func TestReadSocksAddrErrors(t *testing.T) {
	if _, _, err := readSocksAddr(bufio.NewReader(bytes.NewReader(nil)), 2); err == nil {
		t.Fatal("unsupported address type 2: want error, got nil")
	}
	if _, _, err := readSocksAddr(bufio.NewReader(bytes.NewReader([]byte{127, 0})), 1); err == nil {
		t.Fatal("truncated IPv4 address: want error, got nil")
	}
	if _, _, err := readSocksAddr(bufio.NewReader(bytes.NewReader([]byte{0x7f, 0x00})), 3); err == nil {
		t.Fatal("truncated domain address: want error, got nil")
	}
}

// --- test SSH server with direct-tcpip + remote forwarding support ---

func testHostKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

type fakeSSHD struct {
	client *ssh.Client

	mu        sync.Mutex
	forwards  []*remoteForward
	remoteTCP net.Listener
}

type remoteForward struct {
	addr string
	ln   net.Listener
}

// startFakeSSHD starts an SSH server that:
//   - accepts any password auth,
//   - dials out for "direct-tcpip" channels (local forward / SOCKS egress),
//   - answers "tcpip-forward" global requests by listening locally and
//     opening "forwarded-tcpip" channels back to the client (remote forward),
//   - answers "cancel-tcpip-forward" by closing that listener.
func startFakeSSHD(t *testing.T) *fakeSSHD {
	t.Helper()
	config := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, _ []byte) (*ssh.Permissions, error) {
			return nil, nil
		},
	}
	config.AddHostKey(testHostKey(t))

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	fd := &fakeSSHD{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			raw, err := listener.Accept()
			if err != nil {
				return
			}
			go fd.serveConn(raw, config)
		}
	}()

	// Dial the client side.
	clientConfig := &ssh.ClientConfig{
		User:            "tester",
		Auth:            []ssh.AuthMethod{ssh.Password("x")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}
	client, err := ssh.Dial("tcp", listener.Addr().String(), clientConfig)
	if err != nil {
		t.Fatal(err)
	}
	fd.client = client
	t.Cleanup(func() { _ = client.Close() })
	return fd
}

func (fd *fakeSSHD) serveConn(raw net.Conn, config *ssh.ServerConfig) {
	server, channels, requests, err := ssh.NewServerConn(raw, config)
	if err != nil {
		_ = raw.Close()
		return
	}
	defer server.Close()
	go fd.handleGlobals(server, requests)
	for ch := range channels {
		switch ch.ChannelType() {
		case "direct-tcpip":
			go handleDirectTCPIP(ch)
		default:
			_ = ch.Reject(ssh.UnknownChannelType, "unsupported channel type")
		}
	}
}

func (fd *fakeSSHD) handleGlobals(server *ssh.ServerConn, requests <-chan *ssh.Request) {
	for req := range requests {
		switch req.Type {
		case "tcpip-forward":
			fd.handleTCPIPForward(server, req)
		case "cancel-tcpip-forward":
			fd.handleCancelForward(req)
		default:
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}
}

type channelForwardMsg struct {
	Addr  string
	Rport uint32
}

func (fd *fakeSSHD) handleTCPIPForward(server *ssh.ServerConn, req *ssh.Request) {
	var msg channelForwardMsg
	if err := ssh.Unmarshal(req.Payload, &msg); err != nil {
		_ = req.Reply(false, nil)
		return
	}
	host := msg.Addr
	if host == "" {
		host = "127.0.0.1"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(mapListenHost(host), strconv.FormatUint(uint64(msg.Rport), 10)))
	if err != nil {
		_ = req.Reply(false, nil)
		return
	}
	// Reply with the allocated port (matters when Rport==0) before accepting.
	port := ln.Addr().(*net.TCPAddr).Port
	if req.WantReply {
		_ = req.Reply(true, ssh.Marshal(struct{ Port uint32 }{uint32(port)}))
	}

	rf := &remoteForward{addr: host + ":" + strconv.Itoa(port), ln: ln}
	fd.mu.Lock()
	fd.forwards = append(fd.forwards, rf)
	fd.mu.Unlock()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go fd.forwardToClient(server, conn, host, port)
		}
	}()
}

func mapListenHost(host string) string {
	if host == "0.0.0.0" || host == "::" {
		return "127.0.0.1"
	}
	return host
}

func (fd *fakeSSHD) forwardToClient(server *ssh.ServerConn, conn net.Conn, bindHost string, bindPort int) {
	defer conn.Close()
	payload := ssh.Marshal(struct {
		Addr       string
		Port       uint32
		OriginAddr string
		OriginPort uint32
	}{
		Addr:       bindHost,
		Port:       uint32(bindPort),
		OriginAddr: "127.0.0.1",
		OriginPort: 12345,
	})
	channel, reqs, err := server.OpenChannel("forwarded-tcpip", payload)
	if err != nil {
		return
	}
	if reqs != nil {
		go ssh.DiscardRequests(reqs)
	}
	go func() {
		_, _ = io.Copy(channel, conn)
		_ = channel.CloseWrite()
	}()
	_, _ = io.Copy(conn, channel)
	_ = channel.Close()
}

func (fd *fakeSSHD) handleCancelForward(req *ssh.Request) {
	var msg channelForwardMsg
	if err := ssh.Unmarshal(req.Payload, &msg); err == nil {
		addr := msg.Addr + ":" + strconv.FormatUint(uint64(msg.Rport), 10)
		fd.mu.Lock()
		for i, rf := range fd.forwards {
			if rf.addr == addr {
				_ = rf.ln.Close()
				fd.forwards = append(fd.forwards[:i], fd.forwards[i+1:]...)
				break
			}
		}
		fd.mu.Unlock()
	}
	if req.WantReply {
		_ = req.Reply(true, nil)
	}
}

func handleDirectTCPIP(newChannel ssh.NewChannel) {
	var request struct {
		DestinationAddress string
		DestinationPort    uint32
		OriginAddress      string
		OriginPort         uint32
	}
	if err := ssh.Unmarshal(newChannel.ExtraData(), &request); err != nil {
		_ = newChannel.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	conn, err := net.Dial("tcp", net.JoinHostPort(request.DestinationAddress, fmt.Sprint(request.DestinationPort)))
	if err != nil {
		_ = newChannel.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	channel, requests, err := newChannel.Accept()
	if err != nil {
		_ = conn.Close()
		return
	}
	go ssh.DiscardRequests(requests)
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(conn, channel)
		_ = closeWriteConn(conn)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(channel, conn)
		_ = channel.CloseWrite()
		done <- struct{}{}
	}()
	<-done
	_ = channel.Close()
	_ = conn.Close()
}

func closeWriteConn(c net.Conn) error {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return c.Close()
}

// startEchoServer echoes everything back and returns its address.
func startEchoServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
	return ln.Addr().String()
}

func echoRoundTrip(t *testing.T, addr, payload string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, payload); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if string(buf) != payload {
		t.Fatalf("echo = %q, want %q", buf, payload)
	}
	_ = conn.Close()
}

func waitForBytes(t *testing.T, f *Forward, wantRX, wantTX int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rx, tx := f.Bytes()
		if rx >= wantRX && tx >= wantTX {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	rx, tx := f.Bytes()
	t.Fatalf("Bytes() = rx:%d tx:%d, want at least rx:%d tx:%d", rx, tx, wantRX, wantTX)
}

// --- tests ---

func TestStartLocalForwardEcho(t *testing.T) {
	fd := startFakeSSHD(t)
	echoAddr := startEchoServer(t)

	fwd, err := StartLocal(fd.client, "127.0.0.1:0", echoAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer fwd.Close()

	const payload = "hello-local-forward"
	echoRoundTrip(t, fwd.Addr(), payload)
	// Local forward: client->server bytes count as tx, replies as rx.
	waitForBytes(t, fwd, int64(len(payload)), int64(len(payload)))
}

func TestStartRemoteForwardEcho(t *testing.T) {
	fd := startFakeSSHD(t)
	echoAddr := startEchoServer(t)

	// Port 0: server allocates; StartRemote discovers it via Addr().
	fwd, err := StartRemote(fd.client, "127.0.0.1:0", echoAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer fwd.Close()

	remoteAddr := fwd.Addr()
	// The client (x/crypto/ssh) reports 0.0.0.0:port for 127.0.0.1 binds in
	// some paths; normalize to loopback for dialing.
	if host, port, err := net.SplitHostPort(remoteAddr); err == nil && (host == "0.0.0.0" || host == "::" || host == "") {
		remoteAddr = net.JoinHostPort("127.0.0.1", port)
	}

	const payload = "hello-remote-forward"
	echoRoundTrip(t, remoteAddr, payload)
	// Remote forward swaps counters: traffic initiated from the server side.
	waitForBytes(t, fwd, int64(len(payload)), int64(len(payload)))
}

func TestStartSOCKS5Echo(t *testing.T) {
	fd := startFakeSSHD(t)
	echoAddr := startEchoServer(t)
	host, portText, err := net.SplitHostPort(echoAddr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}

	fwd, err := StartSOCKS5(fd.client, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer fwd.Close()

	conn, err := net.DialTimeout("tcp", fwd.Addr(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	// Greeting: version 5, one method (no-auth).
	if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
		t.Fatal(err)
	}
	greet := make([]byte, 2)
	if _, err := io.ReadFull(conn, greet); err != nil {
		t.Fatalf("read greeting: %v", err)
	}
	if greet[0] != 5 || greet[1] != 0 {
		t.Fatalf("greeting reply = %v, want [5 0]", greet)
	}

	// CONNECT request to the echo server via IPv4 address type.
	var req []byte
	req = append(req, 5, 1, 0, 1)
	ip := net.ParseIP(host).To4()
	req = append(req, ip...)
	req = append(req, byte(port>>8), byte(port))
	if _, err := conn.Write(req); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 10)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("read connect reply: %v", err)
	}
	if reply[0] != 5 || reply[1] != 0 {
		t.Fatalf("connect reply = %v, want REP=0", reply)
	}

	const payload = "hello-socks5"
	if _, err := io.WriteString(conn, payload); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if string(buf) != payload {
		t.Fatalf("echo = %q, want %q", buf, payload)
	}
	waitForBytes(t, fwd, int64(len(payload)), int64(len(payload)))
}

func TestSOCKS5RejectsBadVersionAndNoAuth(t *testing.T) {
	fd := startFakeSSHD(t)
	fwd, err := StartSOCKS5(fd.client, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer fwd.Close()

	// Wrong version byte: server just drops the connection.
	conn, err := net.DialTimeout("tcp", fwd.Addr(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = conn.Write([]byte{4, 1, 0})
	buf := make([]byte, 1)
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("bad version: want closed connection, read succeeded")
	}
	_ = conn.Close()

	// No acceptable method (only GSSAPI=1): server replies 0xFF then closes.
	conn2, err := net.DialTimeout("tcp", fwd.Addr(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn2.Close()
	_ = conn2.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = conn2.Write([]byte{5, 1, 1})
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn2, reply); err != nil {
		t.Fatalf("read no-auth reply: %v", err)
	}
	if reply[0] != 5 || reply[1] != 0xff {
		t.Fatalf("no-auth reply = %v, want [5 255]", reply)
	}
}

func TestForwardCloseIdempotentAndStopsListening(t *testing.T) {
	fd := startFakeSSHD(t)
	echoAddr := startEchoServer(t)

	fwd, err := StartLocal(fd.client, "127.0.0.1:0", echoAddr)
	if err != nil {
		t.Fatal(err)
	}
	addr := fwd.Addr()

	if err := fwd.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := fwd.Close(); err != nil {
		t.Fatalf("second Close (idempotent): %v", err)
	}
	if _, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		t.Fatal("dial after Close succeeded, want refusal")
	}
}

func TestForwardCloseTerminatesInFlight(t *testing.T) {
	fd := startFakeSSHD(t)
	echoAddr := startEchoServer(t)

	fwd, err := StartLocal(fd.client, "127.0.0.1:0", echoAddr)
	if err != nil {
		t.Fatal(err)
	}

	conn, err := net.DialTimeout("tcp", fwd.Addr(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, "ping"); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}

	// Closing the forward must tear down the live proxied connection.
	if err := fwd.Close(); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("read after Forward.Close succeeded, want error")
	}
}

func TestStartLocalListenError(t *testing.T) {
	fd := startFakeSSHD(t)
	echoAddr := startEchoServer(t)

	// Occupy a port, then try to forward on the same address.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if _, err := StartLocal(fd.client, ln.Addr().String(), echoAddr); err == nil {
		t.Fatal("StartLocal on occupied port: want error, got nil")
	}
	if _, err := StartSOCKS5(fd.client, ln.Addr().String()); err == nil {
		t.Fatal("StartSOCKS5 on occupied port: want error, got nil")
	}
}

package tunnelx

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
)

type Kind int

const (
	Local Kind = iota
	Remote
	Dynamic
)

type Forward struct {
	Kind   Kind
	Listen string
	Target string

	ln     net.Listener
	once   sync.Once
	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	rx, tx atomic.Int64
}

func StartLocal(client *ssh.Client, listen, target string) (*Forward, error) {
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, err
	}
	f := newForward(Local, listen, target, ln)
	go f.acceptLocal(client, target)
	return f, nil
}

func StartRemote(client *ssh.Client, listen, target string) (*Forward, error) {
	ln, err := client.Listen("tcp", listen)
	if err != nil {
		return nil, err
	}
	f := newForward(Remote, listen, target, ln)
	go f.acceptRemote(target)
	return f, nil
}

func StartSOCKS5(client *ssh.Client, listen string) (*Forward, error) {
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, err
	}
	f := newForward(Dynamic, listen, "", ln)
	go f.acceptSOCKS(client)
	return f, nil
}

func newForward(kind Kind, listen, target string, ln net.Listener) *Forward {
	return &Forward{
		Kind:   kind,
		Listen: listen,
		Target: target,
		ln:     ln,
		conns:  make(map[net.Conn]struct{}),
	}
}

func (f *Forward) Addr() string {
	if f.ln != nil {
		return f.ln.Addr().String()
	}
	return f.Listen
}

func (f *Forward) Bytes() (rx, tx int64) {
	return f.rx.Load(), f.tx.Load()
}

func (f *Forward) Close() error {
	var err error
	f.once.Do(func() {
		if f.ln != nil {
			err = f.ln.Close()
		}
		f.mu.Lock()
		conns := f.conns
		f.conns = nil
		f.mu.Unlock()
		for c := range conns {
			c.Close()
		}
	})
	return err
}

func (f *Forward) track(c net.Conn) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.conns == nil {
		return false
	}
	f.conns[c] = struct{}{}
	return true
}

func (f *Forward) untrack(c net.Conn) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.conns != nil {
		delete(f.conns, c)
	}
}

func (f *Forward) proxy(clientConn, remoteConn net.Conn, clientReader io.Reader, swapBytes bool) {
	defer f.untrack(clientConn)
	defer f.untrack(remoteConn)
	defer clientConn.Close()
	defer remoteConn.Close()

	// Local and SOCKS forwards receive on the client connection; a remote
	// forward is the other way round, because the initiating side is the SSH
	// server. Swap the counters so the UI's ↓rx/↑tx means the same thing.
	first := func(n int64) {
		if swapBytes {
			f.rx.Add(n)
		} else {
			f.tx.Add(n)
		}
	}
	second := func(n int64) {
		if swapBytes {
			f.tx.Add(n)
		} else {
			f.rx.Add(n)
		}
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		// Count as bytes flow, not when the direction closes: the UI polls
		// Bytes() while long-lived tunnels are still open.
		_, _ = io.Copy(countWriter{w: remoteConn, add: first}, clientReader)
		closeWrite(remoteConn)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(countWriter{w: clientConn, add: second}, remoteConn)
		closeWrite(clientConn)
	}()
	wg.Wait()
}

// countWriter forwards writes and reports each chunk to add(), so tunnel
// byte counters stay live instead of only updating at connection close.
type countWriter struct {
	w   io.Writer
	add func(int64)
}

func (c countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	if n > 0 {
		c.add(int64(n))
	}
	return n, err
}

func (f *Forward) acceptLocal(client *ssh.Client, target string) {
	for {
		local, err := f.ln.Accept()
		if err != nil {
			return
		}
		if !f.track(local) {
			local.Close()
			return
		}
		go func() {
			remote, err := client.Dial("tcp", target)
			if err != nil {
				f.untrack(local)
				local.Close()
				return
			}
			if !f.track(remote) {
				f.untrack(local)
				local.Close()
				remote.Close()
				return
			}
			f.proxy(local, remote, local, false)
		}()
	}
}

func (f *Forward) acceptRemote(target string) {
	for {
		remote, err := f.ln.Accept()
		if err != nil {
			return
		}
		if !f.track(remote) {
			remote.Close()
			return
		}
		go func() {
			local, err := net.Dial("tcp", target)
			if err != nil {
				f.untrack(remote)
				remote.Close()
				return
			}
			if !f.track(local) {
				f.untrack(remote)
				remote.Close()
				local.Close()
				return
			}
			f.proxy(remote, local, remote, true)
		}()
	}
}

func (f *Forward) acceptSOCKS(client *ssh.Client) {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		// Track before the handshake: a client that connects and then stays
		// silent must still be reachable from Forward.Close.
		if !f.track(conn) {
			conn.Close()
			return
		}
		go f.handleSOCKS(client, conn)
	}
}

func (f *Forward) handleSOCKS(client *ssh.Client, conn net.Conn) {
	defer f.untrack(conn)
	defer conn.Close()

	// A stalled SOCKS handshake must not hold the connection (and its
	// goroutine) until the process exits.
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	br := bufio.NewReader(conn)
	ver, err := br.ReadByte()
	if err != nil || ver != 5 {
		return
	}
	n, err := br.ReadByte()
	if err != nil {
		return
	}
	methods := make([]byte, int(n))
	if _, err := io.ReadFull(br, methods); err != nil {
		return
	}
	noAuth := false
	for _, method := range methods {
		if method == 0 {
			noAuth = true
			break
		}
	}
	if !noAuth {
		_, _ = conn.Write([]byte{5, 0xff})
		return
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return
	}

	head := make([]byte, 4)
	if _, err := io.ReadFull(br, head); err != nil {
		return
	}
	if head[0] != 5 || head[1] != 1 {
		socksReply(conn, 7) // command not supported
		return
	}

	host, port, err := readSocksAddr(br, head[3])
	if err != nil {
		socksReply(conn, 8) // address type not supported
		return
	}
	// The handshake is done; the outbound dial has its own SSH timeouts.
	_ = conn.SetDeadline(time.Time{})

	remote, err := client.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		socksReply(conn, 5) // connection refused
		return
	}
	if !f.track(remote) {
		remote.Close()
		return
	}

	socksReply(conn, 0)
	f.proxy(conn, remote, br, false)
}

func readSocksAddr(r *bufio.Reader, atyp byte) (string, int, error) {
	var host string

	switch atyp {
	case 1:
		ip := make([]byte, 4)
		if _, err := io.ReadFull(r, ip); err != nil {
			return "", 0, err
		}
		host = net.IP(ip).String()
	case 3:
		n, err := r.ReadByte()
		if err != nil {
			return "", 0, err
		}
		name := make([]byte, int(n))
		if _, err := io.ReadFull(r, name); err != nil {
			return "", 0, err
		}
		host = string(name)
	case 4:
		ip := make([]byte, 16)
		if _, err := io.ReadFull(r, ip); err != nil {
			return "", 0, err
		}
		host = net.IP(ip).String()
	default:
		return "", 0, fmt.Errorf("unsupported address type %d", atyp)
	}

	var pb [2]byte
	if _, err := io.ReadFull(r, pb[:]); err != nil {
		return "", 0, err
	}
	port := int(binary.BigEndian.Uint16(pb[:]))
	return host, port, nil
}

func socksReply(w io.Writer, rep byte) {
	_, _ = w.Write([]byte{5, rep, 0, 1, 0, 0, 0, 0, 0, 0})
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}

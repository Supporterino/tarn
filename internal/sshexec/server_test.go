package sshexec

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	testUser = "root"
	testPass = "s3cret!"
)

// serverConfig is what newTestServer's options set.
type serverConfig struct {
	user, pass string
	passwordOK bool
	authKeys   []ssh.PublicKey
	hostKey    ssh.Signer
	extraKeys  []ssh.Signer

	dropAfterFirstCommand bool
	dropDuringHang        bool
	ignoreKeepalive       bool
	onHang                func()
	authDelay             time.Duration
	openDelay             time.Duration
	pipeline              func(line string) (status uint32, stdout, stderr string)
}

type serverOption func(*serverConfig)

// withPassword makes the server accept user/pass.
func withPassword(user, pass string) serverOption {
	return func(c *serverConfig) { c.user, c.pass, c.passwordOK = user, pass, true }
}

// withAuthorizedKey makes the server accept public key authentication with key.
func withAuthorizedKey(key ssh.PublicKey) serverOption {
	return func(c *serverConfig) { c.authKeys = append(c.authKeys, key) }
}

// withHostKey sets the server's host key signer.
func withHostKey(s ssh.Signer) serverOption {
	return func(c *serverConfig) { c.hostKey = s }
}

// withExtraHostKeys adds host keys of other types next to the one from withHostKey.
func withExtraHostKeys(s ...ssh.Signer) serverOption {
	return func(c *serverConfig) { c.extraKeys = append(c.extraKeys, s...) }
}

// withDropAfterFirstCommand makes the server close the TCP connection of the first command it
// completes (once per server), after the exit status was sent.
func withDropAfterFirstCommand() serverOption {
	return func(c *serverConfig) { c.dropAfterFirstCommand = true }
}

// withDropDuringHang makes the server close the TCP connection as soon as a hang command starts.
func withDropDuringHang() serverOption {
	return func(c *serverConfig) { c.dropDuringHang = true }
}

// withIgnoreKeepalive makes the server read keepalive@openssh.com requests and never reply.
func withIgnoreKeepalive() serverOption {
	return func(c *serverConfig) { c.ignoreKeepalive = true }
}

// withOnHang calls f when a hang command starts, before it waits for a signal.
func withOnHang(f func()) serverOption {
	return func(c *serverConfig) { c.onHang = f }
}

// withAuthDelay makes every password check take d, so handshakes that run in parallel overlap.
func withAuthDelay(d time.Duration) serverOption {
	return func(c *serverConfig) { c.authDelay = d }
}

// withOpenDelay sets how late the server answers the one session open that follows setting
// testServer.slowOpen.
func withOpenDelay(d time.Duration) serverOption {
	return func(c *serverConfig) { c.openDelay = d }
}

// withPipeline answers every exec line that contains " | " with f instead of dispatching it.
func withPipeline(f func(line string) (uint32, string, string)) serverOption {
	return func(c *serverConfig) { c.pipeline = f }
}

// testServer is an in-process ssh server. It never runs a program: exec requests are parsed
// with splitWords and answered by scripted handlers (see exec).
type testServer struct {
	ln      net.Listener
	hostPub ssh.PublicKey

	cfg serverConfig

	accepted, open, execs, keepalives atomic.Int32
	authing, maxAuthing               atomic.Int32  // password checks in flight now, and at most (withAuthDelay)
	dropped                           atomic.Bool   // the one-time drop of withDropAfterFirstCommand was used
	slowOpen                          atomic.Bool   // set: the next session open is answered after cfg.openDelay
	delayed                           chan struct{} // receives once when a slow open was taken (buffered 1)

	mu    sync.Mutex
	conns []net.Conn
	lines []string
	words map[string]int // exec count per program word

	wg sync.WaitGroup
}

func newSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// newTestServer starts a server on 127.0.0.1:0. Without auth options it accepts testUser /
// testPass. Its cleanup closes every connection and waits for all server goroutines; register
// client cleanups after it so clients close first.
func newTestServer(t *testing.T, opts ...serverOption) *testServer {
	t.Helper()
	var sc serverConfig
	for _, o := range opts {
		o(&sc)
	}
	if !sc.passwordOK && len(sc.authKeys) == 0 {
		withPassword(testUser, testPass)(&sc)
	}
	if sc.hostKey == nil {
		sc.hostKey = newSigner(t)
	}

	s := &testServer{hostPub: sc.hostKey.PublicKey(), cfg: sc, words: map[string]int{}, delayed: make(chan struct{}, 1)}
	cfg := &ssh.ServerConfig{}
	cfg.AddHostKey(sc.hostKey)
	for _, k := range sc.extraKeys {
		cfg.AddHostKey(k)
	}
	if sc.passwordOK {
		cfg.PasswordCallback = func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			if sc.authDelay > 0 {
				n := s.authing.Add(1)
				defer s.authing.Add(-1)
				for m := s.maxAuthing.Load(); n > m && !s.maxAuthing.CompareAndSwap(m, n); m = s.maxAuthing.Load() {
				}
				time.Sleep(sc.authDelay)
			}
			if c.User() == sc.user && string(pw) == sc.pass {
				return nil, nil
			}
			return nil, errors.New("denied")
		}
	}
	if len(sc.authKeys) > 0 {
		cfg.PublicKeyCallback = func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			for _, k := range sc.authKeys {
				if string(k.Marshal()) == string(key.Marshal()) {
					return nil, nil
				}
			}
			return nil, errors.New("denied")
		}
	}

	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.ln = ln
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			s.accepted.Add(1)
			s.open.Add(1)
			s.mu.Lock()
			s.conns = append(s.conns, nc)
			s.mu.Unlock()
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer s.open.Add(-1)
				s.serveConn(nc, cfg)
			}()
		}
	}()
	t.Cleanup(s.close)
	return s
}

func (s *testServer) close() {
	_ = s.ln.Close()
	s.dropAll()
	s.wg.Wait()
}

// dropAll closes every TCP connection accepted so far; the listener keeps accepting.
func (s *testServer) dropAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		_ = c.Close()
	}
}

// execCount returns how many exec requests ran program word (for example "hang").
func (s *testServer) execCount(word string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.words[word]
}

// Host and Port are the listening address.
func (s *testServer) Host() string { return "127.0.0.1" }
func (s *testServer) Port() int    { return s.ln.Addr().(*net.TCPAddr).Port }

// Lines returns the exec payloads received so far.
func (s *testServer) Lines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.lines)
}

// options returns client options for this server with the default password login.
func (s *testServer) options() Options {
	return Options{
		Host: s.Host(), Port: s.Port(), Username: testUser, Password: testPass,
		ReadyTimeout: 5 * time.Second,
	}
}

func (s *testServer) serveConn(nc net.Conn, cfg *ssh.ServerConfig) {
	defer func() { _ = nc.Close() }()
	sc, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		return
	}
	defer func() { _ = sc.Close() }()
	s.wg.Add(1)
	go func() { // global requests: count keep-alives, answer them unless told to ignore
		defer s.wg.Done()
		for req := range reqs {
			if req.Type == "keepalive@openssh.com" {
				s.keepalives.Add(1)
				if s.cfg.ignoreKeepalive {
					continue
				}
			}
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}()
	accept := func(nch ssh.NewChannel) {
		ch, creqs, err := nch.Accept()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.serveSession(ch, creqs, func() { _ = nc.Close() })
		}()
	}
	for nch := range chans {
		if nch.ChannelType() != "session" {
			_ = nch.Reject(ssh.UnknownChannelType, "only session channels")
			continue
		}
		if s.slowOpen.CompareAndSwap(true, false) {
			// Answer this one open late, off the loop so other channels are served meanwhile.
			s.delayed <- struct{}{}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				time.Sleep(s.cfg.openDelay)
				accept(nch)
			}()
			continue
		}
		accept(nch)
	}
}

// serveSession handles the requests of one session channel. exec runs in its own goroutine so
// a "signal" request can reach a running "hang".
func (s *testServer) serveSession(ch ssh.Channel, reqs <-chan *ssh.Request, drop func()) {
	defer func() { _ = ch.Close() }()
	signalled := make(chan struct{}, 1)
	closed := make(chan struct{})
	var execWG sync.WaitGroup
	defer execWG.Wait()
	for req := range reqs {
		switch req.Type {
		case "exec":
			var p struct{ Command string }
			if err := ssh.Unmarshal(req.Payload, &p); err != nil {
				_ = req.Reply(false, nil)
				continue
			}
			s.execs.Add(1)
			s.mu.Lock()
			s.lines = append(s.lines, p.Command)
			s.mu.Unlock()
			_ = req.Reply(true, nil)
			execWG.Add(1)
			go func() {
				defer execWG.Done()
				s.exec(ch, p.Command, signalled, closed, drop)
			}()
		case "signal":
			select {
			case signalled <- struct{}{}:
			default:
			}
		default:
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}
	close(closed)
}

// exec answers one command line. It strips an optional "cd dir &&" prefix, "sudo -n" and
// "env K=V..." and dispatches on the program: echo, cat, fail, sigkill, hang; anything else
// gets stderr and status 127.
func (s *testServer) exec(ch ssh.Channel, line string, signalled, closed <-chan struct{}, drop func()) {
	defer func() {
		_ = ch.Close()
		if s.cfg.dropAfterFirstCommand && s.dropped.CompareAndSwap(false, true) {
			drop()
		}
	}()
	if s.cfg.pipeline != nil && strings.Contains(line, " | ") {
		status, stdout, stderr := s.cfg.pipeline(line)
		_, _ = io.WriteString(ch, stdout)
		writeExit(ch, status, stderr)
		return
	}
	words, err := splitWords(line)
	if err != nil {
		writeExit(ch, 2, "bad line\n")
		return
	}
	if i := slices.Index(words, "&&"); i >= 0 {
		words = words[i+1:]
	}
	if len(words) >= 2 && words[0] == "sudo" && words[1] == "-n" {
		words = words[2:]
	}
	if len(words) > 0 && words[0] == "env" {
		words = words[1:]
		for len(words) > 0 && strings.Contains(words[0], "=") {
			words = words[1:]
		}
	}
	if len(words) == 0 {
		writeExit(ch, 127, "empty command\n")
		return
	}
	s.mu.Lock()
	s.words[words[0]]++
	s.mu.Unlock()
	switch words[0] {
	case "echo":
		_, _ = io.WriteString(ch, strings.Join(words[1:], " ")+"\n")
		sendStatus(ch, 0)
	case "cat":
		_, _ = io.Copy(ch, ch)
		sendStatus(ch, 0)
	case "fail":
		writeExit(ch, 3, "bad thing\n")
	case "sigkill":
		sendSignal(ch, "KILL")
	case "hang":
		if s.cfg.dropDuringHang {
			drop()
			return
		}
		if s.cfg.onHang != nil {
			s.cfg.onHang()
		}
		select {
		case <-signalled:
			sendSignal(ch, "KILL")
		case <-closed:
		}
	default:
		writeExit(ch, 127, words[0]+": command not found\n")
	}
}

func writeExit(ch ssh.Channel, status uint32, stderr string) {
	_, _ = io.WriteString(ch.Stderr(), stderr)
	sendStatus(ch, status)
}

func sendStatus(ch ssh.Channel, status uint32) {
	_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
}

func sendSignal(ch ssh.Channel, sig string) {
	_, _ = ch.SendRequest("exit-signal", false, ssh.Marshal(struct {
		Signal      string
		CoreDumped  bool
		Error, Lang string
	}{Signal: sig}))
}

// blackholeProxy forwards TCP connections to target until frozen is set, then silently drops
// every byte the client sends without closing anything: a host that died mid-command, never
// seeing a kill or a close. The server's own bytes still pass, so the exec reply of the command
// that sets frozen is never lost. It returns the host and port to dial.
func blackholeProxy(t *testing.T, target string, frozen *atomic.Bool) (string, int) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var (
		mu    sync.Mutex
		conns []net.Conn
		wg    sync.WaitGroup
	)
	pipe := func(dst, src net.Conn, drop *atomic.Bool) {
		defer wg.Done()
		buf := make([]byte, 32<<10)
		for {
			n, err := src.Read(buf)
			if n > 0 && (drop == nil || !drop.Load()) {
				if _, werr := dst.Write(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			u, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", target)
			if err != nil {
				_ = c.Close()
				continue
			}
			mu.Lock()
			conns = append(conns, c, u)
			mu.Unlock()
			wg.Add(2)
			go pipe(u, c, frozen)
			go pipe(c, u, nil)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		for _, c := range conns {
			_ = c.Close()
		}
		mu.Unlock()
		wg.Wait()
	})
	return "127.0.0.1", ln.Addr().(*net.TCPAddr).Port
}

// silentListener accepts TCP connections and never speaks ssh, until cleanup. It returns the
// host and port.
func silentListener(t *testing.T) (string, int) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var (
		mu    sync.Mutex
		conns []net.Conn
		wg    sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return "127.0.0.1", ln.Addr().(*net.TCPAddr).Port
}

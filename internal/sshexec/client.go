package sshexec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/Supporterino/tarn/internal/command"
)

// ErrClosed is returned (possibly wrapped) by [Client.Run] after [Client.Close].
var ErrClosed = errors.New("sshexec: client closed")

// reuseEnv is the upstream variable that turns connection sharing off when set to "0".
const reuseEnv = "SSH_REUSE_CONNECTION"

// Deps are the collaborators of a [Client]; the zero value is usable.
type Deps struct {
	// Logger receives debug records carrying only host, port and username. Nil discards.
	Logger *slog.Logger
	// LookupEnv reads the environment, once, in [New]. Nil means no variable is set.
	LookupEnv func(string) (string, bool)
	// SudoPath is the sudo program for Cmd.Sudo; empty means "sudo".
	SudoPath string
}

// Client runs commands on one remote host over ssh. It connects on the first Run and shares
// that connection between all commands (unless SSH_REUSE_CONNECTION=0). A Client is safe for
// concurrent use and must be created with [New].
//
// Ported from src/utils/zfs_ssh_exec_client.js SshClient.
type Client struct {
	opts     Options
	cfg      *ssh.ClientConfig
	logger   *slog.Logger
	sudoPath string
	reuse    bool

	killGrace time.Duration // how long a killed command may take to be acknowledged before the connection is dropped

	dialSem chan struct{} // capacity 1: one dial at a time, acquired with ctx

	mu     sync.Mutex
	link   *link // shared connection, nil until the first Run and after it was lost
	closed bool
	wg     sync.WaitGroup // client-owned goroutines: one watcher and one keep-alive loop per link
}

// link is an ssh connection with the channel that closes when the connection ends, however it
// ends. dead is nil when connection reuse is off.
type link struct {
	conn *ssh.Client
	dead chan struct{}
}

var _ command.Runner = (*Client)(nil)

// New validates opts and returns a Client. It never connects: authentication and host key
// settings are checked here, the network is touched by the first Run. Errors name the
// sshConnection key at fault and never contain secrets.
func New(opts Options, deps Deps) (*Client, error) {
	if opts.Host == "" {
		return nil, errors.New("sshexec: sshConnection.host is required")
	}
	auth, err := authMethods(opts)
	if err != nil {
		return nil, fmt.Errorf("sshexec: %w", err)
	}
	hostKey, err := hostKeyCallback(opts)
	if err != nil {
		return nil, fmt.Errorf("sshexec: %w", err)
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	reuse := true
	if deps.LookupEnv != nil {
		if v, ok := deps.LookupEnv(reuseEnv); ok && v == "0" {
			reuse = false
		}
	}
	return &Client{
		opts: opts,
		cfg: &ssh.ClientConfig{
			User: opts.Username, Auth: auth, HostKeyCallback: hostKey,
			HostKeyAlgorithms: hostKeyAlgorithms(opts, hostKey, net.JoinHostPort(opts.Host, strconv.Itoa(opts.Port))),
		},
		logger:   logger,
		sudoPath: deps.SudoPath,
		reuse:    reuse,
		dialSem:  make(chan struct{}, 1),

		killGrace: 5 * time.Second,
	}, nil
}

// Run runs c on the remote host in a new exec session and waits for it. A non-zero exit
// status returns the Result and an [*command.ExitError]; a timeout or cancellation kills the
// remote command and returns an [*command.ExitError] as well. A command that cannot be sent
// (NUL byte, bad environment entry), a connection failure and a connection lost mid-command
// are plain errors with ExitCode -1. After [Client.Close] the error wraps [ErrClosed].
func (c *Client) Run(ctx context.Context, cmd command.Cmd) (command.Result, error) {
	fail := command.Result{ExitCode: -1}
	if err := validateCmd(cmd); err != nil {
		return fail, err
	}
	if err := ctx.Err(); err != nil {
		return fail, fmt.Errorf("sshexec: run %s: %w", cmd.Name, err)
	}
	line := remoteLine(c.sudoPath, cmd)

	l, err := c.getConn(ctx)
	if err != nil {
		return fail, err
	}
	if !c.reuse {
		defer c.closeConn(l.conn)
	}

	runCtx := ctx
	if cmd.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeoutCause(ctx, cmd.Timeout, command.ErrTimeout)
		defer cancel()
	}
	res, err := runSession(runCtx, l.conn, cmd, line, c.killGrace, func() { c.discard(l) })
	if c.reuse && openSessionFailed(err) && ctx.Err() == nil {
		// The connection looked open but is not: redial once. No command was started, so
		// the retry cannot run anything twice. Upstream's _rexec retries without end.
		c.discard(l)
		if l, err = c.getConn(ctx); err != nil {
			return fail, err
		}
		res, err = runSession(runCtx, l.conn, cmd, line, c.killGrace, func() { c.discard(l) })
	}
	if c.reuse && err != nil && connectionLost(err) {
		c.discard(l)
		if !openSessionFailed(err) && !errors.Is(err, errStartCommand) {
			err = fmt.Errorf("sshexec: connection to %s lost while the command was running: %w", c.addr(), errors.Unwrap(err))
		}
	}
	return res, err
}

// openSessionFailed reports whether err says the exec session could not be opened because the
// connection is broken (an explicit refusal by the server leaves the connection usable).
// session.go wraps that failure with errOpenSession.
func openSessionFailed(err error) bool {
	var oce *ssh.OpenChannelError
	return errors.Is(err, errOpenSession) && !errors.As(err, &oce)
}

// connectionLost reports whether err means the connection itself is gone: the transport ended
// before the command's exit status arrived.
func connectionLost(err error) bool {
	var missing *ssh.ExitMissingError
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.As(err, &missing)
}

// discard closes l and forgets it, unless a newer connection has replaced it.
func (c *Client) discard(l *link) {
	c.mu.Lock()
	if c.link == l {
		c.link = nil
	}
	c.mu.Unlock()
	c.closeConn(l.conn)
}

// Close closes the shared connection. Later calls to Run fail with [ErrClosed]. It is safe to
// call more than once and always returns nil: closing a connection that is already dead is not
// an error worth reporting.
func (c *Client) Close() error {
	c.mu.Lock()
	c.closed = true
	l := c.link
	c.link = nil
	c.mu.Unlock()
	if l != nil {
		c.closeConn(l.conn) // ends the watcher and the keep-alive loop
	}
	c.wg.Wait()
	return nil
}

// current returns the shared connection, or [ErrClosed] after Close. A connection that has
// ended is dropped and reported as nil, so the caller dials a new one.
func (c *Client) current() (*link, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, ErrClosed
	}
	if l := c.link; l != nil {
		select {
		case <-l.dead:
			c.link = nil
			c.logger.Debug("ssh connection lost, reconnecting", "host", c.opts.Host, "port", c.opts.Port, "username", c.opts.Username)
		default:
			return l, nil
		}
	}
	return nil, nil
}

// getConn returns the connection to run on: the shared one, dialled once however many callers
// arrive together, or a fresh one when connection reuse is off.
func (c *Client) getConn(ctx context.Context) (*link, error) {
	if c.reuse {
		if conn, err := c.current(); conn != nil || err != nil {
			return conn, err
		}
	} else if _, err := c.current(); err != nil {
		return nil, err
	}

	if c.reuse { // without reuse every caller dials its own connection, in parallel
		select {
		case c.dialSem <- struct{}{}:
			defer func() { <-c.dialSem }()
		case <-ctx.Done():
			return nil, fmt.Errorf("sshexec: connecting to %s: %w", c.addr(), ctx.Err())
		}
		// another caller may have dialled while we waited
		if conn, err := c.current(); conn != nil || err != nil {
			return conn, err
		}
	}

	conn, err := c.dial(ctx)
	if err != nil {
		return nil, err
	}
	l := &link{conn: conn}
	if !c.reuse {
		return l, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		c.closeConn(conn)
		return nil, ErrClosed
	}
	l.dead = make(chan struct{})
	c.link = l
	c.wg.Go(func() {
		_ = conn.Wait()
		close(l.dead)
	})
	if iv := c.opts.KeepaliveInterval; iv > 0 {
		c.wg.Go(func() { c.keepalive(l, iv) })
	}
	return l, nil
}

func (c *Client) addr() string {
	return net.JoinHostPort(c.opts.Host, strconv.Itoa(c.opts.Port))
}

// dial opens a connection and completes the ssh handshake and authentication within
// ReadyTimeout and ctx. The deadline is set on the net.Conn because ssh.ClientConfig.Timeout
// only covers the TCP dial; cancellation unblocks a stuck handshake the same way.
//
// Ported from src/utils/zfs_ssh_exec_client.js SshClient connect (readyTimeout).
func (c *Client) dial(ctx context.Context) (*ssh.Client, error) {
	addr := c.addr()
	c.logger.Debug("ssh connecting", "host", c.opts.Host, "port", c.opts.Port, "username", c.opts.Username)

	dctx := ctx
	if rt := c.opts.ReadyTimeout; rt > 0 {
		var cancel context.CancelFunc
		dctx, cancel = context.WithTimeout(ctx, rt)
		defer cancel()
	}
	fail := func(err error) (*ssh.Client, error) {
		switch {
		case ctx.Err() != nil:
			err = ctx.Err()
		case dctx.Err() != nil:
			err = fmt.Errorf("ssh handshake timeout after %s (sshConnection.readyTimeout)", c.opts.ReadyTimeout)
		}
		return nil, fmt.Errorf("sshexec: connecting to %s as %s: %w", addr, c.opts.Username, err)
	}

	nc, err := (&net.Dialer{}).DialContext(dctx, "tcp", addr)
	if err != nil {
		return fail(err)
	}
	if dl, ok := dctx.Deadline(); ok {
		_ = nc.SetDeadline(dl)
	}
	stop := context.AfterFunc(dctx, func() { _ = nc.SetDeadline(time.Unix(1, 0)) })
	sc, chans, reqs, err := ssh.NewClientConn(nc, addr, c.cfg)
	stop()
	if err != nil {
		_ = nc.Close()
		return fail(err)
	}
	_ = nc.SetDeadline(time.Time{})
	c.logger.Debug("ssh connected", "host", c.opts.Host, "port", c.opts.Port, "username", c.opts.Username)
	return ssh.NewClient(sc, chans, reqs), nil
}

// closeConn closes conn and logs it. Errors from closing are dropped: the connection is gone
// either way.
func (c *Client) closeConn(conn io.Closer) {
	_ = conn.Close()
	c.logger.Debug("ssh closed", "host", c.opts.Host, "port", c.opts.Port, "username", c.opts.Username)
}

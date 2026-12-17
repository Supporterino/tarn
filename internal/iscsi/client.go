package iscsi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

const (
	defaultTimeout = 30 * time.Second
	// noMatchHost keeps an empty lookup result from matching a session portal.
	noMatchHost = "--------------------------------------"
	// dbFailure is the iscsiadm stderr text of a transient node database failure.
	dbFailure     = "Could not execute operation on all records: encountered iSCSI database failure"
	dbRetries     = 5
	dbRetryDelay  = time.Second
	exitNoSession = 21
	exitLoggedIn  = 15
)

// Options configures [New].
type Options struct {
	// Runner runs iscsiadm. Required.
	Runner command.Runner
	// Timeout bounds every command; 0 means 30 s.
	Timeout time.Duration
	// Logger receives the "executing iscsi command" lines; nil discards them.
	Logger *slog.Logger
	// LookupHost resolves a host name; nil uses [net.DefaultResolver].
	LookupHost func(ctx context.Context, host string) ([]string, error)
}

// Client drives iscsiadm over a [command.Runner]. It is safe for concurrent use when its Runner
// is.
type Client struct {
	runner  command.Runner
	timeout time.Duration
	log     *slog.Logger
	lookup  func(ctx context.Context, host string) ([]string, error)
}

// Attribute is one node database attribute; [Client.CreateNodeDBEntry] applies them in order.
type Attribute struct{ Name, Value string }

// New returns a Client for o.
func New(o Options) *Client {
	c := &Client{runner: o.Runner, timeout: o.Timeout, log: o.Logger, lookup: o.LookupHost}
	if c.timeout == 0 {
		c.timeout = defaultTimeout
	}
	if c.log == nil {
		c.log = slog.New(slog.DiscardHandler)
	}
	if c.lookup == nil {
		c.lookup = net.DefaultResolver.LookupHost
	}
	return c
}

// secretNames are the iscsiadm attributes whose values never reach a log or an error.
var secretNames = []string{"node.session.auth.password", "node.session.auth.password_in"}

// exec runs iscsiadm with args. The logged line and the returned error never contain the CHAP
// secrets passed as "--name <attr> --value <secret>".
//
// Ported from src/utils/iscsi.js exec.
func (c *Client) exec(ctx context.Context, args ...string) (command.Result, error) {
	logArgs := append([]string(nil), args...)
	var secrets []string
	for _, name := range secretNames {
		i := indexTrimmed(args, name)
		if i < 0 || i+2 >= len(args) || strings.TrimSpace(args[i+1]) != "--value" {
			continue
		}
		if args[i+2] != "" {
			secrets = append(secrets, args[i+2])
		}
		logArgs[i+2] = "redacted"
	}
	c.log.Info("executing iscsi command: iscsiadm " + strings.Join(logArgs, " "))

	res, err := c.runner.Run(ctx, command.Cmd{Name: "iscsiadm", Args: args, Timeout: c.timeout})
	if err == nil {
		return res, nil
	}
	if ee := (*command.ExitError)(nil); len(secrets) > 0 && errors.As(err, &ee) {
		cp := *ee
		cp.Result.Stdout = scrub(ee.Result.Stdout, secrets)
		cp.Result.Stderr = scrub(ee.Result.Stderr, secrets)
		res.Stdout, res.Stderr = cp.Result.Stdout, cp.Result.Stderr
		err = &cp
	}
	return res, fmt.Errorf("iscsi: iscsiadm %s: %w", strings.Join(args[:min(2, len(args))], " "), err)
}

func indexTrimmed(args []string, want string) int {
	for i, a := range args {
		if strings.TrimSpace(a) == want {
			return i
		}
	}
	return -1
}

func scrub(b []byte, secrets []string) []byte {
	for _, s := range secrets {
		b = bytes.ReplaceAll(b, []byte(s), []byte("redacted"))
	}
	return b
}

// exitCode returns the exit code of an *command.ExitError in err's chain, or 0 and false.
func exitCode(err error) (int, bool) {
	var ee *command.ExitError
	if errors.As(err, &ee) {
		return ee.Result.ExitCode, true
	}
	return 0, false
}

func hasExit(err error, code int) bool {
	got, ok := exitCode(err)
	return ok && got == code
}

// ListInterfaces returns the iSCSI interfaces.
//
// Ported from src/utils/iscsi.js listInterfaces.
func (c *Client) ListInterfaces(ctx context.Context) ([]Interface, error) {
	res, err := c.exec(ctx, "-m", "iface", "-o", "show")
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(res.Stdout)) == 0 {
		return nil, nil
	}
	return ParseIfaceList(res.Stdout)
}

// ShowInterface returns the settings of one interface.
//
// Ported from src/utils/iscsi.js showInterface.
func (c *Client) ShowInterface(ctx context.Context, iface string) (map[string]string, error) {
	res, err := c.exec(ctx, "-m", "iface", "-o", "show", "-I", iface)
	if err != nil {
		return nil, err
	}
	return ParseIfaceShow(res.Stdout), nil
}

// CreateNodeDBEntry creates the node database entry for iqn at portal and sets attrs in order.
// An update that hits a transient database failure is retried every second, five attempts in
// total; the first other failure ends the call.
//
// Ported from src/utils/iscsi.js createNodeDBEntry.
func (c *Client) CreateNodeDBEntry(ctx context.Context, iqn, portal string, attrs []Attribute) error {
	if _, err := c.exec(ctx, "-m", "node", "-T", iqn, "-p", portal, "-o", "new"); err != nil {
		return err
	}
	for _, a := range attrs {
		if err := c.updateWithRetry(ctx, "-m", "node", "-T", iqn, "-p", portal, "-o", "update", "--name", a.Name, "--value", a.Value); err != nil {
			return err
		}
	}
	return nil
}

// updateWithRetry is a private copy of the retry loop: internal/iscsi must not import
// internal/node.
func (c *Client) updateWithRetry(ctx context.Context, args ...string) error {
	for attempt := 1; ; attempt++ {
		_, err := c.exec(ctx, args...)
		if err == nil {
			return nil
		}
		var ee *command.ExitError
		if attempt >= dbRetries || !errors.As(err, &ee) || !strings.Contains(string(ee.Result.Stderr), dbFailure) {
			return err
		}
		t := time.NewTimer(dbRetryDelay)
		select {
		case <-ctx.Done():
			t.Stop()
			return fmt.Errorf("iscsi: wait to retry node database update: %w", ctx.Err())
		case <-t.C:
		}
	}
}

// DeleteNodeDBEntry removes the node database entry for iqn at portal.
//
// Ported from src/utils/iscsi.js deleteNodeDBEntry.
func (c *Client) DeleteNodeDBEntry(ctx context.Context, iqn, portal string) error {
	_, err := c.exec(ctx, "-m", "node", "-T", iqn, "-p", portal, "-o", "delete")
	return err
}

// GetSessions lists the active sessions. Exit code 21 (no sessions) is an empty list.
//
// Ported from src/utils/iscsi.js getSessions.
func (c *Client) GetSessions(ctx context.Context) ([]Session, error) {
	res, err := c.exec(ctx, "-m", "session")
	if err != nil {
		if hasExit(err, exitNoSession) {
			return nil, nil
		}
		return nil, err
	}
	if len(bytes.TrimSpace(res.Stdout)) == 0 {
		return nil, nil
	}
	return ParseSessions(res.Stdout)
}

// GetSessionsDetails lists the active sessions with `-P 3` details. Exit code 21 is an empty list.
//
// Ported from src/utils/iscsi.js getSessionsDetails.
func (c *Client) GetSessionsDetails(ctx context.Context) ([]SessionDetails, error) {
	res, err := c.exec(ctx, "-m", "session", "-P", "3")
	if err != nil {
		if hasExit(err, exitNoSession) {
			return nil, nil
		}
		return nil, err
	}
	if len(bytes.TrimSpace(res.Stdout)) == 0 {
		return nil, nil
	}
	return ParseSessionsDetails(res.Stdout), nil
}

// GetSession returns the session of iqn whose portal matches portal, directly or by the address
// its host name resolves to. The bool is false when there is none.
//
// Ported from src/utils/iscsi.js getSession (fix #393).
func (c *Client) GetSession(ctx context.Context, iqn, portal string) (Session, bool, error) {
	sessions, err := c.GetSessions(ctx)
	if err != nil {
		return Session{}, false, err
	}
	pp, err := ParsePortal(portal)
	if err != nil {
		return Session{}, false, err
	}
	ip := ""
	if pp.Host != "" {
		bare := strings.NewReplacer("[", "", "]", "").Replace(pp.Host)
		if _, perr := netip.ParseAddr(bare); perr != nil {
			addrs, lerr := c.lookup(ctx, pp.Host)
			switch {
			case lerr != nil:
				c.log.Info(fmt.Sprintf("failed to lookup hostname: host - %s, error - %v", pp.Host, lerr))
			case len(addrs) > 0:
				ip = addrs[0]
			}
		}
	}
	if ip == "" {
		ip = noMatchHost
	}
	port := strconv.Itoa(pp.Port)
	candidates := []string{portal, pp.Host + ":" + port, ip + ":" + port, "[" + pp.Host + "]:" + port, "[" + ip + "]:" + port}
	for _, s := range sessions {
		if s.IQN != iqn {
			continue
		}
		for _, cand := range candidates {
			if s.Portal == cand {
				return s, true, nil
			}
		}
	}
	return Session{}, false, nil
}

// DiscoverTargets runs sendtargets discovery against portal.
//
// Ported from src/utils/iscsi.js discoverTargets.
func (c *Client) DiscoverTargets(ctx context.Context, portal string) ([]Target, error) {
	res, err := c.exec(ctx, "-m", "discovery", "-t", "sendtargets", "-p", portal)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(res.Stdout)) == 0 {
		return nil, nil
	}
	return ParseDiscovery(res.Stdout)
}

// Login logs in to iqn at portal. Exit code 15 (already logged in) is success.
//
// Ported from src/utils/iscsi.js login.
func (c *Client) Login(ctx context.Context, iqn, portal string) error {
	_, err := c.exec(ctx, "-m", "node", "-T", iqn, "-p", portal, "-l")
	if err != nil && !hasExit(err, exitLoggedIn) {
		return err
	}
	return nil
}

// Logout logs out of iqn at each portal in order. Exit code 21 (no such session) is ignored; any
// other failure stops the call.
//
// Ported from src/utils/iscsi.js logout.
func (c *Client) Logout(ctx context.Context, iqn string, portals []string) error {
	for _, p := range portals {
		if _, err := c.exec(ctx, "-m", "node", "-T", iqn, "-p", p, "-u"); err != nil && !hasExit(err, exitNoSession) {
			return err
		}
	}
	return nil
}

// RescanSession rescans the session with the given id.
//
// Ported from src/utils/iscsi.js rescanSession. Upstream's guard is inverted and never fires for
// a session object; here a negative id is the error.
func (c *Client) RescanSession(ctx context.Context, id int) error {
	if id < 0 {
		return errors.New("cannot scan empty session id")
	}
	_, err := c.exec(ctx, "-m", "session", "-r", strconv.Itoa(id), "--rescan")
	return err
}

// DevicePathByPortalIQNLUN returns the /dev/disk/by-path name of a LUN. With lookup, a host name
// is replaced by its first resolved address.
//
// Ported from src/utils/iscsi.js devicePathByPortalIQNLUN.
func (c *Client) DevicePathByPortalIQNLUN(ctx context.Context, portal, iqn, lun string, lookup bool) (string, error) {
	pp, err := ParsePortal(portal)
	if err != nil {
		return "", err
	}
	host := strings.NewReplacer("[", "", "]", "").Replace(pp.Host)
	if _, perr := netip.ParseAddr(host); lookup && perr != nil {
		addrs, lerr := c.lookup(ctx, host)
		if lerr != nil {
			return "", fmt.Errorf("iscsi: lookup host %q: %w", host, lerr)
		}
		if len(addrs) > 0 {
			host = addrs[0]
		}
	}
	return fmt.Sprintf("/dev/disk/by-path/ip-%s:%d-iscsi-%s-lun-%s", host, pp.Port, iqn, lun), nil
}

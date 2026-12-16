package sshexec

import "time"

const (
	keepaliveRequest = "keepalive@openssh.com"
	// keepaliveCountMax is ssh2's keepaliveCountMax default: consecutive failed or unanswered
	// keep-alives after which the connection is closed.
	keepaliveCountMax = 3
)

// keepalive sends a keepalive@openssh.com global request with want-reply on l every interval
// and closes the connection after [keepaliveCountMax] consecutive failures, so the next Run
// reconnects. It returns when the connection ends, however it ends. Any reply counts as alive,
// including a refusal: OpenSSH-compatible servers answer unknown global requests that way.
//
// Ported from the keepaliveInterval / keepaliveCountMax options of src/utils/zfs_ssh_exec_client.js
// (ssh2 Client.connect).
func (c *Client) keepalive(l *link, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	wait := time.NewTimer(interval)
	defer wait.Stop()

	var pending chan error // the request in flight; x/crypto serialises global requests
	failures := 0
	for {
		select {
		case <-l.dead:
			return
		case <-tick.C:
		}
		if pending == nil {
			pending = make(chan error, 1)
			p := pending
			c.wg.Go(func() { // ends with the reply, or with the connection
				_, _, err := l.conn.SendRequest(keepaliveRequest, true, nil)
				p <- err
			})
		}
		wait.Reset(interval)
		select {
		case err := <-pending:
			pending = nil
			if err != nil {
				failures++
			} else {
				failures = 0
			}
		case <-wait.C:
			failures++
		case <-l.dead:
			return
		}
		if failures >= keepaliveCountMax {
			c.logger.Debug("ssh keep-alives unanswered, closing connection",
				"host", c.opts.Host, "port", c.opts.Port, "username", c.opts.Username)
			c.discard(l)
			return
		}
	}
}

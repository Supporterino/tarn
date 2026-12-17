package iscsi

import (
	"fmt"
	"strconv"
	"strings"
)

// Portal is a parsed iSCSI portal address. Host keeps the brackets of an IPv6 address.
type Portal struct {
	Host string
	Port int
}

// ParsePortal splits "host", "host:port" or "[v6]:port" into its parts. A missing or empty port
// is 3260. Like JavaScript's parseInt, only the leading digits of the port text count.
//
// Ported from src/utils/iscsi.js parsePortal. Unlike upstream, which yields a NaN port, a port
// without leading digits (or an unclosed "[") is an error naming the portal.
func ParsePortal(p string) (Portal, error) {
	p = strings.TrimSpace(p)
	var host, portText string
	if strings.HasPrefix(p, "[") {
		end := strings.Index(p, "]")
		if end < 0 {
			return Portal{}, fmt.Errorf("invalid iscsi portal %q: missing \"]\"", p)
		}
		host = p[:end+1]
		if end+2 <= len(p) {
			portText = p[end+2:]
		}
	} else if i := strings.LastIndex(p, ":"); i >= 0 {
		host, portText = p[:i], p[i+1:]
	} else {
		host = p
	}
	if portText == "" {
		return Portal{Host: host, Port: 3260}, nil
	}
	digits := strings.TrimLeft(portText, " \t\r\n")
	n := 0
	for n < len(digits) && digits[n] >= '0' && digits[n] <= '9' {
		n++
	}
	port, err := strconv.Atoi(digits[:n])
	if err != nil {
		return Portal{}, fmt.Errorf("invalid iscsi portal %q: bad port %q", p, portText)
	}
	return Portal{Host: host, Port: port}, nil
}

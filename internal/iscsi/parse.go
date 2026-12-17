package iscsi

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// nonWord matches what JavaScript's \W matches for ASCII input.
var nonWord = regexp.MustCompile(`\W`)

// at returns s[i], or "" when i is out of range (JavaScript's undefined).
func at(s []string, i int) string {
	if i < 0 || i >= len(s) {
		return ""
	}
	return s[i]
}

// iscsiValue maps "<empty>" to "" (upstream getIscsiValue returns null).
func iscsiValue(v string) string {
	if v == "<empty>" {
		return ""
	}
	return v
}

// ParseIfaceList parses the output of `iscsiadm -m iface -o show`.
//
// Ported from src/utils/iscsi.js listInterfaces.
func ParseIfaceList(stdout []byte) ([]Interface, error) {
	text := strings.TrimSpace(string(stdout))
	if text == "" {
		return nil, nil
	}
	var ifaces []Interface
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Split(line, " ")
		if len(fields) < 2 {
			return nil, fmt.Errorf("parse iscsi interface line %q: want \"<name> <transport>,...\"", line)
		}
		parts := strings.Split(fields[1], ",")
		ifaces = append(ifaces, Interface{
			Name:          fields[0],
			Transport:     parts[0],
			HWAddress:     iscsiValue(at(parts, 1)),
			IPAddress:     iscsiValue(at(parts, 2)),
			NetIfaceName:  iscsiValue(at(parts, 3)),
			InitiatorName: iscsiValue(at(parts, 4)),
		})
	}
	return ifaces, nil
}

// ParseIfaceShow parses the output of `iscsiadm -m iface -o show -I <iface>`. Comment lines and
// lines without "=" are skipped (upstream throws on the latter).
//
// Ported from src/utils/iscsi.js showInterface.
func ParseIfaceShow(stdout []byte) map[string]string {
	m := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(stdout)), "\n") {
		if strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		parts := strings.Split(line, "=")
		m[strings.TrimSpace(parts[0])] = iscsiValue(strings.TrimSpace(parts[1]))
	}
	return m
}

// ParseSessions parses the output of `iscsiadm -m session`.
//
// Ported from src/utils/iscsi.js getSessions.
func ParseSessions(stdout []byte) ([]Session, error) {
	var sessions []Session
	for line := range strings.SplitSeq(strings.TrimSpace(string(stdout)), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, " ")
		if len(fields) < 4 {
			return nil, fmt.Errorf("parse iscsi session line %q: want \"proto: [id] portal,tag iqn\"", line)
		}
		id, err := strconv.Atoi(strings.NewReplacer("[", "", "]", "").Replace(fields[1]))
		if err != nil {
			return nil, fmt.Errorf("parse iscsi session line %q: bad session id: %w", line, err)
		}
		portal, tag, _ := strings.Cut(fields[2], ",")
		proto, _, _ := strings.Cut(line, ":")
		sessions = append(sessions, Session{
			Protocol:             proto,
			ID:                   id,
			Portal:               portal,
			TargetPortalGroupTag: tag,
			IQN:                  strings.TrimSpace(fields[3]),
		})
	}
	return sessions, nil
}

// ParseDiscovery parses the output of `iscsiadm -m discovery -t sendtargets`.
//
// Ported from src/utils/iscsi.js discoverTargets. Like upstream, Target is the text between the
// first and second ":" of the target name, so a name with more colons loses its tail.
func ParseDiscovery(stdout []byte) ([]Target, error) {
	var targets []Target
	for line := range strings.SplitSeq(strings.TrimSpace(string(stdout)), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, " ")
		if len(fields) < 2 {
			return nil, fmt.Errorf("parse iscsi discovery line %q: want \"portal,tpgt name\"", line)
		}
		head := strings.Split(fields[0], ",")
		if len(head) < 2 {
			return nil, fmt.Errorf("parse iscsi discovery line %q: missing target portal group tag", line)
		}
		name := strings.Split(fields[1], ":")
		if len(name) < 2 {
			return nil, fmt.Errorf("parse iscsi discovery line %q: target name has no \":\"", line)
		}
		targets = append(targets, Target{Portal: head[0], TPGT: head[1], IQN: name[0], Target: name[1]})
	}
	return targets, nil
}

// ParseSessionsDetails parses the output of `iscsiadm -m session -P 3`.
//
// Ported from src/utils/iscsi.js getSessionsDetails. The first two lines (transport class and
// version) are dropped, as upstream does.
func ParseSessionsDetails(stdout []byte) []SessionDetails {
	text := strings.TrimSpace(string(stdout))
	if text == "" {
		return nil
	}
	entries := strings.Split(text, "\n")
	entries = entries[min(2, len(entries)):]

	// Break the lines into one group per session; the output bundles sessions by target.
	var groups [][]string
	var current []string
	var currentTarget string
	for _, entry := range entries {
		switch {
		case strings.HasPrefix(entry, "Target:"):
			currentTarget = entry
		case strings.HasPrefix(strings.TrimSpace(entry), "Current Portal:"):
			if len(current) > 0 {
				groups = append(groups, current)
			}
			current = []string{currentTarget, entry} //nolint:prealloc // session length is unknown
		default:
			current = append(current, entry)
		}
	}
	if len(entries) > 0 {
		groups = append(groups, current)
	}

	sessions := make([]SessionDetails, 0, len(groups))
	for _, lines := range groups {
		sessions = append(sessions, parseSessionGroup(lines))
	}
	return sessions
}

// parseSessionGroup parses the lines of one session.
func parseSessionGroup(lines []string) SessionDetails {
	s := SessionDetails{Fields: map[string]string{}, Sections: map[string]map[string]string{}}
	section := ""
	for j := 0; j < len(lines); j++ {
		line := strings.TrimSpace(lines[j])

		if line != "" && strings.Trim(line, "*") == "" {
			section = nonWord.ReplaceAllString(
				strings.ReplaceAll(strings.ToLower(strings.TrimSpace(at(lines, j+1))), " ", "_"), "")
			j += 2
			continue
		}

		rawKey, _, _ := strings.Cut(line, ":")
		key := nonWord.ReplaceAllString(strings.ReplaceAll(strings.TrimSpace(rawKey), " ", "_"), "")
		_, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)

		if section == "" {
			key = strings.ToLower(key)
			if key == "target" {
				value, _, _ = strings.Cut(value, " ")
			}
			s.Fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
			continue
		}

		if s.Sections[section] == nil {
			s.Sections[section] = map[string]string{}
		}
		switch section {
		case "attached_scsi_devices":
			key = strings.ToLower(key)
			if key == "host_number" {
				number, rest, _ := strings.Cut(value, "\t")
				s.Host = &SCSIHost{Number: number, State: deviceState(rest)}
				for j+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j+1]), "scsi") {
					l1 := strings.Split(lines[j+1], " ")
					if j+2 < len(lines) && lines[j+2] != "" {
						l2 := lines[j+2]
						disk, _, _ := strings.Cut(at(strings.Split(l2, " "), 3), "\t")
						_, state, _ := strings.Cut(strings.TrimSpace(l2), "\t")
						s.Host.Devices = append(s.Host.Devices, SCSIDevice{
							Channel:          at(l1, 2),
							ID:               at(l1, 4),
							LUN:              at(l1, 6),
							AttachedSCSIDisk: disk,
							State:            deviceState(state),
						})
					}
					j += 2
				}
				continue
			}
		case "negotiated_iscsi_params":
			key = snakeCase(key)
		}
		s.Sections[section][strings.ToLower(key)] = value
	}
	return s
}

// deviceState returns the trimmed text after the first ":" of s, as upstream does for
// "State: running".
func deviceState(s string) string {
	_, v, _ := strings.Cut(s, ":")
	return strings.TrimSpace(v)
}

// snakeCase lowercases the first character and turns every other capital into "_" + lowercase.
func snakeCase(key string) string {
	if key == "" {
		return key
	}
	key = strings.ToLower(key[:1]) + key[1:]
	var b strings.Builder
	for _, r := range key {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

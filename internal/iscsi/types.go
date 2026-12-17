package iscsi

// Interface is one line of `iscsiadm -m iface -o show`. An "<empty>" value is "".
type Interface struct {
	Name          string `json:"name"`
	Transport     string `json:"transport"`
	HWAddress     string `json:"hwaddress"`
	IPAddress     string `json:"ipaddress"`
	NetIfaceName  string `json:"net_ifacename"`
	InitiatorName string `json:"initiatorname"`
}

// Session is one line of `iscsiadm -m session`.
type Session struct {
	Protocol string `json:"protocol"` // "tcp"
	ID       int    `json:"id"`
	// Portal keeps the brackets of an IPv6 address, for example "[fd00::1]:3260".
	Portal               string `json:"portal"`
	TargetPortalGroupTag string `json:"target_portal_group_tag"`
	IQN                  string `json:"iqn"`
}

// SessionDetails is one session of `iscsiadm -m session -P 3`, in upstream's loose shape.
type SessionDetails struct {
	// Fields holds the top-level keys: target, current_portal, persistent_portal, ...
	Fields map[string]string `json:"fields"`
	// Sections holds one map per "*****" titled section: interface, timeouts, chap,
	// negotiated_iscsi_params, attached_scsi_devices.
	Sections map[string]map[string]string `json:"sections"`
	// Host is the SCSI host of the attached_scsi_devices section; nil when there is none.
	Host *SCSIHost `json:"host,omitempty"`
}

// SCSIHost is the "Host Number" entry of a session's attached SCSI devices.
type SCSIHost struct {
	Number  string       `json:"number"`
	State   string       `json:"state"`
	Devices []SCSIDevice `json:"devices,omitempty"`
}

// SCSIDevice is one "scsiN Channel .. Id .. Lun: .." entry with its attached disk.
type SCSIDevice struct {
	Channel          string `json:"channel"`
	ID               string `json:"id"`
	LUN              string `json:"lun"`
	AttachedSCSIDisk string `json:"attached_scsi_disk"`
	State            string `json:"state"`
}

// Target is one line of `iscsiadm -m discovery -t sendtargets`.
type Target struct {
	Portal string `json:"portal"`
	TPGT   string `json:"target_portal_group_tag"`
	IQN    string `json:"iqn"`
	Target string `json:"target"`
}

// Target returns the session's target IQN (the "target" field).
func (d SessionDetails) Target() string { return d.Fields["target"] }

// PersistentPortal returns the session's "persistent_portal" field.
func (d SessionDetails) PersistentPortal() string { return d.Fields["persistent_portal"] }

// AttachedDisks returns the attached SCSI disk of every device of the session, in order.
func (d SessionDetails) AttachedDisks() []string {
	if d.Host == nil {
		return nil
	}
	var disks []string
	for _, dev := range d.Host.Devices {
		disks = append(disks, dev.AttachedSCSIDisk)
	}
	return disks
}

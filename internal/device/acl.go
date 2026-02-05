package device

import (
	"time"
)

type ACL struct {
	Name  string     `json:"name" xml:"name"`
	Type  string     `json:"type" xml:"type"`
	Rules []*ACLRule `json:"rules" xml:"rules>rule"`
}

type ACLRule struct {
	Sequence    int    `json:"sequence" xml:"sequence"`
	Action      string `json:"action" xml:"action"`
	Protocol    string `json:"protocol" xml:"protocol"`
	Source      string `json:"source" xml:"source"`
	Destination string `json:"destination" xml:"destination"`
	SrcPort     string `json:"src_port" xml:"src-port"`
	DstPort     string `json:"dst_port" xml:"dst-port"`
	Matches     uint64 `json:"matches" xml:"matches"`
}

func (d *Device) GetACL(name string) *ACL {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.ACLs[name]
}

func (d *Device) AddACL(acl *ACL) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ACLs[acl.Name] = acl
	d.LastUpdated = time.Now()
}

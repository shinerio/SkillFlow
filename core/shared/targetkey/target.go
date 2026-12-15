package targetkey

import "strings"

const (
	LocalHostID  = "local"
	remotePrefix = "remote:"
)

// TargetRef uniquely identifies an agent target across local and remote hosts.
// For local agents, Key() returns the bare agentName so existing local-only
// storage files remain 100% compatible without migration.
// For remote agents, Key() returns "remote:<hostId>:<agentName>".
type TargetRef struct {
	HostID    string `json:"hostId"`
	AgentName string `json:"agentName"`
}

// Local returns a TargetRef scoped to the local host.
func Local(agentName string) TargetRef {
	return TargetRef{
		HostID:    LocalHostID,
		AgentName: strings.TrimSpace(agentName),
	}
}

// Remote returns a TargetRef scoped to a remote host.
func Remote(hostID, agentName string) TargetRef {
	hostID = strings.TrimSpace(hostID)
	if hostID == "" {
		hostID = LocalHostID
	}
	return TargetRef{
		HostID:    hostID,
		AgentName: strings.TrimSpace(agentName),
	}
}

// Parse parses a target key string ("claude-code" or "remote:<hostId>:<agentName>").
func Parse(raw string) TargetRef {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, remotePrefix) {
		rest := strings.TrimPrefix(trimmed, remotePrefix)
		idx := strings.IndexByte(rest, ':')
		if idx > 0 && idx < len(rest)-1 {
			hostID := strings.TrimSpace(rest[:idx])
			agentName := strings.TrimSpace(rest[idx+1:])
			if hostID != "" && agentName != "" {
				if hostID == LocalHostID {
					return Local(agentName)
				}
				return TargetRef{HostID: hostID, AgentName: agentName}
			}
		}
	}
	return Local(trimmed)
}

// IsLocal reports whether the target lives on the local machine.
func (r TargetRef) IsLocal() bool {
	h := strings.TrimSpace(r.HostID)
	return h == "" || h == LocalHostID
}

// IsValid reports whether the target has a non-empty agent name.
func (r TargetRef) IsValid() bool {
	return strings.TrimSpace(r.AgentName) != ""
}

// Normalized returns a normalized copy with trimmed fields and default LocalHostID.
func (r TargetRef) Normalized() TargetRef {
	h := strings.TrimSpace(r.HostID)
	if h == "" {
		h = LocalHostID
	}
	return TargetRef{
		HostID:    h,
		AgentName: strings.TrimSpace(r.AgentName),
	}
}

// Key returns the canonical string key.
func (r TargetRef) Key() string {
	n := r.Normalized()
	if n.AgentName == "" {
		return ""
	}
	if n.IsLocal() {
		return n.AgentName
	}
	return remotePrefix + n.HostID + ":" + n.AgentName
}

// EqualFold compares two TargetRefs case-insensitively on AgentName and exactly on HostID.
func (r TargetRef) EqualFold(other TargetRef) bool {
	a := r.Normalized()
	b := other.Normalized()
	return a.HostID == b.HostID && strings.EqualFold(a.AgentName, b.AgentName)
}

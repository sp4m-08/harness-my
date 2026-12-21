package modes

import "harness_custom/internal/config"

// Policy enforces mode capabilities and approval requirements on the server.
type Policy struct {
	spec        config.ModeSpec
	autoApprove bool
	allowed     map[string]bool
	needAppr    map[string]bool
}

// NewPolicy constructs a server-side permission policy from mode config.
func NewPolicy(spec config.ModeSpec, autoApprove bool) Policy {
	allowed := make(map[string]bool, len(spec.AllowedPermissions))
	for _, p := range spec.AllowedPermissions {
		allowed[p] = true
	}
	needAppr := make(map[string]bool, len(spec.RequireApprovalFor))
	for _, p := range spec.RequireApprovalFor {
		needAppr[p] = true
	}
	return Policy{
		spec:        spec,
		autoApprove: autoApprove,
		allowed:     allowed,
		needAppr:    needAppr,
	}
}

func (p Policy) ModeName() string {
	return p.spec.Name
}

func (p Policy) SystemHint() string {
	return p.spec.SystemHint
}

func (p Policy) RequirePlanApproval() bool {
	return p.spec.RequirePlanApproval
}

// CanUsePermission returns true only if the mode explicitly allows this permission level.
func (p Policy) CanUsePermission(perm string) bool {
	return p.allowed[perm]
}

// NeedsApproval returns true when a permission level requires explicit user approval.
func (p Policy) NeedsApproval(perm string) bool {
	if p.autoApprove {
		return false
	}
	return p.needAppr[perm]
}

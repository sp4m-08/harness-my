package modes

import (
	"testing"

	"harness_custom/internal/config"
)

func TestModePermissionsAndApprovals(t *testing.T) {
	reg, err := config.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}

	askSpec, _ := reg.FindMode("ask")
	ask := NewPolicy(askSpec, true)
	for _, perm := range []string{"read", "write", "execute"} {
		if ask.CanUsePermission(perm) {
			t.Fatalf("ask mode must deny %s", perm)
		}
	}

	planSpec, _ := reg.FindMode("plan")
	plan := NewPolicy(planSpec, false)
	if !plan.CanUsePermission("read") || plan.CanUsePermission("write") || plan.CanUsePermission("execute") {
		t.Fatalf("plan mode must allow only read")
	}
	if !plan.RequirePlanApproval() {
		t.Fatalf("plan mode must require plan approval")
	}

	actionSpec, _ := reg.FindMode("action")
	actionManual := NewPolicy(actionSpec, false)
	if !actionManual.CanUsePermission("write") || !actionManual.CanUsePermission("execute") {
		t.Fatalf("action mode must allow read, write, execute")
	}
	if actionManual.NeedsApproval("read") {
		t.Fatalf("read should not need approval in action mode")
	}
	if !actionManual.NeedsApproval("write") || !actionManual.NeedsApproval("execute") {
		t.Fatalf("write and execute must require approval when autoApprove=false")
	}

	actionAuto := NewPolicy(actionSpec, true)
	if actionAuto.NeedsApproval("write") || actionAuto.NeedsApproval("execute") {
		t.Fatalf("write and execute must not require approval when autoApprove=true")
	}
}

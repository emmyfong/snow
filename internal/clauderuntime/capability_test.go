package clauderuntime

import "testing"

func TestCapabilityRecord(t *testing.T) {
	got := Supported()
	want := Capabilities{Version: "2.1.312", Interrupt: controlInterrupt, StopTask: controlStopTask,
		Initialize: controlInitialize, Permissions: permissionRequestSubtype}
	if got != want || got.Version != ReferenceVersion {
		t.Fatalf("Supported() = %+v, want %+v", got, want)
	}
}

// TestRuntimeSkillControls: at ReferenceVersion, no skill on/off control is
// verified, so SkillToggle stays empty.
func TestRuntimeSkillControls(t *testing.T) {
	if got := Supported().SkillToggle; got != "" {
		t.Fatalf("SkillToggle = %q at %s, want no verified control", got, ReferenceVersion)
	}
}

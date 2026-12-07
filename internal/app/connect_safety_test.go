package app

import "testing"

func TestSavedPasswordNotReusedAfterEndpointEdit(t *testing.T) {
	a := New()
	a.profileID = 7
	a.baseHost = "old.example.com"
	a.baseUsername = "root"
	a.basePort = 22
	a.host = "old.example.com"
	a.username = "root"
	a.port = "22"
	if a.profileIdentityChanged() {
		t.Fatal("unchanged endpoint was reported as changed")
	}

	a.host = "new.example.com"
	if !a.profileIdentityChanged() {
		t.Fatal("host change was not detected")
	}
	a.host = "old.example.com"
	a.username = "admin"
	if !a.profileIdentityChanged() {
		t.Fatal("username change was not detected")
	}
	a.username = "root"
	a.port = "2222"
	if !a.profileIdentityChanged() {
		t.Fatal("port change was not detected")
	}
}

func TestCancelConnectClearsState(t *testing.T) {
	a := New()
	canceled := false
	a.connectCancel = func() { canceled = true }
	a.connecting = true
	a.connectingProfileID = 3
	a.pendingQuickTab = 5
	a.formOpen = true

	a.cancelConnect()

	if !canceled {
		t.Fatal("the in-flight dial was not canceled")
	}
	if a.connectCancel != nil || a.connecting || a.formOpen {
		t.Fatalf("state not cleared: cancel=%v connecting=%v form=%v",
			a.connectCancel != nil, a.connecting, a.formOpen)
	}
	if a.connectingProfileID != 0 || a.pendingQuickTab != 0 {
		t.Fatalf("ids not cleared: profile=%d quick=%d", a.connectingProfileID, a.pendingQuickTab)
	}
}

func TestInvalidSettingsBlockSilentClose(t *testing.T) {
	a := New()
	a.settingsFontSize = "99"
	a.saveSettings()
	if a.settingsErr == "" || !a.settingsInvalid {
		t.Fatalf("invalid font size not flagged: err=%q invalid=%v", a.settingsErr, a.settingsInvalid)
	}
}

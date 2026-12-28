package main

import "testing"

// The VPN interface may not exist yet when the server starts (it boots faster than WireGuard): the switch must be
// closed then, not missing.
func TestKillSwitchBeforeTheInterfaceExists(t *testing.T) {
	if g := killSwitch("wg-none0"); g == nil || g() == "" {
		t.Fatal("no kill switch for an interface that is down at start")
	}
	if killSwitch("") != nil || killSwitch("10.0.0.2") != nil {
		t.Fatal("only interface names have a kill switch")
	}
	if g := killSwitch("lo"); g == nil || g() != "" {
		t.Fatal("lo is up")
	}
}

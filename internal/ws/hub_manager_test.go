package ws

import "testing"

func TestProgressHubsAreScopedToTheirOwner(t *testing.T) {
	manager := NewHubManager(1)
	if manager.GetProgressHub("alice", "request-1") == manager.GetProgressHub("bob", "request-1") {
		t.Fatal("different users shared a progress hub")
	}
	if manager.GetProgressHub("alice", "request-1") != manager.GetProgressHub("alice", "request-1") {
		t.Fatal("same owner's progress hub was not stable")
	}
}

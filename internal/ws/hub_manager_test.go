package ws

import (
	"bytes"
	"testing"
	"time"
)

func TestProgressHubsAreScopedToTheirOwner(t *testing.T) {
	manager := NewHubManager(1)
	if manager.GetProgressHub("alice", "request-1") == manager.GetProgressHub("bob", "request-1") {
		t.Fatal("different users shared a progress hub")
	}
	if manager.GetProgressHub("alice", "request-1") != manager.GetProgressHub("alice", "request-1") {
		t.Fatal("same owner's progress hub was not stable")
	}
}

func TestCommandsCannotQueueAcrossStoppedSessions(t *testing.T) {
	hub := NewHubWithHistorySize(1)
	oldSession := hub.StartCommandSession()

	result := make(chan bool, 1)
	go func() { result <- hub.SendCommand([]byte("stale")) }()
	hub.StopCommandSession(oldSession)
	select {
	case sent := <-result:
		if sent {
			t.Fatal("stopped session accepted a console command")
		}
	case <-time.After(time.Second):
		t.Fatal("stopped session left a command sender blocked")
	}

	if hub.SendCommand([]byte("stopped")) {
		t.Fatal("hub without an active session accepted a console command")
	}

	newSession := hub.StartCommandSession()
	defer hub.StopCommandSession(newSession)
	select {
	case command := <-newSession:
		t.Fatalf("stale command crossed into a new run: %q", command)
	default:
	}

	go func() { result <- hub.SendCommand([]byte("active")) }()
	select {
	case command := <-newSession:
		if !bytes.Equal(command, []byte("active")) {
			t.Fatalf("active command = %q, want active", command)
		}
	case <-time.After(time.Second):
		t.Fatal("active command was not delivered to the current run")
	}
	select {
	case sent := <-result:
		if !sent {
			t.Fatal("active command was reported as rejected")
		}
	case <-time.After(time.Second):
		t.Fatal("active command sender did not finish")
	}
}

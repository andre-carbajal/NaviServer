package runner

import (
	"sync"
	"testing"
	"time"

	"naviserver/internal/domain"
)

func TestSupervisorStatsHistoryRingBuffer(t *testing.T) {
	sup := NewSupervisor(nil, nil, nil, t.TempDir())
	serverID := "srv-1"

	if got := sup.GetServerStatsHistory(serverID); len(got) != 0 {
		t.Fatalf("expected empty history initially, got %d", len(got))
	}

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	totalSamples := StatsHistoryCapacity + 30
	for i := 0; i < totalSamples; i++ {
		sup.RecordStatsSample(serverID, domain.ServerStatsSample{
			Timestamp:     base.Add(time.Duration(i) * time.Second),
			CPUPercent:    float64(i),
			MemoryBytes:   uint64(i * 1024),
			DiskBytes:     uint64(i * 4096),
			PlayersOnline: i % 10,
			PlayersMax:    20,
		})
	}

	history := sup.GetServerStatsHistory(serverID)
	if len(history) != StatsHistoryCapacity {
		t.Fatalf("expected %d samples, got %d", StatsHistoryCapacity, len(history))
	}

	// Oldest retained sample should be index 30, newest should be index 149.
	if history[0].CPUPercent != 30 {
		t.Fatalf("expected oldest sample cpu=30, got %v", history[0].CPUPercent)
	}
	if history[len(history)-1].CPUPercent != float64(totalSamples-1) {
		t.Fatalf("expected newest sample cpu=%d, got %v", totalSamples-1, history[len(history)-1].CPUPercent)
	}
	for i := 1; i < len(history); i++ {
		if !history[i].Timestamp.After(history[i-1].Timestamp) {
			t.Fatalf("samples are not in chronological order at index %d", i)
		}
	}

	// Clearing removes all history for the server.
	sup.ClearServerStatsHistory(serverID)
	if got := sup.GetServerStatsHistory(serverID); len(got) != 0 {
		t.Fatalf("expected empty history after clear, got %d", len(got))
	}
}

func TestSupervisorStatsHistoryConcurrent(t *testing.T) {
	sup := NewSupervisor(nil, nil, nil, t.TempDir())
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				sup.RecordStatsSample("srv-concurrent", domain.ServerStatsSample{
					CPUPercent:  float64(id*100 + i),
					MemoryBytes: uint64(i),
				})
				_ = sup.GetServerStatsHistory("srv-concurrent")
			}
		}(g)
	}
	wg.Wait()

	got := sup.GetServerStatsHistory("srv-concurrent")
	if len(got) != StatsHistoryCapacity {
		t.Fatalf("expected capped %d samples, got %d", StatsHistoryCapacity, len(got))
	}
}

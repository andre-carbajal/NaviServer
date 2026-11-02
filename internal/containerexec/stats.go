package containerexec

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Stats struct {
	CPUPercent  float64
	MemoryBytes uint64
}

func (e *Engine) Stats(ctx context.Context, id string, owner Ownership) (Stats, error) {
	info, err := e.InspectOwned(ctx, id, owner)
	if err != nil {
		return Stats{}, err
	}
	if !info.Running {
		return Stats{}, nil
	}
	output, err := e.call(ctx, "stats", "--no-stream", "--format", "{{.CPUPerc}}|{{.MemUsage}}", id)
	if err != nil {
		return Stats{}, fmt.Errorf("read owned container stats: %w", err)
	}
	parts := strings.SplitN(strings.TrimSpace(string(output)), "|", 2)
	if len(parts) != 2 {
		return Stats{}, errors.New("invalid Podman stats output")
	}
	cpuText := strings.TrimSuffix(strings.TrimSpace(parts[0]), "%")
	cpu, err := strconv.ParseFloat(cpuText, 64)
	if err != nil || cpu < 0 || math.IsNaN(cpu) || math.IsInf(cpu, 0) {
		return Stats{}, errors.New("invalid container CPU stats")
	}
	memoryText := strings.TrimSpace(strings.SplitN(parts[1], "/", 2)[0])
	memory, err := parseHumanBytes(memoryText)
	if err != nil {
		return Stats{}, fmt.Errorf("invalid container memory stats: %w", err)
	}
	return Stats{CPUPercent: cpu, MemoryBytes: memory}, nil
}

func (e *Engine) Logs(ctx context.Context, id string, owner Ownership, tailLines int) ([]byte, error) {
	if tailLines < 1 || tailLines > 10000 {
		return nil, errors.New("container log tail must be between 1 and 10000 lines")
	}
	if _, err := e.InspectOwned(ctx, id, owner); err != nil {
		return nil, err
	}
	output, err := e.call(ctx, "logs", "--tail", strconv.Itoa(tailLines), id)
	if err != nil {
		return nil, fmt.Errorf("read owned container logs: %w", err)
	}
	return output, nil
}

func parseHumanBytes(value string) (uint64, error) {
	fields := strings.Fields(value)
	if len(fields) == 0 || len(fields) > 2 {
		return 0, errors.New("expected a byte quantity")
	}
	numberText, unit := fields[0], ""
	if len(fields) == 2 {
		unit = fields[1]
	} else {
		index := 0
		for index < len(numberText) && ((numberText[index] >= '0' && numberText[index] <= '9') || numberText[index] == '.') {
			index++
		}
		unit = numberText[index:]
		numberText = numberText[:index]
	}
	number, err := strconv.ParseFloat(numberText, 64)
	if err != nil || number < 0 || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, errors.New("invalid byte quantity")
	}
	if unit == "" {
		unit = "B"
	}
	multipliers := map[string]float64{
		"B": 1, "b": 1, "bytes": 1,
		"kB": 1000, "KB": 1000, "MB": 1000 * 1000, "GB": 1000 * 1000 * 1000,
		"KiB": 1024, "MiB": 1024 * 1024, "GiB": 1024 * 1024 * 1024, "TiB": 1024 * 1024 * 1024 * 1024,
	}
	multiplier, ok := multipliers[unit]
	if !ok || number*multiplier > math.MaxInt64 {
		return 0, errors.New("unsupported or overflowing byte unit")
	}
	return uint64(math.Round(number * multiplier)), nil
}

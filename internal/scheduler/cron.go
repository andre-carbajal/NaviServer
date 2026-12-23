package scheduler

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type CronSpec struct {
	minutes       uint64
	hours         uint32
	daysOfMonth   uint32
	months        uint16
	daysOfWeek    uint8
	domWildcard   bool
	dowWildcard   bool
}

// ParseCron parses a standard 5-field cron expression (minute hour dom month dow)
// or one of the presets @hourly, @daily, @weekly.
func ParseCron(expr string) (*CronSpec, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return nil, fmt.Errorf("cron expression cannot be empty")
	}

	switch strings.ToLower(trimmed) {
	case "@hourly":
		trimmed = "0 * * * *"
	case "@daily":
		trimmed = "0 0 * * *"
	case "@weekly":
		trimmed = "0 0 * * 0"
	}

	fields := strings.Fields(trimmed)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have 5 fields, got %d", len(fields))
	}

	mins, _, err := parseField(fields[0], 0, 59, false)
	if err != nil {
		return nil, fmt.Errorf("minute field: %w", err)
	}
	hrs, _, err := parseField(fields[1], 0, 23, false)
	if err != nil {
		return nil, fmt.Errorf("hour field: %w", err)
	}
	dom, domWild, err := parseField(fields[2], 1, 31, false)
	if err != nil {
		return nil, fmt.Errorf("day-of-month field: %w", err)
	}
	mon, _, err := parseField(fields[3], 1, 12, false)
	if err != nil {
		return nil, fmt.Errorf("month field: %w", err)
	}
	dow, dowWild, err := parseField(fields[4], 0, 6, true)
	if err != nil {
		return nil, fmt.Errorf("day-of-week field: %w", err)
	}

	return &CronSpec{
		minutes:     mins,
		hours:       uint32(hrs),
		daysOfMonth: uint32(dom),
		months:      uint16(mon),
		daysOfWeek:  uint8(dow),
		domWildcard: domWild,
		dowWildcard: dowWild,
	}, nil
}

func parseField(field string, minVal, maxVal int, allowSevenAsZero bool) (uint64, bool, error) {
	if field == "*" {
		var bits uint64
		for i := minVal; i <= maxVal; i++ {
			bits |= 1 << uint(i)
		}
		return bits, true, nil
	}

	var bits uint64
	parts := strings.Split(field, ",")
	for _, part := range parts {
		if part == "" {
			return 0, false, fmt.Errorf("empty list element in %q", field)
		}
		step := 1
		rangePart := part
		if strings.Contains(part, "/") {
			slashParts := strings.Split(part, "/")
			if len(slashParts) != 2 {
				return 0, false, fmt.Errorf("invalid step syntax %q", part)
			}
			rangePart = slashParts[0]
			s, err := strconv.Atoi(slashParts[1])
			if err != nil || s <= 0 {
				return 0, false, fmt.Errorf("invalid step value %q", slashParts[1])
			}
			step = s
		}

		var start, end int
		switch {
		case rangePart == "*":
			start = minVal
			end = maxVal
		case strings.Contains(rangePart, "-"):
			dashParts := strings.Split(rangePart, "-")
			if len(dashParts) != 2 {
				return 0, false, fmt.Errorf("invalid range syntax %q", rangePart)
			}
			var err error
			start, err = parseCronInt(dashParts[0], minVal, maxVal, allowSevenAsZero)
			if err != nil {
				return 0, false, err
			}
			end, err = parseCronInt(dashParts[1], minVal, maxVal, allowSevenAsZero)
			if err != nil {
				return 0, false, err
			}
			if start > end {
				return 0, false, fmt.Errorf("range start %d > end %d", start, end)
			}
		default:
			val, err := parseCronInt(rangePart, minVal, maxVal, allowSevenAsZero)
			if err != nil {
				return 0, false, err
			}
			if strings.Contains(part, "/") {
				start = val
				end = maxVal
			} else {
				start = val
				end = val
			}
		}

		for i := start; i <= end; i += step {
			v := i
			if allowSevenAsZero && v == 7 {
				v = 0
			}
			bits |= 1 << uint(v)
		}
	}

	if bits == 0 {
		return 0, false, fmt.Errorf("field %q matched no values", field)
	}
	return bits, false, nil
}

func parseCronInt(raw string, minVal, maxVal int, allowSevenAsZero bool) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid integer %q", raw)
	}
	if allowSevenAsZero && n == 7 {
		return 0, nil
	}
	if n < minVal || n > maxVal {
		return 0, fmt.Errorf("value %d out of range [%d, %d]", n, minVal, maxVal)
	}
	return n, nil
}

// Next returns the next time strictly after `from` that matches the cron expression.
// Returns zero time if no match is found within 4 years.
func (c *CronSpec) Next(from time.Time) time.Time {
	t := from.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(4, 0, 0)

	for t.Before(limit) {
		if c.months&(1<<uint(t.Month())) == 0 {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}

		if !c.dayMatches(t) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}

		if c.hours&(1<<uint(t.Hour())) == 0 {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
			continue
		}

		if c.minutes&(1<<uint(t.Minute())) == 0 {
			t = t.Add(time.Minute)
			continue
		}

		return t
	}
	return time.Time{}
}

func (c *CronSpec) dayMatches(t time.Time) bool {
	domMatch := c.daysOfMonth&(1<<uint(t.Day())) != 0
	dowMatch := c.daysOfWeek&(1<<uint(t.Weekday())) != 0
	if c.domWildcard && c.dowWildcard {
		return true
	}
	if c.domWildcard {
		return dowMatch
	}
	if c.dowWildcard {
		return domMatch
	}
	return domMatch || dowMatch
}

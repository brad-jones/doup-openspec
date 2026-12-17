package src

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

// ScheduleKind is how often a Schedule runs.
type ScheduleKind int

const (
	// ScheduleDaily runs every day at Hour.
	ScheduleDaily ScheduleKind = iota
	// ScheduleWeekly runs every week on Day at Hour.
	ScheduleWeekly
	// ScheduleHourly runs every hour.
	ScheduleHourly
	// ScheduleCustom runs on Custom, a cron expression of its own.
	ScheduleCustom
)

// Schedule is how often doup runs in CI. Its minute past the hour isn't chosen, see Cron.
type Schedule struct {
	Kind ScheduleKind
	// Hour is the hour, 0 to 23, of a daily or weekly schedule.
	Hour int
	// Day is the day of a weekly schedule, numbered as cron numbers it (Sunday is 0).
	Day time.Weekday
	// Custom is the cron expression of a custom schedule, see ValidateCron.
	Custom string
}

// Cron is the schedule as a cron expression, starting at minute past the hour, see SpreadMinute. A custom expression
// is used as given, trimmed.
func (s Schedule) Cron(minute int) string {
	switch s.Kind {
	case ScheduleHourly:
		return fmt.Sprintf("%d * * * *", minute)
	case ScheduleWeekly:
		return fmt.Sprintf("%d %d * * %d", minute, s.Hour, int(s.Day))
	case ScheduleCustom:
		return strings.TrimSpace(s.Custom)
	default:
		return fmt.Sprintf("%d %d * * *", minute, s.Hour)
	}
}

// String is the schedule for humans, eg: `daily at 04:xx` or `every Monday at 22:xx`.
func (s Schedule) String() string {
	switch s.Kind {
	case ScheduleHourly:
		return "hourly"
	case ScheduleWeekly:
		return fmt.Sprintf("every %s at %02d:xx", s.Day, s.Hour)
	case ScheduleCustom:
		return strings.TrimSpace(s.Custom)
	default:
		return fmt.Sprintf("daily at %02d:xx", s.Hour)
	}
}

// cronExample is given with every message about a cron expression.
const cronExample = "eg: 0 4 * * 1-5"

// ValidateCron checks cron, trimmed, is a standard 5 field cron expression (minute, hour, day of month, month & day
// of week), each field of letters, digits, `*`, `/`, `,` & `-`. Only the shape is checked; the CI has the final say.
func ValidateCron(cron string) error {
	fields := strings.Fields(cron)
	if len(fields) != 5 {
		return fmt.Errorf("expected 5 fields (minute hour day month weekday) but found %d, %s", len(fields), cronExample)
	}
	for _, field := range fields {
		for _, c := range field {
			if !isASCIIAlphanumeric(c) && !strings.ContainsRune("*/,-", c) {
				return fmt.Errorf("%q is not a valid cron field, %s", field, cronExample)
			}
		}
	}
	return nil
}

// SpreadMinute is a minute past the hour, 0 to 59, derived from repository (`owner/name`): the first two bytes of its
// SHA-256, big-endian, modulo 60. It is stable for a repository, & spread across the hour, so repos set up alike don't
// all run at once.
func SpreadMinute(repository string) int {
	sum := sha256.Sum256([]byte(repository))
	return int(binary.BigEndian.Uint16(sum[:2]) % 60)
}

func isASCIIAlphanumeric(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

package src

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestSchedulesBecomeCronExpressions(t *testing.T) {
	assert.Equal(t, "7 * * * *", Schedule{Kind: ScheduleHourly}.Cron(7))
	assert.Equal(t, "7 4 * * *", Schedule{Kind: ScheduleDaily, Hour: 4}.Cron(7))
	assert.Equal(t, "7 1 * * 0", Schedule{Kind: ScheduleWeekly, Day: time.Sunday, Hour: 1}.Cron(7))
	assert.Equal(t, "17 22 * * 5", Schedule{Kind: ScheduleWeekly, Day: time.Friday, Hour: 22}.Cron(17))
	assert.Equal(t, "*/30 * * * 1-5", Schedule{Kind: ScheduleCustom, Custom: " */30 * * * 1-5 "}.Cron(7))
}

func TestSchedulesAreDescribed(t *testing.T) {
	assert.Equal(t, "hourly", Schedule{Kind: ScheduleHourly}.String())
	assert.Equal(t, "daily at 04:xx", Schedule{Kind: ScheduleDaily, Hour: 4}.String())
	assert.Equal(t, "every Monday at 22:xx", Schedule{Kind: ScheduleWeekly, Day: time.Monday, Hour: 22}.String())
	assert.Equal(t, "0 4 * * 1", Schedule{Kind: ScheduleCustom, Custom: " 0 4 * * 1"}.String())
}

func TestTheSpreadMinuteIsStableAndSpread(t *testing.T) {
	assert.Equal(t, SpreadMinute("acme/app"), SpreadMinute("acme/app"))
	minutes := map[int]bool{}
	for i := range 200 {
		minute := SpreadMinute(fmt.Sprintf("owner/repo-%d", i))
		assert.True(t, minute >= 0 && minute < 60, minute)
		minutes[minute] = true
	}
	assert.Greater(t, len(minutes), 30)
}

func TestValidatesTheShapeOfCronExpressions(t *testing.T) {
	for _, cron := range []string{"0 4 * * *", "*/15 * * * *", "0 9-17 * * MON-FRI", "0 0 1,15 * *", " 0 4 * * 1 "} {
		assert.NoError(t, ValidateCron(cron), cron)
	}
	for _, cron := range []string{"", "0 4 * *", "0 4 * * * *", "0 4 * * ?", "@daily"} {
		err := ValidateCron(cron)
		if assert.Error(t, err, cron) {
			assert.Contains(t, err.Error(), "eg: 0 4 * * 1-5", cron)
		}
	}
}

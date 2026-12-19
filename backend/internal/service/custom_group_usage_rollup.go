package service

import (
	"context"
	"time"

	appTimezone "github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

const groupUsageDateFormat = "2006-01-02"

// GroupUsageRollupRepository 是分组日汇总的可选持久化能力。
type GroupUsageRollupRepository interface {
	SyncGroupUsageRollups(ctx context.Context, todayStart time.Time) error
}

// GroupUsageTimezoneName 返回服务端配置的时区名称。
func GroupUsageTimezoneName() string {
	return appTimezone.Location().String()
}

// GroupUsageTodayStart 返回指定时刻在服务端配置时区内的自然日 UTC 起点。
func GroupUsageTodayStart(at time.Time) time.Time {
	year, month, day := at.In(appTimezone.Location()).Date()
	return groupUsageDayStart(year, month, day).UTC()
}

// GroupUsageYesterdayStart 返回指定时刻前一个本地日历日的 UTC 起点。
func GroupUsageYesterdayStart(at time.Time) time.Time {
	// 任一本地日至少 22 小时，当日起点前 12 小时必落在前一个日历日内。
	return GroupUsageTodayStart(GroupUsageTodayStart(at).Add(-12 * time.Hour))
}

// GroupUsageDaysBefore 返回 todayStart（本地自然日起点）之前 days 个本地日历日的 UTC 起点。
func GroupUsageDaysBefore(todayStart time.Time, days int) time.Time {
	// 以目标日正午为锚点，避免夏令时造成的 ±1 小时偏差跨日。
	return GroupUsageTodayStart(todayStart.Add(-time.Duration(days) * 24 * time.Hour).Add(12 * time.Hour))
}

// GroupUsageCeilHour 返回不早于 at 的、服务端配置时区内的整点（UTC 表示）。
// 与 PostgreSQL date_trunc('hour', ts, tz) 的分桶边界一致，半小时偏移时区的整点落在 :30（UTC）。
func GroupUsageCeilHour(at time.Time) time.Time {
	local := at.In(appTimezone.Location())
	intoHour := time.Duration(local.Minute())*time.Minute +
		time.Duration(local.Second())*time.Second +
		time.Duration(local.Nanosecond())
	if intoHour == 0 {
		return at.UTC()
	}
	return at.Add(time.Hour - intoHour).UTC()
}

// GroupUsageDate 返回指定时刻在服务端配置时区内的日期。
func GroupUsageDate(at time.Time) string {
	return at.In(appTimezone.Location()).Format(groupUsageDateFormat)
}

// ParseGroupUsageDate 解析服务端配置时区内的日期并返回该日期的起点。
func ParseGroupUsageDate(value string) (time.Time, error) {
	date, err := time.Parse(groupUsageDateFormat, value)
	if err != nil {
		return time.Time{}, err
	}
	year, month, day := date.Date()
	return groupUsageDayStart(year, month, day), nil
}

// groupUsageDayStart 返回本地日期 year-month-day 的第一个时刻（服务端配置时区）。
// 夏令时在零点跳变的日期，00:00 可能不存在或出现两次，此时返回该日期实际开始的时刻。
func groupUsageDayStart(year int, month time.Month, day int) time.Time {
	loc := appTimezone.Location()
	target := groupUsageDateOrdinal(year, month, day)
	start := time.Date(year, month, day, 0, 0, 0, 0, loc)
	if localGroupUsageDateOrdinal(start) == target && localGroupUsageDateOrdinal(start.Add(-time.Nanosecond)) < target {
		return start
	}
	// 在 [前一日正午, 当日正午] 内二分出本地日期首次到达目标日期的时刻。
	low := time.Date(year, month, day-1, 12, 0, 0, 0, loc)
	high := time.Date(year, month, day, 12, 0, 0, 0, loc)
	for high.Sub(low) > time.Nanosecond {
		mid := low.Add(high.Sub(low) / 2)
		if localGroupUsageDateOrdinal(mid) >= target {
			high = mid
		} else {
			low = mid
		}
	}
	return high
}

func localGroupUsageDateOrdinal(at time.Time) int {
	year, month, day := at.In(appTimezone.Location()).Date()
	return groupUsageDateOrdinal(year, month, day)
}

func groupUsageDateOrdinal(year int, month time.Month, day int) int {
	return year*10000 + int(month)*100 + day
}

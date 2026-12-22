package service

import (
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	iqTestPromptVarPattern = `\$\{([^{}]+)\}`
	iqTestSystemTimeFormat = "2006-01-02 15:04:05"
	iqTestDateOnlyFormat   = "2006-01-02"
	iqTestTimeOnlyFormat   = "15:04:05"
)

var (
	iqTestPromptVarRegexp   = regexp.MustCompile(iqTestPromptVarPattern)
	iqTestRandomRangeRegexp = regexp.MustCompile(`^(-?\d+)\s*-\s*(-?\d+)$`)
)

// renderIQTestPrompt expands built-in variables such as ${systime},
// ${season} and ${random:1-10} at enqueue time so the stored actual_prompt is
// the exact text sent to the model.
func renderIQTestPrompt(prompt string, now time.Time, loc *time.Location) string {
	if !strings.Contains(prompt, "${") {
		return prompt
	}
	if loc == nil {
		loc = now.Location()
	}
	now = now.In(loc)
	return iqTestPromptVarRegexp.ReplaceAllStringFunc(prompt, func(match string) string {
		parts := iqTestPromptVarRegexp.FindStringSubmatch(match)
		if len(parts) != 2 {
			return match
		}
		value, ok := resolveIQTestPromptVar(strings.TrimSpace(parts[1]), now)
		if !ok {
			return match
		}
		return value
	})
}

func resolveIQTestPromptVar(name string, now time.Time) (string, bool) {
	switch name {
	case "systime":
		return now.Format(iqTestSystemTimeFormat), true
	case "date":
		return now.Format(iqTestDateOnlyFormat), true
	case "time":
		return now.Format(iqTestTimeOnlyFormat), true
	case "timestamp":
		return strconv.FormatInt(now.Unix(), 10), true
	case "weekday":
		return iqTestWeekdayName(now.Weekday()), true
	case "season":
		return iqTestSeasonName(now.Month()), true
	case "random":
		return strconv.Itoa(rand.IntN(100) + 1), true
	case "uuid":
		return iqTestRandomUUID(), true
	}
	if !strings.HasPrefix(name, "random:") {
		return "", false
	}
	return resolveIQTestRandomVar(strings.TrimSpace(strings.TrimPrefix(name, "random:")))
}

func resolveIQTestRandomVar(spec string) (string, bool) {
	if spec == "" {
		return "", false
	}
	if strings.Contains(spec, "|") {
		options := strings.Split(spec, "|")
		trimmed := make([]string, 0, len(options))
		for _, option := range options {
			if option = strings.TrimSpace(option); option != "" {
				trimmed = append(trimmed, option)
			}
		}
		if len(trimmed) == 0 {
			return "", false
		}
		return trimmed[rand.IntN(len(trimmed))], true
	}
	parts := iqTestRandomRangeRegexp.FindStringSubmatch(spec)
	if len(parts) != 3 {
		return "", false
	}
	min, errMin := strconv.ParseInt(parts[1], 10, 64)
	max, errMax := strconv.ParseInt(parts[2], 10, 64)
	if errMin != nil || errMax != nil || min > max {
		return "", false
	}
	span := max - min + 1
	if span <= 0 {
		return "", false
	}
	return strconv.FormatInt(min+rand.Int64N(span), 10), true
}

func iqTestWeekdayName(day time.Weekday) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[day]
}

func iqTestRandomUUID() string {
	const alphabet = "0123456789abcdef"
	var b strings.Builder
	b.Grow(6)
	for i := 0; i < 6; i++ {
		b.WriteByte(alphabet[rand.IntN(len(alphabet))])
	}
	return b.String()
}

func iqTestSeasonName(month time.Month) string {
	switch month {
	case time.March, time.April, time.May:
		return "春季"
	case time.June, time.July, time.August:
		return "夏季"
	case time.September, time.October, time.November:
		return "秋季"
	default:
		return "冬季"
	}
}

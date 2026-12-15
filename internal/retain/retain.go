package retain

import (
	"regexp"
	"sort"
	"time"
)

// stamp is YYYYMMDD, or YYYYMMDDThh for hourly snapshots.
var stamp = regexp.MustCompile(`^[0-9]{8}(T[0-9]{2})?$`)

// PruneNames returns the oldest names to delete so that keep names remain.
// Names must sort chronologically, which the snapshot date format does.
func PruneNames(names []string, keep int) []string {
	if keep < 1 {
		keep = 1
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	if len(sorted) <= keep {
		return nil
	}
	return sorted[:len(sorted)-keep]
}

// FilterPrefix keeps names that start with schedule plus a hyphen and a
// date stamp this vault writes.
func FilterPrefix(names []string, schedule string) []string {
	prefix := schedule + "-"
	var out []string
	for _, name := range names {
		if len(name) <= len(prefix) || name[:len(prefix)] != prefix {
			continue
		}
		if stamp.MatchString(name[len(prefix):]) {
			out = append(out, name)
		}
	}
	return out
}

// Policy is how long each tier holds a snapshot. Daily, weekly, monthly, and
// yearly share one snap-YYYYMMDD. Hourly names are snap-YYYYMMDDThh.
// A keep of 0 on yearly means keep every 1 January.
type Policy struct {
	DailyOn     bool
	DailyKeep   int
	WeeklyOn    bool
	WeeklyKeep  int
	MonthlyOn   bool
	MonthlyKeep int
	YearlyOn    bool
	YearlyKeep  int
	HourlyOn    bool
	HourlyKeep  int
}

var snapName = regexp.MustCompile(`^snap-([0-9]{8})(T[0-9]{2})?$`)

// Drop returns snapshot names that no enabled tier still wants.
func Drop(names []string, pol Policy) []string {
	var hourly []string
	var days []snapDay
	for _, name := range names {
		m := snapName.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		when, err := time.Parse("20060102", m[1])
		if err != nil {
			continue
		}
		if m[2] != "" {
			hourly = append(hourly, name)
			continue
		}
		days = append(days, snapDay{name: name, when: when})
	}
	sort.Strings(hourly)
	sort.Slice(days, func(i, j int) bool { return days[i].name < days[j].name })

	keep := map[string]bool{}
	if pol.HourlyOn {
		keepLast(hourly, pol.HourlyKeep, keep)
	}
	if pol.DailyOn {
		daily := make([]string, len(days))
		for i, d := range days {
			daily[i] = d.name
		}
		keepLast(daily, pol.DailyKeep, keep)
	}
	if pol.WeeklyOn {
		var weekly []string
		for _, d := range days {
			if d.when.Weekday() == time.Sunday {
				weekly = append(weekly, d.name)
			}
		}
		keepLast(weekly, pol.WeeklyKeep, keep)
	}
	if pol.MonthlyOn {
		var monthly []string
		for _, d := range days {
			if d.when.Day() == 1 {
				monthly = append(monthly, d.name)
			}
		}
		keepLast(monthly, pol.MonthlyKeep, keep)
	}
	if pol.YearlyOn {
		var yearly []string
		for _, d := range days {
			if d.when.Month() == time.January && d.when.Day() == 1 {
				yearly = append(yearly, d.name)
			}
		}
		if pol.YearlyKeep <= 0 {
			for _, name := range yearly {
				keep[name] = true
			}
		} else {
			keepLast(yearly, pol.YearlyKeep, keep)
		}
	}
	var drop []string
	seen := map[string]bool{}
	consider := append([]string{}, hourly...)
	for _, d := range days {
		consider = append(consider, d.name)
	}
	for _, name := range consider {
		if seen[name] || keep[name] {
			continue
		}
		seen[name] = true
		drop = append(drop, name)
	}
	sort.Strings(drop)
	return drop
}

type snapDay struct {
	name string
	when time.Time
}

// TierMarks reports which retention tiers currently hold each snapshot name.
type TierMarks struct {
	Daily   bool
	Weekly  bool
	Monthly bool
	Yearly  bool
	Hourly  bool
}

func Marks(names []string, pol Policy) map[string]TierMarks {
	out := map[string]TierMarks{}
	var hourly []string
	var days []snapDay
	for _, name := range names {
		m := snapName.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		when, err := time.Parse("20060102", m[1])
		if err != nil {
			continue
		}
		if m[2] != "" {
			hourly = append(hourly, name)
			continue
		}
		days = append(days, snapDay{name: name, when: when})
	}
	sort.Strings(hourly)
	sort.Slice(days, func(i, j int) bool { return days[i].name < days[j].name })
	mark := func(list []string, n int, set func(*TierMarks)) {
		if n < 1 || len(list) == 0 {
			return
		}
		keep := map[string]bool{}
		keepLast(list, n, keep)
		for name := range keep {
			m := out[name]
			set(&m)
			out[name] = m
		}
	}
	if pol.HourlyOn {
		mark(hourly, pol.HourlyKeep, func(m *TierMarks) { m.Hourly = true })
	}
	if pol.DailyOn {
		daily := make([]string, len(days))
		for i, d := range days {
			daily[i] = d.name
		}
		mark(daily, pol.DailyKeep, func(m *TierMarks) { m.Daily = true })
	}
	if pol.WeeklyOn {
		var weekly []string
		for _, d := range days {
			if d.when.Weekday() == time.Sunday {
				weekly = append(weekly, d.name)
			}
		}
		mark(weekly, pol.WeeklyKeep, func(m *TierMarks) { m.Weekly = true })
	}
	if pol.MonthlyOn {
		var monthly []string
		for _, d := range days {
			if d.when.Day() == 1 {
				monthly = append(monthly, d.name)
			}
		}
		mark(monthly, pol.MonthlyKeep, func(m *TierMarks) { m.Monthly = true })
	}
	if pol.YearlyOn {
		var yearly []string
		for _, d := range days {
			if d.when.Month() == time.January && d.when.Day() == 1 {
				yearly = append(yearly, d.name)
			}
		}
		n := pol.YearlyKeep
		if n <= 0 {
			n = len(yearly)
		}
		mark(yearly, n, func(m *TierMarks) { m.Yearly = true })
	}
	return out
}

func keepLast(sorted []string, n int, keep map[string]bool) {
	if n < 1 || len(sorted) == 0 {
		return
	}
	if n > len(sorted) {
		n = len(sorted)
	}
	for _, name := range sorted[len(sorted)-n:] {
		keep[name] = true
	}
}

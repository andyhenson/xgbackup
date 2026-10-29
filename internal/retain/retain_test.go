package retain

import "testing"

func TestPruneNames(t *testing.T) {
	names := []string{"daily-20260103", "daily-20260101", "daily-20260102"}
	got := PruneNames(names, 2)
	if len(got) != 1 || got[0] != "daily-20260101" {
		t.Fatalf("got %v", got)
	}
	if PruneNames(names, 7) != nil {
		t.Fatal("expected nothing to prune")
	}
}

func TestFilterPrefix(t *testing.T) {
	names := []string{
		"daily-20260101",
		"weekly-20260101",
		"daily-note",
		"hourly-20260101T15",
		"daily-20260101T000000Z",
	}
	got := FilterPrefix(names, "daily")
	if len(got) != 1 || got[0] != "daily-20260101" {
		t.Fatalf("daily %v", got)
	}
	hourly := FilterPrefix(names, "hourly")
	if len(hourly) != 1 || hourly[0] != "hourly-20260101T15" {
		t.Fatalf("hourly %v", hourly)
	}
}

func TestDropTiers(t *testing.T) {
	names := []string{
		"snap-20260101", // Thursday, 1 Jan, yearly and monthly
		"snap-20260104", // Sunday
		"snap-20260105",
		"snap-20260111", // Sunday
		"snap-20260201", // 1 Feb, monthly
		"snap-20260105T09",
		"snap-20260105T10",
	}
	got := Drop(names, Policy{
		DailyOn: true, DailyKeep: 2,
		WeeklyOn: true, WeeklyKeep: 1,
		MonthlyOn: true, MonthlyKeep: 1,
		YearlyOn: true, YearlyKeep: 0,
		HourlyOn: true, HourlyKeep: 1,
	})
	wantDrop := map[string]bool{
		"snap-20260104": true, "snap-20260105": true, "snap-20260105T09": true,
	}
	if len(got) != len(wantDrop) {
		t.Fatalf("drop %v", got)
	}
	for _, name := range got {
		if !wantDrop[name] {
			t.Fatalf("unexpected drop %s in %v", name, got)
		}
	}
}

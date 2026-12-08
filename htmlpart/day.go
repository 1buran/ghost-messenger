package htmlpart

import "time"

// DayKey returns the local calendar day of ts, the key that groups chat rows.
func DayKey(ts time.Time) string {
	return ts.Format(time.DateOnly)
}

// DayRule renders the horizontal rule that starts a chat day.
func DayRule(day string) []byte {
	if day == "" {
		return nil
	}
	return renderTemplate("day-sep.html", map[string]any{
		"Day":   day,
		"Label": dayLabel(day),
	})
}

func dayLabel(day string) string {
	ts, err := time.ParseInLocation(time.DateOnly, day, time.Local)
	if err != nil {
		return day
	}
	if ts.Year() != time.Now().Year() {
		return ts.Format("Mon 02 Jan 2006")
	}
	return ts.Format("Mon 02 Jan")
}

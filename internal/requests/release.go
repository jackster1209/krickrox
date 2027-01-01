package requests

import (
	"time"

	"github.com/Silo-Server/silo-server/internal/metadata/tmdb"
)

// No server setting selects a home-release territory. Language and the
// television guide's time zone are unrelated to the request calendar.
const releaseRegion = "US"

func releaseDay(now time.Time, zone *time.Location) string {
	if zone == nil {
		zone = time.UTC
	}
	return now.In(zone).Format(time.DateOnly)
}

// Keep the provider's calendar date even when midnight carries an offset.
func calendarDate(value string) string {
	if t, err := time.Parse(time.DateOnly, value); err == nil && t.Year() > 0 {
		return value
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil && t.Year() > 0 {
		return t.Format(time.DateOnly)
	}
	return ""
}

type releaseEvidence struct {
	Kind   string
	Date   string
	Until  string
	Season int
}

// A zero result means we cannot rule out availability. An error contacting
// the provider is handled separately and does not reset a good observation.
func resolveRelease(r Request, d *tmdb.MediaDetail, counts map[int]SeasonCounts, region, day string) releaseEvidence {
	if d == nil {
		return releaseEvidence{}
	}
	if r.MediaType == MediaTypeMovie {
		return movieRelease(d, region, day)
	}
	if r.MediaType != MediaTypeSeries {
		return releaseEvidence{}
	}
	if len(r.Seasons) == 0 {
		date := d.FirstAirDate
		if date == "" {
			for _, s := range d.Seasons {
				if s.Number == 1 {
					date = s.AirDate
					break
				}
			}
		}
		if valid := calendarDate(date); valid != "" {
			return releaseEvidence{Kind: "series", Date: valid}
		}
		if date == "" && preRelease(d.Status) {
			return releaseEvidence{Kind: "series_tbd"}
		}
		return releaseEvidence{}
	}
	var next releaseEvidence
	for _, n := range r.Seasons {
		c := counts[n]
		if c.Have > 0 && c.Aired == 0 {
			return releaseEvidence{}
		}
		if seasonDelivered(c, false) {
			continue
		}
		var start string
		found := false
		for _, season := range d.Seasons {
			if season.Number == n {
				start = season.AirDate
				found = true
				break
			}
		}
		if !found {
			return releaseEvidence{}
		}
		date := calendarDate(start)
		if date == "" {
			if c.Aired > 0 || start != "" || !preRelease(d.Status) || d.FirstAirDate != "" && calendarDate(d.FirstAirDate) <= day {
				return releaseEvidence{}
			}
			if next.Kind == "" {
				next = releaseEvidence{Kind: "season_tbd", Season: n}
			}
			continue
		}
		if c.Aired > 0 && date > day {
			return releaseEvidence{}
		}
		if next.Date == "" || date < next.Date {
			next = releaseEvidence{Kind: "season", Season: n, Date: date}
		}
	}
	return next
}

func preRelease(status string) bool {
	switch status {
	case "Planned", "In Production", "Post Production", "Pilot":
		return true
	}
	return false
}

func movieRelease(d *tmdb.MediaDetail, region, day string) releaseEvidence {
	if len(region) != 2 {
		return releaseEvidence{}
	}
	var first releaseEvidence
	var theatrical string
	for _, v := range d.Releases {
		if v.Country != region || v.Type < 2 || v.Type > 5 {
			continue
		}
		date := calendarDate(v.Date)
		if date == "" {
			return releaseEvidence{}
		}
		if v.Type <= 3 {
			if theatrical == "" || date < theatrical {
				theatrical = date
			}
			continue
		}
		if first.Date == "" || date < first.Date || date == first.Date && v.Type == 4 {
			first = releaseEvidence{Kind: "digital", Date: date}
			if v.Type == 5 {
				first.Kind = "physical"
			}
		}
	}
	if first.Date != "" {
		return first
	}
	if theatrical > day || theatrical == "" && preRelease(d.Status) {
		return releaseEvidence{Kind: "home_tbd", Until: theatrical}
	}
	return releaseEvidence{}
}

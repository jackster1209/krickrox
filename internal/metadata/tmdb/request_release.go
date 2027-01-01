package tmdb

// Release retains only country, distribution channel and calendar evidence.
type Release struct {
	Country string
	Type    int
	Date    string
}

func movieReleases(response *releaseDatesResponse) []Release {
	var out []Release
	if response != nil {
		for _, country := range response.Results {
			for _, entry := range country.ReleaseDates {
				if entry.Type >= 2 && entry.Type <= 5 {
					out = append(out, Release{country.ISO3166, entry.Type, entry.ReleaseDate})
				}
			}
		}
	}
	return out
}

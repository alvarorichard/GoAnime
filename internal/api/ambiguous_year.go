package api

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/alvarorichard/Goanime/v2/internal/api/movie"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/plutotv"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

// Some catalogs name no release year (PlutoTV lists series with an id, a slug
// and a name), while others list a remake or revival under the same title with
// its year: iCarly (2007) and iCarly (2021) from TopCine and StartFlix, and a
// yearless iCarly from PlutoTV. The results screen groups a work by title,
// kind and year, and a copy with no year fits every group of its title, so the
// yearless iCarly landed on whichever came first — the 2021 revival, when it
// is the 2007 original that PlutoTV carries.
//
// A Pluto TV movie can be identified by its catalog ID. Use that record when
// choosing between remakes. Other yearless results retain the IMDb fallback.

const (
	// ambiguousYearBudget bounds the edition lookups of one search.
	ambiguousYearBudget = 6 * time.Second
	// maxAmbiguousLookups caps the titles one search asks IMDb about.
	maxAmbiguousLookups = 3
)

// imdbTitlesFn asks IMDb for the titles named like a query; a seam for tests.
var imdbTitlesFn = func(name string) ([]movie.IMDbTitle, error) {
	return movie.NewIMDbClient().SearchTitles(name)
}

var (
	imdbTitlesMu    sync.Mutex
	imdbTitlesCache = map[string][]movie.IMDbTitle{}
)

// cachedIMDbTitles is imdbTitlesFn, remembered per name for the process: the
// search retry loop searches the same words again and again.
func cachedIMDbTitles(name string) ([]movie.IMDbTitle, error) {
	key := yearTitleKey(name)
	imdbTitlesMu.Lock()
	if titles, ok := imdbTitlesCache[key]; ok {
		imdbTitlesMu.Unlock()
		return titles, nil
	}
	imdbTitlesMu.Unlock()
	titles, err := imdbTitlesFn(name)
	if err != nil {
		return nil, err
	}
	imdbTitlesMu.Lock()
	imdbTitlesCache[key] = titles
	imdbTitlesMu.Unlock()
	return titles, nil
}

// yearTitleKey folds a title into what two catalogs' spellings share: tags,
// a trailing year and audio words off, lower case, letters and digits only.
func yearTitleKey(name string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(yearLookupName(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// yearLookupName is a result's title as IMDb would spell it, without the
// scraper's tags, year and audio words.
func yearLookupName(name string) string {
	name = movie.CleanMediaName(name)
	for _, audio := range []string{"(dublado)", "(legendado)"} {
		if i := strings.Index(strings.ToLower(name), audio); i >= 0 {
			name = name[:i] + name[i+len(audio):]
		}
	}
	return strings.Join(strings.Fields(name), " ")
}

// imdbKindsFor is the IMDb type ids that count as the same kind of title.
func imdbKindsFor(mediaType models.MediaType) map[string]bool {
	if mediaType == models.MediaTypeMovie {
		return map[string]bool{"movie": true, "tvMovie": true}
	}
	return map[string]bool{"tvSeries": true, "tvMiniSeries": true}
}

// yearGroup is the results that share a title and a kind.
type yearGroup struct {
	mediaType models.MediaType
	name      string // a cleaned title to ask IMDb with
	years     map[string]bool
	yearless  []*models.Anime
}

// resolvePlutoMovieYears removes disputed Pluto movies from the title-only
// IMDb fallback. A catalog date can differ from the release year, so only use one that
// matches one of the editions in the search results.
func resolvePlutoMovieYears(ctx context.Context, groups map[string]*yearGroup) {
	type pendingEdition struct {
		movie *models.Anime
		group *yearGroup
	}
	var pending []pendingEdition
	var pages []string
	for _, g := range groups {
		if g.mediaType != models.MediaTypeMovie {
			continue
		}
		remaining := g.yearless[:0]
		for _, r := range g.yearless {
			if r.Source == plutotv.SourceName {
				pages = append(pages, r.URL)
				pending = append(pending, pendingEdition{r, g})
			} else {
				remaining = append(remaining, r)
			}
		}
		g.yearless = remaining
	}
	if len(pages) == 0 {
		return
	}
	years, err := PlutoTVClientFn().MovieReleaseYears(ctx, pages)
	if err != nil {
		util.Debug("Pluto TV release dates unavailable", "err", err)
		return
	}
	for _, edition := range pending {
		if year := years[edition.movie.URL]; year != "" && (len(edition.group.years) < 2 || edition.group.years[year]) {
			edition.movie.Year = year
			util.Debug("Matched Pluto TV movie edition", "title", edition.movie.Name, "year", year)
		}
	}
}

// resolveAmbiguousYears identifies yearless copies when the other results
// include more than one release year for the same title and media kind.
func resolveAmbiguousYears(parent context.Context, results []*models.Anime) {
	groups := map[string]*yearGroup{}
	var order []string
	for _, r := range results {
		if r == nil || (r.MediaType != models.MediaTypeMovie && r.MediaType != models.MediaTypeTV) {
			continue
		}
		key := string(r.MediaType) + "|" + yearTitleKey(r.Name)
		if yearTitleKey(r.Name) == "" {
			continue
		}
		g := groups[key]
		if g == nil {
			g = &yearGroup{mediaType: r.MediaType, name: yearLookupName(r.Name), years: map[string]bool{}}
			groups[key] = g
			order = append(order, key)
		}
		if r.Year != "" {
			g.years[r.Year] = true
		} else {
			g.yearless = append(g.yearless, r)
		}
	}

	ctx, cancel := context.WithTimeout(parent, ambiguousYearBudget)
	defer cancel()
	resolvePlutoMovieYears(ctx, groups)

	var todo []*yearGroup
	for _, key := range order {
		if g := groups[key]; len(g.yearless) > 0 && len(g.years) >= 2 {
			todo = append(todo, g)
		}
	}
	if len(todo) > maxAmbiguousLookups {
		todo = todo[:maxAmbiguousLookups]
	}
	if len(todo) == 0 {
		return
	}

	type answer struct {
		titles []movie.IMDbTitle
		err    error
	}
	answers := make([]chan answer, len(todo))
	for i, g := range todo {
		answers[i] = make(chan answer, 1)
		go func() {
			titles, err := cachedIMDbTitles(g.name)
			answers[i] <- answer{titles, err}
		}()
	}
	for i, g := range todo {
		select {
		case a := <-answers[i]:
			if a.err != nil {
				util.Debug("IMDb year lookup failed", "title", g.name, "err", a.err)
				continue
			}
			year := originalYear(a.titles, g)
			if year == "" {
				util.Debug("IMDb knows no original for this title", "title", g.name)
				continue
			}
			for _, r := range g.yearless {
				util.Debug("A yearless copy takes its title's original year", "title", r.Name, "source", r.Source, "year", year)
				r.Year = year
			}
		case <-ctx.Done():
			util.Debug("IMDb year lookups ran out of time", "title", g.name)
			return
		}
	}
}

// originalYear is the earliest year IMDb lists for exactly this title and
// kind, as text, or "".
func originalYear(titles []movie.IMDbTitle, g *yearGroup) string {
	want := yearTitleKey(g.name)
	kinds := imdbKindsFor(g.mediaType)
	best := 0
	for _, t := range titles {
		if t.Year <= 0 || !kinds[t.Kind] || yearTitleKey(t.Title) != want {
			continue
		}
		if best == 0 || t.Year < best {
			best = t.Year
		}
	}
	if best == 0 {
		return ""
	}
	return (&movie.IMDbTitle{Year: best}).YearString()
}

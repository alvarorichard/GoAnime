// Package api provides enhanced anime search and streaming capabilities.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/util"
	"github.com/alvarorichard/Goanime/v2/internal/util/jsonx"
	"github.com/pkg/errors"
)

// ptbrURLSuffixes are noise suffixes commonly appended to anime URL slugs
// on Brazilian streaming sites like Goyabu and AnimeFire.
// The optional trailing \d+ handles Goyabu internal IDs (e.g. naruto-classico-online-hd-4).
var ptbrURLSuffixes = regexp.MustCompile(
	`(?i)(?:-(?:dublado|legendado|online|hd|completo|todos-os-episodios))+(?:-\d+)?$`,
)

// aniListEndpoint is the GraphQL URL used by FetchAnimeFromAniListWithURL.
// Exposed as a package var so tests can redirect requests to an httptest.Server.
var aniListEndpoint = "https://graphql.anilist.co"

// extractRomajiFromURL extracts a romaji anime title from a Goyabu or AnimeFire URL slug.
//
// Brazilian anime sites use romaji-based URL slugs:
//
//	https://goyabu.io/anime/nanatsu-no-taizai          → "nanatsu no taizai"
//	https://goyabu.io/anime/shingeki-no-kyojin-dublado  → "shingeki no kyojin"
//	https://animefire.plus/animes/naruto-shippuuden-dublado-todos-os-episodios → "naruto shippuuden"
//
// This extracted romaji title can then be used to search AniList when
// the original PT-BR display title fails to match.
func extractRomajiFromURL(rawURL string) string {
	if rawURL == "" {
		return ""
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Path == "" {
		return ""
	}

	// Get the last path segment: /anime/nanatsu-no-taizai → nanatsu-no-taizai
	path := strings.TrimRight(parsed.Path, "/")
	segments := strings.Split(path, "/")
	if len(segments) == 0 {
		return ""
	}
	slug := segments[len(segments)-1]

	// Ignore non-slug segments (e.g. bare domain, "anime", "animes")
	if slug == "" || slug == "anime" || slug == "animes" {
		return ""
	}

	// Remove known PT-BR noise suffixes
	slug = ptbrURLSuffixes.ReplaceAllString(slug, "")

	// Replace hyphens with spaces
	title := strings.ReplaceAll(slug, "-", " ")

	return strings.TrimSpace(title)
}

// generateSearchVariationsWithURL extends generateSearchVariations by adding
// a romaji title extracted from the anime's URL slug.
func generateSearchVariationsWithURL(cleanedName, animeURL string) []string {
	variations := generateSearchVariations(cleanedName)

	romaji := extractRomajiFromURL(animeURL)
	if romaji == "" || strings.EqualFold(romaji, cleanedName) {
		return variations
	}

	// Check if romaji is already in variations (case-insensitive)
	for _, v := range variations {
		if strings.EqualFold(v, romaji) {
			return variations
		}
	}

	// Prepend romaji right after the original name
	result := make([]string, 0, len(variations)+2)
	result = append(result, variations[0], romaji) // original name first, URL romaji second

	// Also add title-cased version
	titleCased := toTitleCase(romaji)
	if titleCased != romaji {
		result = append(result, titleCased)
	}

	result = append(result, variations[1:]...) // remaining variations
	return result
}

// toTitleCase capitalizes the first letter of each word.
func toTitleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(string(w[0])) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// reSeasonNumber finds the season number a title names, in English or
// Portuguese.
var reSeasonNumber = regexp.MustCompile(`(?i)\bseason\s*(\d+)\b|\b(\d+)\s*(?:st|nd|rd|th)\s+season\b|\b(\d+)\s*[ªº]?\s*temporada\b|\btemporada\s*(\d+)\b`)

// seasonSearchTerm is "<cleanedName> Season N" for a title naming a season
// after the first, and empty for any other.
func seasonSearchTerm(animeName, cleanedName string) string {
	match := reSeasonNumber.FindStringSubmatch(animeName)
	if match == nil || cleanedName == "" {
		return ""
	}
	season, err := strconv.Atoi(strings.Join(match[1:], ""))
	if err != nil || season < 2 {
		return ""
	}
	// Some titles keep the marker through CleanTitle ("Season 2 (Dub)").
	base := strings.Join(strings.Fields(reSeasonNumber.ReplaceAllString(cleanedName, "")), " ")
	return fmt.Sprintf("%s Season %d", base, season)
}

// FetchAnimeFromAniListWithURL is like FetchAnimeFromAniList but also tries
// romaji title extracted from the anime URL when the display name fails.
func FetchAnimeFromAniListWithURL(animeName, animeURL string) (*models.AniListResponse, error) {
	cleanedName := CleanTitle(animeName)
	util.Debugf("Querying AniList for: '%s' (original: '%s', url: '%s')", cleanedName, animeName, animeURL)

	// CleanTitle drops the season, and AniList keeps one entry per season: the
	// bare title answers with season 1 (#254). Ask for the season by name first.
	seasonName := seasonSearchTerm(animeName, cleanedName)

	// Check cache first
	cache := util.GetAniListCache()
	cacheKey := "anilist:" + strings.ToLower(cleanedName)
	if seasonName != "" {
		cacheKey = "anilist:" + strings.ToLower(seasonName)
	}
	if cached, found := cache.Get(cacheKey); found {
		var result models.AniListResponse
		if err := jsonx.Unmarshal(cached, &result); err == nil && result.Data.Media.ID != 0 {
			util.Debugf("AniList cache hit for: '%s'", cleanedName)
			return &result, nil
		}
	}

	// A session that has already been told the API is off does not ask again.
	if aniListIsDisabled() {
		return nil, ErrAniListAPIDisabled
	}

	// Generate search variations including romaji from URL
	searchVariations := generateSearchVariationsWithURL(cleanedName, animeURL)
	if seasonName != "" {
		searchVariations = append([]string{seasonName}, searchVariations...)
	}

	query := `query ($search: String) {
        Media(search: $search, type: ANIME) {
            id
            title { romaji english native }
            idMal
            coverImage { large }
            synonyms
        }
    }`

	var lastErr error
	for _, searchTerm := range searchVariations {
		util.Debugf("Trying AniList search with: '%s'", searchTerm)

		jsonData, err := json.Marshal(map[string]any{
			"query": query,
			"variables": map[string]any{
				"search": searchTerm,
			},
		})
		if err != nil {
			lastErr = fmt.Errorf("JSON marshal failed: %w", err)
			continue
		}

		resp, body, err := aniListPost(aniListEndpoint, jsonData) //nolint:bodyclose // aniListPost reads and closes the body before returning.
		if err != nil {
			lastErr = fmt.Errorf("AniList request failed: %w", err)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			// An API that has announced it is switched off will answer every
			// remaining search variation the same way, so stop rather than
			// walking the list. Returning the named error also lets the caller
			// fall back to another source instead of reporting a bare 403.
			if bodySaysAniListDisabled(body) {
				noteAniListDisabled()
				return nil, ErrAniListAPIDisabled
			}
			// Cap the logged body: a Cloudflare challenge page is ~6KB of
			// HTML/JS per attempt that buries the rest of the debug log.
			snippet := string(body)
			if len(snippet) > 300 {
				snippet = snippet[:300] + "… (truncated)"
			}
			util.Debugf("AniList error response (%d bytes): %s", len(body), snippet)
			lastErr = fmt.Errorf("AniList returned: %s", resp.Status)
			continue
		}

		var result models.AniListResponse
		if err := jsonx.Unmarshal(body, &result); err != nil {
			lastErr = fmt.Errorf("JSON decode failed: %w", err)
			continue
		}

		if result.Data.Media.ID == 0 {
			lastErr = errors.New("no matching anime found on AniList")
			continue
		}

		cache.Set(cacheKey, body)

		util.Debugf("AniList found: ID=%d, MAL=%d, Title=%s (search term: '%s')",
			result.Data.Media.ID,
			result.Data.Media.IDMal,
			result.Data.Media.Title.Romaji,
			searchTerm)

		return &result, nil
	}

	return nil, lastErr
}

// aniListByIDQuery reads one entry by id, with the fields the title search
// asks for, so both answers fill the same models.AniListResponse.
const aniListByIDQuery = `query ($id: Int) {
        Media(id: $id, type: ANIME) {
            id
            title { romaji english native }
            idMal
            coverImage { large }
            synonyms
        }
    }`

// FetchAnimeFromAniListByID reads the AniList entry with the given id. A
// source that names the entry itself (Miruro's results carry their AniList
// id) is looked up this way, exactly, instead of by a title that can match
// another season or another show of the same name.
func FetchAnimeFromAniListByID(id int) (*models.AniListResponse, error) {
	if id <= 0 {
		return nil, fmt.Errorf("no AniList id to look up (%d)", id)
	}
	cache := util.GetAniListCache()
	cacheKey := "anilist:id:" + strconv.Itoa(id)
	if cached, found := cache.Get(cacheKey); found {
		var result models.AniListResponse
		if err := jsonx.Unmarshal(cached, &result); err == nil && result.Data.Media.ID == id {
			return &result, nil
		}
	}
	if aniListIsDisabled() {
		return nil, ErrAniListAPIDisabled
	}

	jsonData, err := json.Marshal(map[string]any{
		"query":     aniListByIDQuery,
		"variables": map[string]any{"id": id},
	})
	if err != nil {
		return nil, fmt.Errorf("JSON marshal failed: %w", err)
	}
	resp, body, err := aniListPost(aniListEndpoint, jsonData) //nolint:bodyclose // aniListPost reads and closes the body before returning.
	if err != nil {
		return nil, fmt.Errorf("AniList request failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		if bodySaysAniListDisabled(body) {
			noteAniListDisabled()
			return nil, ErrAniListAPIDisabled
		}
		return nil, fmt.Errorf("AniList returned: %s", resp.Status)
	}
	var result models.AniListResponse
	if err := jsonx.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("JSON decode failed: %w", err)
	}
	if result.Data.Media.ID != id {
		return nil, fmt.Errorf("AniList has no anime with id %d", id)
	}
	cache.Set(cacheKey, body)
	return &result, nil
}

// fetchAniListForAnime is the lookup enrichAnimeData makes: by id when the
// anime already carries one, by title otherwise. A failed id lookup falls
// back to the title, except when AniList is switched off, which the caller
// handles.
func fetchAniListForAnime(anime *models.Anime) (*models.AniListResponse, error) {
	if anime.AnilistID > 0 {
		info, err := FetchAnimeFromAniListByID(anime.AnilistID)
		if err == nil || errors.Is(err, ErrAniListAPIDisabled) {
			return info, err
		}
		util.Debugf("AniList lookup of id %d failed, searching by title instead: %v", anime.AnilistID, err)
	}
	return FetchAnimeFromAniListWithURL(anime.Name, anime.URL)
}

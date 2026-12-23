package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alvarorichard/Goanime/v2/internal/favorites"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/charmbracelet/x/ansi"
)

const (
	wideResultsBreakpoint = 100
	// resultsGutter separates the result list from the details panel.
	resultsGutter = 2
	// maxNoticeLines is how many lines a notice wraps to before it is cut.
	maxNoticeLines = 2
)

// resultsListWidth is the column the result list takes on a wide screen; the
// details panel gets the rest.
func resultsListWidth(width int) int {
	return width * 3 / 5
}

var (
	// ErrSelectionBack means the user requested the previous screen.
	ErrSelectionBack = errors.New("back from anime selection")
	// ErrSelectionCancelled means the user quit the result screen.
	ErrSelectionCancelled = errors.New("anime selection cancelled")
	// ErrNoAnimeResults prevents opening an empty result screen.
	ErrNoAnimeResults = errors.New("no anime results to select")
)

// resultsNotice holds a message for the next result screen to show above the
// list.
var resultsNotice struct {
	sync.Mutex
	text string
}

// NoticeOnNextResults makes the next result screen show text above the list.
//
// It is how a step that sends the user back to the results, such as opening a
// title that has no episodes yet, says why: anything printed to the terminal
// before the screen opens is hidden behind it.
func NoticeOnNextResults(text string) {
	resultsNotice.Lock()
	resultsNotice.text = singleLine(text)
	resultsNotice.Unlock()
}

// takeResultsNotice returns the pending notice and clears it, so it is shown
// once.
func takeResultsNotice() string {
	resultsNotice.Lock()
	defer resultsNotice.Unlock()
	text := resultsNotice.text
	resultsNotice.text = ""
	return text
}

// renderNotice draws a notice after a crimson "!" block, wrapped to at most
// maxNoticeLines lines and followed by a blank line. It is "" for no notice.
func renderNotice(theme *Theme, notice string, width int) string {
	if notice == "" {
		return ""
	}
	block := theme.Notice.Render("!")
	indent := lipgloss.Width(block) + 1
	if Plain() {
		block = "[!]"
		indent = len(block) + 1
	}
	room := width - indent
	if room < minTitleWidth {
		return theme.Primary.Render(ansi.Truncate(notice, width, "…")) + "\n"
	}
	wrapped := strings.Split(ansi.Wrap(notice, room, ""), "\n")
	if len(wrapped) > maxNoticeLines {
		wrapped = append(wrapped[:maxNoticeLines-1],
			ansi.Truncate(strings.Join(wrapped[maxNoticeLines-1:], " "), room, "…"))
	}
	lines := make([]string, len(wrapped))
	for i, text := range wrapped {
		lead := strings.Repeat(" ", indent)
		if i == 0 {
			lead = block + " "
		}
		lines[i] = lead + theme.Text.Render(text)
	}
	return strings.Join(lines, "\n") + "\n"
}

// ---- Grouped results (tela 3) ----

// animeVersion is one source's copy of a work: the row's anime plus the
// language it is in.
type animeVersion struct {
	anime *models.Anime
	// lang is the badge on the row ("PT-BR" or "EN").
	lang string
	// langWord is the word in the Details panel ("PT-BR" or "English").
	langWord string
}

// animeGroup is one work: every source's copy of the same title. The list
// shows one row per group; left/right picks the version (tela 3).
type animeGroup struct {
	title    string // display title, language tags stripped
	versions []animeVersion
	year     string
	media    string // "Anime", "Movie" or "TV"

	// key is the normalized title the versions share.
	key string
	// filmKind and filmYear are the "Movie"/"TV" label and release year of the
	// first movie or series version that carried them. They keep a remake or a
	// revival (iCarly 2007, iCarly 2021) from collapsing into the original.
	filmKind string
	filmYear string
}

// isFilmOrShow reports whether a media label is a movie or a series, the
// kinds whose release year tells two works of one title apart. Anime sources
// report the year of a season, which differs between sources for one work, so
// anime never splits by year.
func isFilmOrShow(media string) bool { return media == "Movie" || media == "TV" }

// sameWork reports whether a result is another copy of the group's work: the
// same title, not a movie next to a series, and not two different release
// years of a movie or series. An unknown year or an anime result never splits
// a group.
func (g *animeGroup) sameWork(titleKey, media, year string) bool {
	if g.key != titleKey {
		return false
	}
	if !isFilmOrShow(media) {
		return true
	}
	if g.filmKind != "" && g.filmKind != media {
		return false
	}
	return g.filmYear == "" || year == "" || g.filmYear == year
}

// add records a result as a version of the group.
func (g *animeGroup) add(anime *models.Anime) {
	g.versions = append(g.versions, makeVersion(anime))
	year, media := singleLine(anime.Year), mediaTypeLabel(anime.MediaType)
	if g.year == "" {
		g.year = year
	}
	if g.media == "" {
		g.media = media
	}
	if isFilmOrShow(media) {
		if g.filmKind == "" {
			g.filmKind = media
		}
		if g.filmYear == "" {
			g.filmYear = year
		}
	}
}

// groupAnimeResults groups search results by work, keeping the incoming
// order: the search already sorts closest match first. Nil entries are
// dropped; a nil-heavy list still yields no groups.
func groupAnimeResults(animes []*models.Anime) []animeGroup {
	// A movie without a verified edition gets a separate row when multiple
	// release years are present, even if it arrived before the dated copies.
	firstYear := make(map[string]string)
	remakes := make(map[string]bool)
	for _, a := range animes {
		if a == nil || a.MediaType != models.MediaTypeMovie || a.Year == "" {
			continue
		}
		titleKey := normalizeTitleKey(a.Name)
		if prior := firstYear[titleKey]; prior != "" && prior != a.Year {
			remakes[titleKey] = true
		}
		firstYear[titleKey] = a.Year
	}

	var groups []animeGroup
	for _, anime := range animes {
		if anime == nil {
			continue
		}
		titleKey := normalizeTitleKey(anime.Name)
		media, year := mediaTypeLabel(anime.MediaType), singleLine(anime.Year)
		pos := -1
		for i := range groups {
			if remakes[titleKey] && media == "Movie" && groups[i].filmKind == media && (year == "") != (groups[i].filmYear == "") {
				continue
			}
			if groups[i].sameWork(titleKey, media, year) {
				pos = i
				break
			}
		}
		if pos < 0 {
			groups = append(groups, animeGroup{title: cleanResultTitle(anime.Name), key: titleKey})
			pos = len(groups) - 1
		}
		groups[pos].add(anime)
	}
	return groups
}

func makeVersion(anime *models.Anime) animeVersion {
	badge, word := versionLanguage(anime)
	return animeVersion{anime: anime, lang: badge, langWord: word}
}

// versionLanguage is the language a result is in: the [PT-BR]/[English] tag
// the scrapers put on the name wins, otherwise the source decides (only
// HiAnime and Miruro are English).
func versionLanguage(anime *models.Anime) (badge, word string) {
	name := strings.ToLower(singleLine(anime.Name))
	switch {
	case strings.Contains(name, "[pt-br]"),
		strings.Contains(name, "[portuguese]"),
		strings.Contains(name, "[português]"):
		return "PT-BR", "PT-BR"
	case strings.Contains(name, "[english]"):
		return "EN", "English"
	}
	if src := strings.ToLower(singleLine(anime.Source)); strings.Contains(src, "hianime") || strings.Contains(src, "miruro") {
		return "EN", "English"
	}
	return "PT-BR", "PT-BR"
}

// displaySource is how a source reads on screen.
func displaySource(source string) string {
	if strings.EqualFold(strings.TrimSpace(source), "animefire.io") {
		return "AnimeFire"
	}
	return singleLine(source)
}

// cleanResultTitle strips the bracketed tags scrapers prepend ("[PT-BR]",
// "[English]", "[Movie]", "[TV]") and trailing audio words ("(Legendado)",
// "(Dublado)") so grouped rows show the work's title.
func cleanResultTitle(name string) string {
	title := singleLine(name)
	for {
		trimmed := strings.TrimSpace(title)
		if !strings.HasPrefix(trimmed, "[") {
			title = trimmed
			break
		}
		end := strings.Index(trimmed, "]")
		if end < 0 {
			break
		}
		title = strings.TrimSpace(trimmed[end+1:])
	}
	for _, audio := range []string{"(legendado)", "(dublado)"} {
		if strings.HasSuffix(strings.ToLower(title), audio) {
			title = strings.TrimSpace(title[:len(title)-len(audio)])
		}
	}
	if title == "" {
		return "Unknown title"
	}
	return title
}

// normalizeTitleKey folds a result name into its grouping key: tags off,
// lowercase, letters and digits only, single spaces.
func normalizeTitleKey(name string) string {
	title := strings.ToLower(cleanResultTitle(name))
	var sb strings.Builder
	space := false
	for _, r := range title {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			sb.WriteRune(r)
			space = false
		case unicode.IsSpace(r):
			if !space {
				sb.WriteRune(' ')
				space = true
			}
		}
	}
	return strings.TrimSpace(sb.String())
}

// groupBadges are the row's language badges: PT-BR before EN.
func (g *animeGroup) badges() []string {
	var badges []string
	seen := make(map[string]bool)
	for _, order := range []string{"PT-BR", "EN"} {
		for _, v := range g.versions {
			if v.lang == order && !seen[order] {
				seen[order] = true
				badges = append(badges, order)
			}
		}
	}
	return badges
}

// groupDescription is the row's second line: year, type and either the
// version count or the single version's source.
func (g *animeGroup) description() string {
	parts := make([]string, 0, 3)
	if g.year != "" {
		parts = append(parts, g.year)
	}
	if g.media != "" {
		parts = append(parts, resultMediaLabel(g.media))
	}
	if len(g.versions) == 1 {
		if source := displaySource(g.versions[0].anime.Source); source != "" {
			parts = append(parts, source)
		}
	} else {
		parts = append(parts, fmt.Sprintf(uiText("%d versions", "%d versões"), len(g.versions)))
	}
	if len(parts) == 0 {
		return uiText("Information unavailable", "Informações indisponíveis")
	}
	return strings.Join(parts, " · ")
}

type animeGroupItem struct {
	group  *animeGroup
	pos    int    // the group's position in the model
	number string // the row's position, zero padded to the widest one
	// favs is the model's set of FAVORITES keys, shared so a toggle shows on
	// the row at once; nil when favorites are not in use.
	favs map[string]bool
}

// FilterValue exposes the title and every version's metadata to the fuzzy
// filter, so typing a source ("hianime") finds its group.
func (i animeGroupItem) FilterValue() string {
	if i.group == nil {
		return ""
	}
	fields := []string{i.group.title}
	if i.group.year != "" {
		fields = append(fields, i.group.year)
	}
	if i.group.media != "" {
		fields = append(fields, i.group.media)
		if label := resultMediaLabel(i.group.media); label != i.group.media {
			fields = append(fields, label)
		}
	}
	for _, v := range i.group.versions {
		if v.anime == nil {
			continue
		}
		for _, value := range []string{
			displaySource(v.anime.Source), v.lang, v.langWord,
			singleLine(v.anime.Audio), singleLine(v.anime.Quality),
		} {
			if value != "" {
				fields = append(fields, value)
			}
		}
		if label := resultLanguageLabel(v.langWord); label != v.langWord {
			fields = append(fields, label)
		}
	}
	return strings.Join(fields, " ")
}

// Title returns the group's display title.
func (i animeGroupItem) Title() string {
	if i.group == nil || i.group.title == "" {
		return uiText("Unknown title", "Título desconhecido")
	}
	if i.group.title == "Unknown title" && len(i.group.versions) > 0 {
		raw := i.group.versions[0].anime
		if raw != nil && !strings.Contains(raw.Name, i.group.title) {
			return uiText("Unknown title", "Título desconhecido")
		}
	}
	return i.group.title
}

// Description returns the year, type and version count or source.
func (i animeGroupItem) Description() string {
	if i.group == nil {
		return uiText("Information unavailable", "Informações indisponíveis")
	}
	return i.group.description()
}

func (i animeGroupItem) row() row {
	var tags []string
	if i.group != nil {
		tags = i.group.badges()
		if i.favs[normalizeTitleKey(i.group.title)] {
			tags = append([]string{drawGlyph("★", "*")}, tags...)
		}
	}
	return row{number: i.number, title: i.Title(), desc: i.Description(), tags: tags}
}

// resultMediaLabel translates known categories without changing grouping or stored metadata.
func resultMediaLabel(media string) string {
	if media == "Movie" {
		return uiText(media, "Filme")
	}
	return media
}

func resultLanguageLabel(language string) string {
	if language == "English" {
		return uiText(language, "Inglês")
	}
	return language
}

// mediaTypeLabel is how a media type reads on screen.
func mediaTypeLabel(mediaType models.MediaType) string {
	switch mediaType {
	case models.MediaTypeAnime:
		return "Anime"
	case models.MediaTypeMovie:
		return "Movie"
	case models.MediaTypeTV:
		return "TV"
	default:
		return singleLine(string(mediaType))
	}
}

// SingleLine strips terminal controls and collapses metadata to one line.
// Exported so callers can sanitize titles before building breadcrumb trails.
func SingleLine(value string) string {
	return singleLine(value)
}

// singleLine strips terminal controls and collapses metadata to one line.
func singleLine(value string) string {
	value = ansi.Strip(value)
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
	return strings.Join(strings.Fields(value), " ")
}

type animeResultsModel struct {
	theme         Theme
	shell         Shell
	results       list.Model
	groups        []animeGroup
	versionSel    map[int]int // group position -> chosen version
	query         string
	notice        string
	selected      *models.Anime
	err           error
	filterPending bool
	// plainPanel is the details as plain text below the list (tela 9).
	plainPanel string
	// showHelp replaces the list with the KEYS overlay (tela 10).
	showHelp bool
	// favs is the FAVORITES list ctrl+f adds the highlighted work to, and
	// favKeys the keys in it, read once and kept in step with every toggle.
	favs    favoritesAPI
	favKeys map[string]bool
	// lists is the saved lists ctrl+l puts the work in; nil when the feature
	// is absent. picker is its overlay while it is open.
	lists  FavoriteLists
	picker *pickerState
}

// favoritesAPI is the part of the favorites store the result screen uses.
type favoritesAPI interface {
	Keys() map[string]bool
	Toggle(e favorites.Entry) (bool, error)
}

// newFavorites opens the favorites the result screen reads and writes. A
// variable so tests point it at a temporary file.
var newFavorites = func() favoritesAPI { return favorites.Default() }

// newAnimeResultsModel creates the styled, filterable anime result screen.
func newAnimeResultsModel(animes []*models.Anime) *animeResultsModel {
	return newAnimeResultsModelWithQuery(animes, "")
}

// newAnimeResultsModelWithQuery is newAnimeResultsModel with the search query,
// shown quoted at the right of the header (tela 3).
func newAnimeResultsModelWithQuery(animes []*models.Anime, query string) *animeResultsModel {
	theme := CurrentTheme()
	shell := NewShell(&theme, "Search > Results")
	if query = singleLine(query); query != "" {
		shell.Context = `"` + query + `"`
	}
	groups := groupAnimeResults(animes)
	favs := newFavorites()
	favKeys := map[string]bool{}
	if favs != nil {
		favKeys = favs.Keys()
	}
	digits := max(len(strconv.Itoa(len(groups))), 2)
	items := make([]list.Item, 0, len(groups))
	for i := range groups {
		items = append(items, animeGroupItem{group: &groups[i], pos: i, number: fmt.Sprintf("%0*d", digits, i+1), favs: favKeys})
	}

	delegate := rowDelegate{theme: &theme, twoLine: true, spacing: 1}

	m := &animeResultsModel{
		theme:      theme,
		shell:      shell,
		groups:     groups,
		versionSel: make(map[int]int),
		query:      query,
		notice:     takeResultsNotice(),
		favs:       favs,
		favKeys:    favKeys,
		lists:      newFavoriteLists(),
	}
	width, height := shell.ContentSize()
	results := list.New(items, delegate, width, max(height-m.noticeHeight(width), 1))
	results.KeyMap = fancyListKeyMap()
	results.DisableQuitKeybindings() // quit/back owned by the screen (ctrl+c / q / esc)
	styleList(&results, &m.theme, uiText("type to filter these results", "Digite para filtrar os resultados"))
	versions := 0
	for _, g := range groups {
		versions += len(g.versions)
	}
	results.SetStatusBarItemName(
		uiText("title · closest match first", "título · mais relevante primeiro"),
		fmt.Sprintf(uiText("titles · %d versions · closest match first", "títulos · %d versões · mais relevantes primeiro"), versions),
	)
	results.AdditionalShortHelpKeys = func() []key.Binding {
		return []key.Binding{
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", uiText("open", "abrir"))),
			key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", uiText("back", "voltar"))),
		}
	}
	m.results = results
	m.reservePlainPanel()
	return m
}

// reservePlainPanel renders the details as plain text below the list and
// shrinks the list to make room, so nothing is drawn cut off (tela 9). The
// panel follows the highlighted work, so callers refresh it after every
// update that can move the highlight.
func (m *animeResultsModel) reservePlainPanel() {
	m.plainPanel = ""
	if !Plain() {
		return
	}
	width, height := m.shell.ContentSize()
	height = max(height-m.noticeHeight(width), 1)
	panel := fitPanel(&m.theme, m.detailsContent(), width, height)
	if panel == "" {
		m.results.SetSize(width, height)
		return
	}
	m.plainPanel = panel
	m.results.SetSize(width, max(height-lipgloss.Height(panel)-1, 1))
}

// resize fits the list to the shell and the notice above it.
func (m *animeResultsModel) resize() {
	width, height := m.shell.ContentSize()
	listWidth := width
	if width >= wideResultsBreakpoint && !Plain() {
		listWidth = resultsListWidth(width) - resultsGutter
	}
	m.results.SetSize(listWidth, max(height-m.noticeHeight(width), 1))
	m.reservePlainPanel()
}

// noticeHeight is the rows the notice takes above the list at width.
func (m *animeResultsModel) noticeHeight(width int) int {
	if m.notice == "" {
		return 0
	}
	return lipgloss.Height(renderNotice(&m.theme, m.notice, width))
}

// Init starts the result screen without background work.
func (m *animeResultsModel) Init() tea.Cmd {
	return nil
}

// Update handles resize, filtering, navigation, selection, and cancellation.
func (m *animeResultsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(list.FilterMatchesMsg); ok {
		m.filterPending = false
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.shell.Resize(msg.Width, msg.Height)
		m.resize()
		m.fitPicker()
		return m, nil

	case tea.PasteMsg:
		if m.showHelp {
			return m, nil
		}

	case tea.KeyPressMsg:
		if handleHelpKey(msg.String(), &m.showHelp) {
			return m, nil
		}
		if m.picker != nil {
			return m.updatePicker(msg)
		}
		filtering := m.results.FilterState() == list.Filtering
		switch msg.String() {
		case "?":
			if !filtering {
				m.showHelp = true
				return m, nil
			}
		case "ctrl+c":
			m.err = ErrSelectionCancelled
			return m, tea.Quit
		case "q":
			if !filtering {
				m.err = ErrSelectionCancelled
				return m, tea.Quit
			}
		case "esc":
			if m.results.FilterState() == list.Unfiltered {
				m.err = ErrSelectionBack
				return m, tea.Quit
			}
		case "ctrl+f":
			// Add the highlighted work to FAVORITES, or take it off.
			if !filtering {
				m.toggleFavorite()
				return m, nil
			}
		case "ctrl+l":
			// Put the highlighted work in one of the saved lists.
			if !filtering && m.openPicker() {
				return m, nil
			}
		case "left", "right":
			// ←→ picks the highlighted work's version (tela 3). While
			// filtering the arrows move the filter's caret instead.
			if !filtering && m.switchVersion(msg.String() == "right") {
				m.reservePlainPanel()
				return m, nil
			}
		case "enter":
			if !filtering {
				if item, ok := m.results.SelectedItem().(animeGroupItem); ok {
					m.selected = m.chosenVersion(item.pos)
					if m.selected != nil {
						return m, tea.Quit
					}
				}
			} else if m.filterPending {
				return m, nil
			}
		default:
			if !filtering && isTypeToFilterKey(msg) {
				// Tela 3: typing filters these results without "/" first.
				return m.startFilterWithKey(msg)
			}
		}
	}

	if m.picker != nil && m.picker.naming {
		return m, m.picker.forward(msg)
	}
	filterBefore := m.results.FilterValue()
	var cmd tea.Cmd
	m.results, cmd = m.results.Update(msg)
	if m.results.FilterState() == list.Filtering && filterBefore != m.results.FilterValue() {
		m.filterPending = true
	}
	m.reservePlainPanel()
	return m, cmd
}

// favoriteHint is the footer's word for ctrl+f: what it will do to the
// highlighted work.
func (m *animeResultsModel) favoriteHint() string {
	if item, ok := m.results.SelectedItem().(animeGroupItem); ok && m.isFavorite(item.group) {
		return uiText("unfavorite", "desfavoritar")
	}
	return uiText("favorite", "favoritar")
}

// favoriteEntry is the FAVORITES record of a work: it is kept by title, so
// every source's copy of it is one favorite, and remembers the version that
// was chosen.
func (m *animeResultsModel) favoriteEntry(item animeGroupItem) favorites.Entry {
	g := item.group
	source := ""
	if v := m.chosenVersion(item.pos); v != nil {
		source = displaySource(v.Source)
	}
	return favorites.Entry{
		Key:    normalizeTitleKey(g.title),
		Title:  g.title,
		Year:   g.year,
		Media:  g.media,
		Source: source,
	}
}

// isFavorite reports whether the highlighted work is in FAVORITES.
func (m *animeResultsModel) isFavorite(g *animeGroup) bool {
	return g != nil && m.favKeys[normalizeTitleKey(g.title)]
}

// toggleFavorite adds the highlighted work to FAVORITES or takes it off.
func (m *animeResultsModel) toggleFavorite() {
	item, ok := m.results.SelectedItem().(animeGroupItem)
	if !ok || item.group == nil || m.favs == nil {
		return
	}
	entry := m.favoriteEntry(item)
	on, err := m.favs.Toggle(entry)
	failure := uiText("Could not update FAVORITES", "Não foi possível atualizar os favoritos")
	if err != nil {
		// The notice takes rows above the list, so the list is resized.
		m.notice = failure + ": " + singleLine(err.Error())
		m.resize()
		return
	}
	if on {
		m.favKeys[entry.Key] = true
	} else {
		delete(m.favKeys, entry.Key)
	}
	if strings.HasPrefix(m.notice, failure) {
		m.notice = ""
		m.resize()
		return
	}
	m.reservePlainPanel()
}

// switchVersion moves the highlighted group's chosen version one step.
// It reports whether there was another version to move to.
func (m *animeResultsModel) switchVersion(next bool) bool {
	item, ok := m.results.SelectedItem().(animeGroupItem)
	if !ok || item.group == nil || len(item.group.versions) < 2 {
		return false
	}
	sel := m.versionSel[item.pos]
	if next {
		sel = (sel + 1) % len(item.group.versions)
	} else {
		sel = (sel - 1 + len(item.group.versions)) % len(item.group.versions)
	}
	m.versionSel[item.pos] = sel
	return true
}

// chosenVersion returns the highlighted group's chosen version.
func (m *animeResultsModel) chosenVersion(pos int) *models.Anime {
	if pos < 0 || pos >= len(m.groups) {
		return nil
	}
	versions := m.groups[pos].versions
	if len(versions) == 0 {
		return nil
	}
	sel := m.versionSel[pos]
	if sel < 0 || sel >= len(versions) {
		sel = 0
	}
	return versions[sel].anime
}

// startFilterWithKey opens the list filter with the typed character.
func (m *animeResultsModel) startFilterWithKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	filterBefore := m.results.FilterValue()
	cmd := feedKeyToFilter(&m.results, msg)
	if m.results.FilterState() == list.Filtering && filterBefore != m.results.FilterValue() {
		m.filterPending = true
	}
	return m, cmd
}

// View renders compact results or a wide list-and-details layout.
func (m *animeResultsModel) View() tea.View {
	width, height := m.shell.ContentSize()
	height = max(height-m.noticeHeight(width), 1)
	body := localizedListView(&m.results)
	switch {
	case m.showHelp:
		body = m.helpView(width, height)
	case m.picker != nil:
		body = m.picker.view(width, height)
	case Plain():
		// Tela 9: details as text below the list, never a paper panel.
		if m.plainPanel != "" {
			body += "\n\n" + m.plainPanel
		}
	case width >= wideResultsBreakpoint:
		listWidth := resultsListWidth(width)
		if panel := fitPanel(&m.theme, m.detailsContent(), width-listWidth, height); panel != "" {
			// A fixed-width column keeps the panel in place whatever the
			// length of the visible rows.
			column := lipgloss.NewStyle().Width(listWidth).Render(body)
			body = lipgloss.JoinHorizontal(lipgloss.Top, column, panel)
		}
	}
	if notice := renderNotice(&m.theme, m.notice, width); notice != "" {
		body = notice + "\n" + body
	}

	view := tea.NewView(m.shell.Render(body, m.hints()))
	view.AltScreen = true
	view.WindowTitle = uiText("GoAnime - Results", "GoAnime - Resultados")
	return view
}

func (m *animeResultsModel) helpView(width, height int) string {
	if m.picker != nil {
		return dialogHelp(&m.theme, uiText("Favorites", "Favoritos"), m.picker.hints())
	}
	versionKey := "←→"
	if Plain() {
		versionKey = uiText("left/right", "esq./dir.")
	}
	rows := []HelpRow{
		{Key: versionKey, Desc: uiText("choose a version", "escolher versão")},
		{Key: "ctrl+f", Desc: uiText("add to or remove from FAVORITES", "adicionar aos favoritos ou remover")},
	}
	if m.lists != nil {
		rows = append(rows, HelpRow{Key: "ctrl+l", Desc: uiText("put it in a list", "adicionar a uma lista")})
	}
	rows = append(rows, HelpRow{Key: "esc", Desc: uiText("edit the search", "editar busca")}, HelpRow{Key: "q", Desc: uiText("quit", "sair")})
	return RenderHelp(&m.theme, uiText("Results", "Resultados"), rows, nil, width, height)
}

// detailsContent is the details panel for the selected work: its year and
// type, then every version with the chosen one marked. Left/right moves the
// mark; enter opens the marked version's source (tela 3).
func (m *animeResultsModel) detailsContent() *panelContent {
	item, ok := m.results.SelectedItem().(animeGroupItem)
	if !ok || item.group == nil || len(item.group.versions) == 0 {
		return &panelContent{label: uiText("Details", "Detalhes"), gloss: "詳細", title: uiText("No result selected", "Selecione um resultado")}
	}
	group := item.group
	sel := m.versionSel[item.pos]
	if sel < 0 || sel >= len(group.versions) {
		sel = 0
	}

	choose := uiText("←→ to choose", "←→ escolhe a versão")
	if Plain() {
		choose = uiText("left/right to choose", "esq./dir. escolhem a versão")
	}
	versionsLine := fmt.Sprintf(uiText("VERSIONS  %d", "VERSÕES  %d"), len(group.versions))
	if len(group.versions) > 1 {
		versionsLine += " · " + choose
	}
	mark, gap := drawGlyph("▶ ", "> "), "  "
	lines := []string{versionsLine, ""}
	for i, v := range group.versions {
		label := displaySource(v.anime.Source)
		detail := resultLanguageLabel(v.langWord)
		if audio := singleLine(v.anime.Audio); audio != "" {
			detail += " · " + audio
		}
		prefix := gap
		if i == sel {
			prefix = mark
		}
		lines = append(lines, prefix+label+"  "+detail)
	}
	lines = append(lines, "", uiText("enter opens it on ", "Enter abre em ")+displaySource(group.versions[sel].anime.Source))
	fields := []detailField{}
	if group.year != "" {
		fields = append(fields, detailField{uiText("Year", "Ano"), group.year})
	}
	if group.media != "" {
		fields = append(fields, detailField{uiText("Type", "Tipo"), resultMediaLabel(group.media)})
	}
	title := item.Title()
	tip := ""
	if m.favs != nil {
		// Said in words, for whoever has never seen the key.
		tip = uiText("ctrl+f adds it to FAVORITES", "Ctrl+F adiciona aos favoritos")
		if m.isFavorite(group) {
			title = drawGlyph("★ ", "* ") + title
			tip = uiText("ctrl+f takes it off FAVORITES", "Ctrl+F remove dos favoritos")
		}
	}
	if m.lists != nil {
		tip = strings.TrimPrefix(tip+uiText(" · ctrl+l puts it in a list", " · Ctrl+L adiciona a uma lista"), " · ")
	}
	return &panelContent{
		label:  uiText("Details", "Detalhes"),
		gloss:  "詳細",
		title:  title,
		fields: fields,
		lines:  lines,
		tip:    tip,
	}
}

func (m *animeResultsModel) hints() []Hint {
	if m.showHelp {
		return closeHelpHints()
	}
	if m.picker != nil {
		return append(m.picker.hints(), helpHint())
	}
	version := "←→"
	if Plain() {
		version = "<->"
	}
	move := "↑↓"
	if Plain() {
		move = uiText("up/dn", "cima/baixo")
	}
	if m.results.FilterState() != list.Unfiltered {
		return []Hint{
			{Key: move, Desc: uiText("move", "mover")},
			{Key: "enter", Desc: uiText("open", "abrir"), Essential: true},
			{Key: "esc", Desc: uiText("clear filter", "limpar filtro"), Essential: true},
			helpHint(),
		}
	}
	hints := []Hint{
		{Key: "enter", Desc: uiText("open", "abrir"), Essential: true},
		{Key: version, Desc: uiText("version", "versão")},
		{Key: "ctrl+f", Desc: m.favoriteHint()},
		{Key: move, Desc: uiText("move", "mover")},
		{Key: "esc", Desc: uiText("edit search", "editar busca"), Essential: true},
		helpHint(),
		{Key: "q", Desc: uiText("quit", "sair")},
	}
	if m.lists != nil {
		hints = slices.Insert(hints, 3, Hint{Key: "ctrl+l", Desc: uiText("lists", "listas")})
	}
	return hints
}

// ResultsView is where the user was on a result screen: the title they opened
// and the filter in use. It names the title by its address, so it also finds it
// in a list that has changed since.
type ResultsView struct {
	Filter      string
	Source, URL string
}

// restore puts the filter back and highlights the title that was opened, with
// the version of it that was chosen. A title no longer listed leaves the
// highlight on the first row.
func (m *animeResultsModel) restore(view ResultsView) {
	if view.Filter != "" {
		m.results.SetFilterText(view.Filter)
	}
	for row, it := range m.results.VisibleItems() {
		item, ok := it.(animeGroupItem)
		if !ok {
			continue
		}
		for i, v := range item.group.versions {
			if v.anime.URL == view.URL && v.anime.Source == view.Source {
				m.versionSel[item.pos] = i
				m.results.Select(row)
				m.reservePlainPanel()
				return
			}
		}
	}
}

// view is what restore needs to bring the screen back as it is.
func (m *animeResultsModel) view() ResultsView {
	v := ResultsView{Source: m.selected.Source, URL: m.selected.URL}
	if m.results.FilterState() == list.FilterApplied {
		v.Filter = m.results.FilterValue()
	}
	return v
}

type animeResultsRunner func(tea.Model) (tea.Model, error)

// SelectAnime opens the result screen and returns the chosen anime.
func SelectAnime(animes []*models.Anime) (*models.Anime, error) {
	return SelectAnimeWithQuery(animes, "")
}

// SelectAnimeWithQuery is SelectAnime with the search query, shown quoted at
// the right of the header (tela 3).
func SelectAnimeWithQuery(animes []*models.Anime, query string) (*models.Anime, error) {
	return SelectAnimeInView(animes, query, &ResultsView{})
}

// SelectAnimeInView is SelectAnimeWithQuery opened at view, which is updated
// when a title is chosen.
func SelectAnimeInView(animes []*models.Anime, query string, view *ResultsView) (*models.Anime, error) {
	if len(groupAnimeResults(animes)) == 0 {
		return nil, ErrNoAnimeResults
	}
	if !HasTerminal() {
		return nil, fmt.Errorf("no terminal: stdin is not a TTY")
	}
	return selectAnimeInViewRunner(animes, query, view, func(model tea.Model) (tea.Model, error) {
		var final tea.Model
		err := RunClean(func() error {
			var runErr error
			final, runErr = runAnimated(model)
			return runErr
		})
		return final, err
	})
}

// selectAnimeWithRunner isolates terminal execution for deterministic tests.
func selectAnimeWithRunner(animes []*models.Anime, run animeResultsRunner) (*models.Anime, error) {
	return selectAnimeWithQueryRunner(animes, "", run)
}

// selectAnimeWithQueryRunner is selectAnimeWithRunner with the search query.
func selectAnimeWithQueryRunner(animes []*models.Anime, query string, run animeResultsRunner) (*models.Anime, error) {
	return selectAnimeInViewRunner(animes, query, &ResultsView{}, run)
}

// selectAnimeInViewRunner is selectAnimeWithQueryRunner opened at view.
func selectAnimeInViewRunner(animes []*models.Anime, query string, view *ResultsView, run animeResultsRunner) (*models.Anime, error) {
	if len(groupAnimeResults(animes)) == 0 {
		return nil, ErrNoAnimeResults
	}
	if run == nil {
		return nil, fmt.Errorf("anime result runner not configured")
	}

	screen := newAnimeResultsModelWithQuery(animes, query)
	if *view != (ResultsView{}) {
		screen.restore(*view)
	}
	final, err := run(screen)
	if err != nil {
		return nil, fmt.Errorf("run anime result screen: %w", err)
	}
	model, ok := final.(*animeResultsModel)
	if !ok || model == nil {
		return nil, fmt.Errorf("unexpected anime result model %T", final)
	}
	if model.err != nil {
		return nil, model.err
	}
	if model.selected == nil {
		return nil, ErrSelectionCancelled
	}
	*view = model.view()
	return model.selected, nil
}

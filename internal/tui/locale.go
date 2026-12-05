package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

type interfaceLanguage uint32

const (
	languageUnset interfaceLanguage = iota
	languageEnglish
	languagePortuguese
)

var selectedLanguage atomic.Uint32

func parseInterfaceLanguage(value string) interfaceLanguage {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "pt", "pt-br", "pt_br":
		return languagePortuguese
	case "en", "en-us", "en_us":
		return languageEnglish
	default:
		return languageUnset
	}
}

func currentLanguage() interfaceLanguage {
	if lang := interfaceLanguage(selectedLanguage.Load()); lang != languageUnset {
		return lang
	}
	if parseInterfaceLanguage(os.Getenv("GOANIME_LANG")) == languagePortuguese {
		return languagePortuguese
	}
	return languageEnglish
}

// uiText selects interface copy independently of source, audio and subtitle preferences.
func uiText(english, portuguese string) string {
	if currentLanguage() == languagePortuguese {
		return portuguese
	}
	return english
}

// LoadInterfaceLanguage restores the saved interface preference at startup.
// A supported GOANIME_LANG value takes precedence for that launch.
func LoadInterfaceLanguage() {
	if parseInterfaceLanguage(os.Getenv("GOANIME_LANG")) != languageUnset {
		return
	}
	path, err := interfaceLanguagePath()
	if err != nil {
		return
	}
	selectedLanguage.Store(uint32(readInterfaceLanguage(path)))
}

func readInterfaceLanguage(path string) interfaceLanguage {
	data, err := os.ReadFile(path) // #nosec G304 -- this path is the user's config file
	if err != nil {
		return languageUnset
	}
	return parseInterfaceLanguage(string(data))
}

func interfaceLanguagePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "goanime", "tui-language"), nil
}

func saveInterfaceLanguage(lang interfaceLanguage) error {
	path, err := interfaceLanguagePath()
	if err != nil {
		return err
	}
	return writeInterfaceLanguage(path, lang)
}

func writeInterfaceLanguage(path string, lang interfaceLanguage) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".tui-language-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	tag := "en"
	if lang == languagePortuguese {
		tag = "pt-BR"
	}
	_, writeErr := file.WriteString(tag + "\n")
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func scopeLabel(name string) string {
	switch name {
	case "ALL":
		return uiText(name, "TODAS")
	case "ENGLISH":
		return uiText(name, "INGLÊS")
	case "MOVIES/TV":
		return uiText(name, "FILMES/TV")
	case "FAVORITES":
		return uiText(name, "FAVORITOS")
	default:
		return name
	}
}

// UIText selects localized copy produced by callers for an interactive screen.
func UIText(english, portuguese string) string {
	return uiText(english, portuguese)
}

// SourceReasonText renders the search providers' status vocabulary at the UI boundary.
func SourceReasonText(reason string) string {
	if currentLanguage() != languagePortuguese {
		return reason
	}
	if prefix, extra, ok := strings.Cut(reason, "; "); ok && (prefix == "turned off by you" || prefix == "off by default") {
		return SourceReasonText(prefix) + "; " + SourceReasonText(extra)
	}
	value := strings.TrimPrefix(reason, "is ")
	if suffix, ok := strings.CutPrefix(value, "temporarily unavailable (HTTP "); ok {
		return "temporariamente indisponível (HTTP " + suffix
	}
	switch value {
	case "disabled", "turned off":
		return "desativada"
	case "off by default":
		return "desativada por padrão"
	case "cooling down":
		return "aguardando para tentar novamente"
	case "locked by GOANIME_DISABLED_SOURCES":
		return "bloqueada por GOANIME_DISABLED_SOURCES"
	case "kept on by GOANIME_ENABLED_SOURCES":
		return "ativada por GOANIME_ENABLED_SOURCES"
	case "turned off by you":
		return "desativada por você"
	case "needs cfsolve to pass Cloudflare (docs/CFSOLVE.md)":
		return "requer cfsolve para verificar o acesso pelo Cloudflare (docs/CFSOLVE.md)"
	case "temporarily unavailable":
		return "temporariamente indisponível"
	case "refusing this network — retrying keeps it blocked; wait ~15 min or switch network":
		return "recusou esta rede. Aguarde cerca de 15 min ou troque de rede antes de tentar novamente"
	case "blocked the request (captcha/challenge)":
		return "bloqueou a solicitação com uma verificação de acesso"
	case "answered, but GoAnime could not read it":
		return "respondeu, mas o GoAnime não conseguiu ler a resposta"
	case "failed":
		return "falhou"
	default:
		return reason
	}
}

// TrackLanguageLabel displays familiar track names in the interface language.
// Custom track titles and language codes are passed through to the player.
func TrackLanguageLabel(label string) string {
	if currentLanguage() != languagePortuguese {
		return label
	}
	switch strings.ToLower(label) {
	case "english":
		return "Inglês"
	case "portuguese":
		return "Português"
	case "portuguese (brazil)", "brazilian portuguese":
		return "Português (Brasil)"
	case "japanese":
		return "Japonês"
	case "spanish":
		return "Espanhol"
	case "french":
		return "Francês"
	case "german":
		return "Alemão"
	case "italian":
		return "Italiano"
	case "korean":
		return "Coreano"
	case "chinese":
		return "Chinês"
	default:
		return label
	}
}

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

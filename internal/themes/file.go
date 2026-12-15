package themes

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/alvarorichard/Goanime/v2/internal/util/jsonx"
)

// FileVersion is the theme file format. A newer file than this is not read.
const FileVersion = 1

// MaxNameLength is the longest theme name.
const MaxNameLength = 32

// reserved are names a theme cannot take: they mean something else in
// GOANIME_THEME and --theme.
var reserved = map[string]bool{"auto": true, "light": true, "dark": true, "default": true, "none": true}

// fileDoc is the JSON a theme file holds.
type fileDoc struct {
	Version     int               `json:"version"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Base        string            `json:"base"`
	Variant     string            `json:"variant"`
	Colors      map[string]string `json:"colors"`
}

// CanonicalName lowercases and trims a theme name for lookups.
func CanonicalName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// ValidateName checks a theme name: 1 to 32 lower-case letters, digits, "-" or
// "_", starting with a letter or digit, and not one of the reserved words.
func ValidateName(name string) error {
	if name == "" {
		return errors.New("a theme needs a name")
	}
	if len(name) > MaxNameLength {
		return fmt.Errorf("theme name %q is longer than %d characters", name, MaxNameLength)
	}
	for i, r := range name {
		letter := r >= 'a' && r <= 'z'
		digit := r >= '0' && r <= '9'
		if letter || digit || (i > 0 && (r == '-' || r == '_')) {
			continue
		}
		return fmt.Errorf("theme name %q: use lower-case letters, digits, - and _, starting with a letter or digit", name)
	}
	if reserved[name] {
		return fmt.Errorf("theme name %q is reserved", name)
	}
	return nil
}

// ParseFile reads a theme file. stem is the file name without ".json", used
// when the file does not name itself. Every problem found is reported at once,
// so the user fixes the file in one pass. The theme is not given a Path; the
// caller knows where it came from.
func ParseFile(data []byte, stem string) (Def, error) {
	var doc fileDoc
	if err := jsonx.Unmarshal(data, &doc); err != nil {
		return Def{}, fmt.Errorf("not valid JSON: %w", err)
	}
	if doc.Version > FileVersion {
		return Def{}, fmt.Errorf("file is version %d, this GoAnime reads up to %d", doc.Version, FileVersion)
	}

	var errs []error
	name := CanonicalName(doc.Name)
	if name == "" {
		name = CanonicalName(stem)
	}
	if err := ValidateName(name); err != nil {
		errs = append(errs, err)
	} else if IsBuiltin(name) {
		errs = append(errs, fmt.Errorf("theme name %q is taken by a built-in theme", name))
	}

	variant := strings.ToLower(strings.TrimSpace(doc.Variant))
	if variant != "" && variant != "dark" && variant != "light" {
		errs = append(errs, fmt.Errorf(`variant %q: use "dark" or "light"`, doc.Variant))
		variant = ""
	}

	var pal Palette
	decor := ""
	isDark := variant != "light"
	if base := CanonicalName(doc.Base); base != "" {
		def, ok := builtinByName(base)
		decor = def.Decor
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("base %q is not a built-in theme (try: %s)", doc.Base, strings.Join(BuiltinNames(), ", ")))
		case def.Adaptive() || variant == "":
			pal, isDark = def.Palette(isDark)
		default:
			var baseDark bool
			pal, baseDark = def.Palette(isDark)
			if baseDark != isDark {
				errs = append(errs, fmt.Errorf("base %q only has a %s palette, not %s", base, variantName(baseDark), variantName(isDark)))
			}
		}
	}

	keys := make([]string, 0, len(doc.Colors))
	for k := range doc.Colors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, ok := FieldByKey(key); !ok {
			errs = append(errs, fmt.Errorf("unknown color %q (valid: %s)", key, strings.Join(FieldKeys(), ", ")))
			continue
		}
		n, err := NormalizeHex(doc.Colors[key])
		if err != nil {
			errs = append(errs, fmt.Errorf("color %s: %w", key, err))
			continue
		}
		pal.Set(key, n)
	}

	if len(errs) == 0 {
		for _, p := range pal.Problems() {
			errs = append(errs, errors.New(p))
		}
	}
	if len(errs) > 0 {
		return Def{}, errors.Join(errs...)
	}

	def := Def{Name: name, Description: strings.TrimSpace(doc.Description), Custom: true, Decor: decor, Warnings: pal.Warnings()}
	if isDark {
		def.Dark = &pal
	} else {
		def.Light = &pal
	}
	return def, nil
}

func variantName(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

// FieldKeys lists every color key a theme file may set.
func FieldKeys() []string {
	keys := make([]string, len(Fields))
	for i, f := range Fields {
		keys[i] = f.Key
	}
	return keys
}

// BuiltinNames lists the built-in theme names.
func BuiltinNames() []string {
	var names []string
	for _, d := range Builtin() {
		names = append(names, d.Name)
	}
	return names
}

func builtinByName(name string) (Def, bool) {
	for _, d := range Builtin() {
		if d.Name == name {
			return d, true
		}
	}
	return Def{}, false
}

// NewFile writes the text of a theme file: every color of p, so the user edits
// values instead of looking up keys. base, when set, names the built-in theme
// the file was started from. The output is valid input for ParseFile.
func NewFile(name, description, base string, dark bool, p *Palette) []byte {
	r := p.Resolved()
	var b strings.Builder
	b.WriteString("{\n")
	fmt.Fprintf(&b, "  \"version\": %d,\n", FileVersion)
	fmt.Fprintf(&b, "  \"name\": %s,\n", quote(name))
	fmt.Fprintf(&b, "  \"description\": %s,\n", quote(description))
	if base != "" {
		fmt.Fprintf(&b, "  \"base\": %s,\n", quote(base))
	}
	fmt.Fprintf(&b, "  \"variant\": %s,\n", quote(variantName(dark)))
	b.WriteString("  \"colors\": {\n")
	for i, f := range Fields {
		v, _ := r.Get(f.Key)
		sep := ","
		if i == len(Fields)-1 {
			sep = ""
		}
		fmt.Fprintf(&b, "    %s: %s%s\n", quote(f.Key), quote(v), sep)
	}
	b.WriteString("  }\n}\n")
	return []byte(b.String())
}

// quote is s as a JSON string.
func quote(s string) string {
	out, err := jsonx.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(out)
}

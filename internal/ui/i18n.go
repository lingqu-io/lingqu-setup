package ui

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed locales/*.json
var localeFiles embed.FS

var languages = []string{"zh", "en", "ru"}

var texts = func() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, lang := range languages {
		data, err := localeFiles.ReadFile("locales/" + lang + ".json")
		if err != nil {
			panic(err)
		}
		table := map[string]string{}
		if err := json.Unmarshal(data, &table); err != nil {
			panic(err)
		}
		out[lang] = table
	}
	return out
}()

// translate looks a text up and fills its {name} places from name/value pairs.
func translate(lang, key string, args ...any) string {
	text := texts[lang][key]
	for i := 0; i+1 < len(args); i += 2 {
		text = strings.ReplaceAll(text, "{"+args[i].(string)+"}", fmt.Sprint(args[i+1]))
	}
	return text
}

// MatchLanguage picks the interface language for a system locale.
func MatchLanguage(locale string) string {
	for _, lang := range languages {
		if strings.HasPrefix(strings.ToLower(locale), lang) {
			return lang
		}
	}
	return "en"
}

// Text returns one fixed text.
func Text(lang, key string) string { return translate(lang, key) }

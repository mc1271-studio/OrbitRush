package main

import (
	_ "embed"
	"strings"
)

//go:embed assets/strings.tsv
var dictionary string
var languages = []string{"简体中文", "繁體中文", "English", "日本語", "한국어"}
var labels = func() map[string][]string {
	table := make(map[string][]string)
	for _, line := range strings.Split(dictionary, "\n") {
		v := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(v) == 6 {
			table[v[0]] = v[1:]
		}
	}
	return table
}()

func tr(lang int, k string) string {
	s := labels[k]
	if lang >= 0 && lang < len(s) && s[lang] != "" {
		return s[lang]
	}
	if len(s) > 0 {
		return s[0]
	}
	return k
}
func (p Profile) t(k string) string { return tr(p.Lang, k) }

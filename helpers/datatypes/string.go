package datatypes

import (
	"html"
	"regexp"
	"strings"
	"unicode"
)

var html_regexp = regexp.MustCompile(`<[^>]+>`)

func DeleteTags(s string) string {
	s = html_regexp.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return NormalizeWhitespace(s)
}

func NormalizeString(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "<div>", "")
	s = strings.ReplaceAll(s, "</div>", "")
	return s
}

func SliceJoin[T any](slice []T, join string, f func(T) string) string {
	var result []string
	for _, item := range slice {
		ap := f(item)
		if ap != "" {
			result = append(result, ap)
		}
	}
	return strings.Join(result, join)
}

func RemovePunctuation(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) {
			return -1
		}
		return r
	}, s)
}

func NormalizeWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

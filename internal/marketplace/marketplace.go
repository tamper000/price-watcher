package marketplace

import (
	"errors"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	metaPattern = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	attrPattern = regexp.MustCompile(`(?is)([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*["']([^"']*)["']`)
)

// ParseProduct validates a marketplace URL and returns its product key and normalized URL.
// An empty key with a normalized URL means a short Ozon link that must be expanded first.
func ParseProduct(rawURL string) (key, normalized string, err error) {
	parts, err := url.Parse(rawURL)
	if err != nil {
		return "", "", errors.New("Нужна HTTPS-ссылка на товар.")
	}
	if parts.Scheme != "https" {
		return "", "", errors.New("Нужна HTTPS-ссылка на товар.")
	}
	host := strings.ToLower(parts.Hostname())
	if host == "ozon.ru" || host == "www.ozon.ru" {
		if key, ok := parseOzon(parts.Path); ok {
			return key, "https://www.ozon.ru" + parts.Path, nil
		}
		if isOzonShort(parts.Path) {
			return "", "https://" + host + parts.Path, nil
		}
	}
	if host == "wildberries.ru" || host == "www.wildberries.ru" {
		if key, ok := parseWildberries(parts.Path); ok {
			return key, "https://www.wildberries.ru" + parts.Path, nil
		}
	}
	return "", "", errors.New("Нужна ссылка на карточку Ozon или Wildberries.")
}

// Marketplace returns the marketplace name stored for a product key.
func Marketplace(key string) string {
	if strings.HasPrefix(key, "ozon:") {
		return "ozon"
	}
	if strings.HasPrefix(key, "wb:") {
		return "wb"
	}
	return ""
}

// OrdinaryPrice extracts the regular price (without marketplace card discounts).
func OrdinaryPrice(key, pageHTML string) *int64 {
	if strings.HasPrefix(key, "ozon:") {
		return ozonPrice(pageHTML)
	}
	return wbPrice(pageHTML)
}

// Measure turns a fetched page into a price and status for one product.
func Measure(key string, status int, finalURL, pageHTML, fetchErr string) (*int64, string) {
	if fetchErr != "" {
		return nil, fetchErr
	}
	if status != 200 {
		label := "?"
		if status != 0 {
			label = strconv.Itoa(status)
		}
		return nil, "HTTP " + label
	}
	actual, _, err := ParseProduct(finalURL)
	if err != nil {
		actual = ""
	}
	if actual != key {
		return nil, "Открылась другая страница"
	}
	if price := OrdinaryPrice(key, pageHTML); price != nil {
		return price, "auto"
	}
	return nil, "Обычная цена не распознана"
}

// ProductName extracts the product title from marketplace HTML.
func ProductName(key, pageHTML string) string {
	if strings.HasPrefix(key, "ozon:") {
		return ozonName(pageHTML)
	}
	return wbName(pageHTML)
}

// ImageURL extracts og:image from marketplace HTML.
func ImageURL(_, pageHTML string) string {
	value := metaContent(pageHTML, "og:image")
	return strings.TrimSpace(html.UnescapeString(value))
}

func metaContent(pageHTML, property string) string {
	for _, tag := range metaPattern.FindAllString(pageHTML, -1) {
		attrs := map[string]string{}
		for _, match := range attrPattern.FindAllStringSubmatch(tag, -1) {
			attrs[strings.ToLower(match[1])] = match[2]
		}
		if attrs["property"] == property || attrs["name"] == property {
			return attrs["content"]
		}
	}
	return ""
}

func stripTags(s string) string {
	return regexp.MustCompile(`(?s)<[^>]+>`).ReplaceAllString(s, "")
}

func collapseSpaces(s string) string {
	return regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
}

package marketplace

import (
	"html"
	"regexp"
	"strings"
)

var (
	wbProductPattern = regexp.MustCompile(`^/catalog/([0-9]+)/detail\.aspx$`)
	wbFinalPattern   = regexp.MustCompile(`data-testid="product-price-final"[^>]*>\s*([^<]+?)\s*<`)
	wbPricePattern   = regexp.MustCompile(`productLinePriceNow[^"]*"[^>]*>\s*<span>\s*([^<]+?)\s*</span>`)
	wbNamePattern    = regexp.MustCompile(`(?is)<h2[^>]*productTitle[^>]*>(.*?)</h2>`)
	htmlTitlePattern = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

func parseWildberries(path string) (string, bool) {
	match := wbProductPattern.FindStringSubmatch(path)
	if match == nil {
		return "", false
	}
	return "wb:" + match[1], true
}

func wbPrice(pageHTML string) *int64 {
	for _, pattern := range []*regexp.Regexp{wbFinalPattern, wbPricePattern} {
		match := pattern.FindStringSubmatch(pageHTML)
		if match == nil {
			continue
		}
		text := strings.TrimSpace(strings.ReplaceAll(html.UnescapeString(stripTags(match[1])), "₽", ""))
		if cents, err := Kopecks(text); err == nil {
			return &cents
		}
	}
	return nil
}

func wbName(pageHTML string) string {
	name := strings.TrimSpace(html.UnescapeString(metaContent(pageHTML, "og:title")))
	if name != "" && !strings.Contains(name, "широкий ассортимент товаров") {
		return name
	}
	if h2 := wbNamePattern.FindStringSubmatch(pageHTML); h2 != nil {
		name = strings.TrimSpace(html.UnescapeString(collapseSpaces(stripTags(h2[1]))))
		if name != "" {
			return name
		}
	}
	title := htmlTitlePattern.FindStringSubmatch(pageHTML)
	name = ""
	if title != nil {
		name = strings.TrimSpace(html.UnescapeString(collapseSpaces(title[1])))
	}
	name = strings.TrimSpace(strings.SplitN(name, " купить за ", 2)[0])
	return name
}

package marketplace

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

var (
	ozonProductPattern = regexp.MustCompile(`^/product/(?:[^/]+-)?([0-9]+)/?$`)
	ozonShortPattern   = regexp.MustCompile(`^/t/[A-Za-z0-9]+/?$`)
	jsonLDPattern      = regexp.MustCompile(`(?is)<script[^>]*application/ld\+json[^>]*>(.*?)</script>`)
)

func parseOzon(path string) (string, bool) {
	match := ozonProductPattern.FindStringSubmatch(path)
	if match == nil {
		return "", false
	}
	return "ozon:" + match[1], true
}

func isOzonShort(path string) bool {
	return ozonShortPattern.MatchString(path)
}

func ozonName(pageHTML string) string {
	for _, data := range jsonLDBlocks(pageHTML) {
		if data["@type"] == "Product" {
			if name, ok := data["name"].(string); ok && strings.TrimSpace(name) != "" {
				return strings.TrimSpace(name)
			}
		}
	}
	return ""
}

func ozonPrice(pageHTML string) *int64 {
	for _, data := range jsonLDBlocks(pageHTML) {
		offers, ok := data["offers"].(map[string]any)
		if !ok || offers["priceCurrency"] != "RUB" {
			continue
		}
		var raw string
		switch value := offers["price"].(type) {
		case string:
			raw = value
		case json.Number:
			raw = value.String()
		case float64:
			raw = strconv.FormatFloat(value, 'f', -1, 64)
		default:
			continue
		}
		if raw == "" {
			continue
		}
		if cents, err := Kopecks(raw); err == nil {
			return &cents
		}
	}
	return nil
}

func jsonLDBlocks(pageHTML string) []map[string]any {
	matches := jsonLDPattern.FindAllStringSubmatch(pageHTML, -1)
	blocks := make([]map[string]any, 0, len(matches))
	for _, match := range matches {
		decoder := json.NewDecoder(strings.NewReader(match[1]))
		decoder.UseNumber()
		var data any
		if decoder.Decode(&data) != nil {
			continue
		}
		if object, ok := data.(map[string]any); ok {
			blocks = append(blocks, object)
		}
	}
	return blocks
}

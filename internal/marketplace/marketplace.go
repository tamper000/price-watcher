package marketplace

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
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

const (
	FetchErrorProfile     = "Не удалось подготовить постоянный профиль Moli и cookies"
	FetchErrorUnavailable = "Команда moli недоступна"
	FetchErrorTimeout     = "Тайм-аут Moli"
	FetchErrorCancelled   = "Сбор отменён"
	FetchErrorLoad        = "Не удалось загрузить страницу через Moli"
)

const (
	KindOK            = "ok"
	KindLoadError     = "load_error"
	KindTimeout       = "timeout"
	KindCancelled     = "cancelled"
	KindHTTPError     = "http_error"
	KindRedirect      = "redirect"
	KindBotSuspected  = "bot_suspected"
	KindPriceNotFound = "price_not_found"
)

// Diagnostic is a measured price or a safe user-facing failure description.
type Diagnostic struct {
	Price  *int64
	Status string
	Detail string
	Kind   string
}

var botSignals = []struct {
	marker string
	label  string
}{
	{"captcha", "капча"},
	{"cf-chl", "проверка браузера"},
	{"cf_chl", "проверка браузера"},
	{"challenge-platform", "проверка браузера"},
	{"checking your browser", "проверка браузера"},
	{"ddos-guard", "защита DDoS-Guard"},
	{"qrator", "защита Qrator"},
	{"подтвердите, что вы не робот", "текст проверки"},
	{"доступ ограничен", "текст проверки"},
}

// BotSignals returns labels of explicit anti-bot markers found in the page.
func BotSignals(pageHTML string) []string {
	lower := strings.ToLower(pageHTML)
	seen := map[string]bool{}
	var labels []string
	for _, signal := range botSignals {
		if strings.Contains(lower, signal.marker) && !seen[signal.label] {
			seen[signal.label] = true
			labels = append(labels, signal.label)
		}
	}
	return labels
}

func botDetail(signals []string) string {
	return "Признаки: " + strings.Join(signals, ", ") + ". Это лишь предположение, причина сбоя не установлена."
}

func safeDetail(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > 160 {
		return string(runes[:160]) + "…"
	}
	return value
}

func safeLocation(rawURL string) string {
	parts, err := url.Parse(rawURL)
	if err != nil || parts.Host == "" {
		return ""
	}
	location := parts.Host + parts.Path
	runes := []rune(location)
	if len(runes) > 100 {
		return string(runes[:100]) + "…"
	}
	return location
}

// Measure turns a fetched page into a price diagnostic for one product.
func Measure(key string, status int, finalURL, pageHTML, fetchErr string) Diagnostic {
	if fetchErr != "" {
		switch fetchErr {
		case FetchErrorCancelled:
			return Diagnostic{Status: fetchErr, Kind: KindCancelled}
		case FetchErrorTimeout:
			return Diagnostic{Status: FetchErrorTimeout, Detail: "Moli не дождался загрузки страницы за отведённое время.", Kind: KindTimeout}
		case FetchErrorUnavailable:
			return Diagnostic{Status: "Moli недоступен", Detail: "Команда moli не найдена в PATH.", Kind: KindLoadError}
		case FetchErrorProfile:
			return Diagnostic{Status: "Ошибка профиля Moli", Detail: FetchErrorProfile + ".", Kind: KindLoadError}
		default:
			return Diagnostic{Status: "Ошибка загрузки страницы", Detail: safeDetail(fetchErr), Kind: KindLoadError}
		}
	}
	if status != 200 {
		label := "Нет HTTP-ответа"
		if status > 0 {
			label = fmt.Sprintf("HTTP %d", status)
		}
		if signals := BotSignals(pageHTML); len(signals) > 0 {
			return Diagnostic{Status: label + " — возможна проверка сайта", Detail: botDetail(signals), Kind: KindHTTPError}
		}
		return Diagnostic{Status: label, Kind: KindHTTPError}
	}
	actual, _, err := ParseProduct(finalURL)
	if err != nil {
		actual = ""
	}
	if actual != key {
		detail := "Конечный адрес не совпал с карточкой товара."
		if actual != "" {
			detail = "Открылась карточка другого товара: " + actual + "."
		} else if location := safeLocation(finalURL); location != "" {
			detail = "Открылась другая страница: " + location + "."
		}
		return Diagnostic{Status: "Открылась другая страница", Detail: detail, Kind: KindRedirect}
	}
	if price := OrdinaryPrice(key, pageHTML); price != nil {
		return Diagnostic{Price: price, Status: "auto", Kind: KindOK}
	}
	if signals := BotSignals(pageHTML); len(signals) > 0 {
		return Diagnostic{
			Status: "Возможна проверка сайта",
			Detail: "Страница загружена (HTTP 200), цена не распознана. " + botDetail(signals),
			Kind:   KindBotSuspected,
		}
	}
	return Diagnostic{
		Status: "Обычная цена не распознана",
		Detail: "Страница загружена (HTTP 200), но цена в известной разметке не найдена.",
		Kind:   KindPriceNotFound,
	}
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

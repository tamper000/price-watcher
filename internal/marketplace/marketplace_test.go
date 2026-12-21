package marketplace

import (
	"strings"
	"testing"
)

func TestParseProduct(t *testing.T) {
	tests := []struct {
		url        string
		key        string
		normalized string
		wantErr    bool
	}{
		{"https://www.ozon.ru/product/kreatin-1724849768/", "ozon:1724849768", "https://www.ozon.ru/product/kreatin-1724849768/", false},
		{"https://ozon.ru/product/1724849768", "ozon:1724849768", "https://www.ozon.ru/product/1724849768", false},
		{"https://ozon.ru/t/GIghWeb", "", "https://ozon.ru/t/GIghWeb", false},
		{"https://www.wildberries.ru/catalog/481598064/detail.aspx", "wb:481598064", "https://www.wildberries.ru/catalog/481598064/detail.aspx", false},
		{"http://www.ozon.ru/product/1724849768/", "", "", true},
		{"https://example.com/product/1724849768/", "", "", true},
		{"https://www.ozon.ru/category/shoes/", "", "", true},
		{"https://www.wildberries.ru/catalog/481598064/detail.aspx?targetUrl=xxx", "wb:481598064", "https://www.wildberries.ru/catalog/481598064/detail.aspx", false},
	}
	for _, test := range tests {
		key, normalized, err := ParseProduct(test.url)
		if test.wantErr {
			if err == nil {
				t.Errorf("%s: expected error, got key=%q url=%q", test.url, key, normalized)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error: %v", test.url, err)
			continue
		}
		if key != test.key || normalized != test.normalized {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", test.url, key, normalized, test.key, test.normalized)
		}
	}
}

func TestKopecks(t *testing.T) {
	valid := map[string]int64{
		"600":           60000,
		"599,90":        59990,
		"599.9":         59990,
		"1 299,50":      129950,
		"1\u00a0299,00": 129900,
		"1\u202f299":    129900,
		"9999999999,99": 999999999999,
	}
	for input, want := range valid {
		got, err := Kopecks(input)
		if err != nil || got != want {
			t.Errorf("Kopecks(%q) = %d, %v; want %d", input, got, err, want)
		}
	}
	invalid := []string{"0", "0,00", "-1", "12,345", "abc", "10000000000", "1 29", ""}
	for _, input := range invalid {
		if got, err := Kopecks(input); err == nil {
			t.Errorf("Kopecks(%q) expected error, got %d", input, got)
		}
	}
}

func TestOzonJSONLDAndMeta(t *testing.T) {
	html := `<html><head>
	<meta property="og:image" content="https://cdn.ozon.ru/img.jpg?a=1&amp;b=2">
	<script type="application/ld+json">{"@type":"Product","name":"Креатин","offers":{"price":"1 234,50","priceCurrency":"RUB"}}</script>
	<script type="application/ld+json">{"@type":"Product","name":"Другой","offers":{"price":999,"priceCurrency":"USD"}}</script>
	</head></html>`
	key := "ozon:1"
	price := OrdinaryPrice(key, html)
	if price == nil || *price != 123450 {
		t.Fatalf("price = %v, want 123450", price)
	}
	if name := ProductName(key, html); name != "Креатин" {
		t.Errorf("name = %q", name)
	}
	if image := ImageURL(key, html); image != "https://cdn.ozon.ru/img.jpg?a=1&b=2" {
		t.Errorf("image = %q", image)
	}
}

func TestWildberriesPricesAndName(t *testing.T) {
	newHTML := `<div data-testid="product-price-final"> 1 299 ₽ </div>`
	if price := OrdinaryPrice("wb:1", newHTML); price == nil || *price != 129900 {
		t.Fatalf("new markup price = %v", price)
	}
	oldHTML := `<span class="productLinePriceNow_x"><span>799,90 ₽</span></span>`
	if price := OrdinaryPrice("wb:1", oldHTML); price == nil || *price != 79990 {
		t.Fatalf("old markup price = %v", price)
	}
	ogHTML := `<html><head><meta property="og:title" content="Крем &amp; спрей"><meta property="og:image" content="https://wb.ru/i.png"></head></html>`
	if name := ProductName("wb:1", ogHTML); name != "Крем & спрей" {
		t.Errorf("og name = %q", name)
	}
	if image := ImageURL("wb:1", ogHTML); image != "https://wb.ru/i.png" {
		t.Errorf("image = %q", image)
	}
	fallbackHTML := `<h2 class="productTitle">  Крем   для лица  </h2>`
	if name := ProductName("wb:1", fallbackHTML); name != "Крем для лица" {
		t.Errorf("fallback name = %q", name)
	}
	titleHTML := `<title>Крем для лица купить за 500 рублей</title>`
	if name := ProductName("wb:1", titleHTML); name != "Крем для лица" {
		t.Errorf("title name = %q", name)
	}
	genericOG := `<meta property="og:title" content="Wildberries - широкий ассортимент товаров">` + fallbackHTML
	if name := ProductName("wb:1", genericOG); name != "Крем для лица" {
		t.Errorf("generic og name = %q", name)
	}
}

func TestMeasureSuccess(t *testing.T) {
	ozonHTML := `<script type="application/ld+json">{"@type":"Product","name":"X","offers":{"price":"600","priceCurrency":"RUB"}}</script>`
	final := "https://www.ozon.ru/product/x-123/"
	diagnostic := Measure("ozon:123", 200, final, ozonHTML, "")
	if diagnostic.Price == nil || *diagnostic.Price != 60000 || diagnostic.Status != "auto" || diagnostic.Kind != KindOK || diagnostic.Detail != "" {
		t.Fatalf("success diagnostic = %+v", diagnostic)
	}
}

func TestBotSignals(t *testing.T) {
	page := `<html><body>captcha Checking your browser challenge-platform captcha secret-token</body></html>`
	signals := BotSignals(page)
	if len(signals) != 2 || signals[0] != "капча" || signals[1] != "проверка браузера" {
		t.Fatalf("signals = %v", signals)
	}
	if signals := BotSignals(`<script>var bot = true</script>`); len(signals) != 0 {
		t.Fatalf("plain word bot should not be a signal: %v", signals)
	}
}

func TestMeasureFailureClassification(t *testing.T) {
	final := "https://www.ozon.ru/product/x-123/"
	ozonHTML := `<script type="application/ld+json">{"@type":"Product","name":"X","offers":{"price":"600","priceCurrency":"RUB"}}</script>`
	cases := []struct {
		name       string
		status     int
		finalURL   string
		html       string
		fetchErr   string
		wantStatus string
		wantKind   string
		wantDetail string
		notDetail  string
	}{
		{"load error", 0, "", "<html>session-secret</html>", "dial tcp 1.2.3.4:443: i/o timeout", "Ошибка загрузки страницы", KindLoadError, "dial tcp", "session-secret"},
		{"timeout", 0, "", "", FetchErrorTimeout, "Тайм-аут Moli", KindTimeout, "не дождался", ""},
		{"unavailable", 0, "", "", FetchErrorUnavailable, "Moli недоступен", KindLoadError, "PATH", ""},
		{"profile error", 0, "", "", FetchErrorProfile, "Ошибка профиля Moli", KindLoadError, "профиль", ""},
		{"cancelled", 0, "", "", FetchErrorCancelled, "Сбор отменён", KindCancelled, "", ""},
		{"http 403", 403, final, "blocked", "", "HTTP 403", KindHTTPError, "", ""},
		{"http 500", 500, final, "<html></html>", "", "HTTP 500", KindHTTPError, "", ""},
		{"http 403 bot", 403, final, `<div>captcha challenge-platform</div>`, "", "HTTP 403 — возможна проверка сайта", KindHTTPError, "Это лишь предположение", ""},
		{"no http status", 0, final, ozonHTML, "", "Нет HTTP-ответа", KindHTTPError, "", ""},
		{"other product", 200, "https://www.ozon.ru/product/other-456/", ozonHTML, "", "Открылась другая страница", KindRedirect, "ozon:456", ""},
		{"redirect with secret query", 200, "https://www.ozon.ru/category/shoes/?secret=token", "<html></html>", "", "Открылась другая страница", KindRedirect, "www.ozon.ru/category/shoes/", "secret"},
		{"price not found", 200, final, `<html><body><script>var bot = true</script>Новая вёрстка</body></html>`, "", "Обычная цена не распознана", KindPriceNotFound, "известной разметке", "защит"},
		{"bot suspicion on 200", 200, final, `<html><body>captcha-secret-token</body></html>`, "", "Возможна проверка сайта", KindBotSuspected, "Это лишь предположение", "secret-token"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			diagnostic := Measure("ozon:123", test.status, test.finalURL, test.html, test.fetchErr)
			if diagnostic.Price != nil {
				t.Fatalf("unexpected price: %d", *diagnostic.Price)
			}
			if diagnostic.Status != test.wantStatus || diagnostic.Kind != test.wantKind {
				t.Fatalf("got status=%q kind=%q; want %q %q", diagnostic.Status, diagnostic.Kind, test.wantStatus, test.wantKind)
			}
			if test.wantDetail != "" && !strings.Contains(diagnostic.Detail, test.wantDetail) {
				t.Errorf("detail %q does not contain %q", diagnostic.Detail, test.wantDetail)
			}
			if test.notDetail != "" && strings.Contains(diagnostic.Detail, test.notDetail) {
				t.Errorf("detail %q must not contain %q", diagnostic.Detail, test.notDetail)
			}
			if test.html != "" && len(test.html) > 20 && strings.Contains(diagnostic.Detail, test.html) {
				t.Errorf("detail contains raw html")
			}
		})
	}
}

func TestMeasureLoadErrorDetailIsBounded(t *testing.T) {
	detail := Measure("ozon:123", 0, "", "", strings.Repeat("x", 400)+"\nsecond line").Detail
	if len([]rune(detail)) != 161 || !strings.HasSuffix(detail, "…") {
		t.Fatalf("bounded detail = %q (len %d)", detail, len([]rune(detail)))
	}
}

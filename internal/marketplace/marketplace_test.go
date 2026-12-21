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

func TestMeasure(t *testing.T) {
	ozonHTML := `<script type="application/ld+json">{"@type":"Product","name":"X","offers":{"price":"600","priceCurrency":"RUB"}}</script>`
	final := "https://www.ozon.ru/product/x-123/"

	price, status := Measure("ozon:123", 200, final, ozonHTML, "")
	if price == nil || *price != 60000 || status != "auto" {
		t.Errorf("success: price=%v status=%q", price, status)
	}
	if _, status := Measure("ozon:123", 200, final, ozonHTML, "Тайм-аут Moli"); status != "Тайм-аут Moli" {
		t.Errorf("fetch error status = %q", status)
	}
	if _, status := Measure("ozon:123", 403, final, ozonHTML, ""); status != "HTTP 403" {
		t.Errorf("http status = %q", status)
	}
	if _, status := Measure("ozon:123", 200, "https://www.ozon.ru/product/other-456/", ozonHTML, ""); status != "Открылась другая страница" {
		t.Errorf("wrong page status = %q", status)
	}
	if _, status := Measure("ozon:123", 200, final, `<html></html>`, ""); status != "Обычная цена не распознана" {
		t.Errorf("no price status = %q", status)
	}
	if _, status := Measure("ozon:123", 0, final, ozonHTML, ""); !strings.Contains(status, "HTTP") {
		t.Errorf("zero status = %q", status)
	}
}

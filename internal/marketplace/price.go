package marketplace

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var amountPattern = regexp.MustCompile(`^[0-9]+(?:[ \x{00a0}\x{202f}][0-9]{3})*(?:[,.][0-9]{1,2})?$`)

// Kopecks parses a ruble amount like "1 299,90" into integer kopecks.
func Kopecks(amount string) (int64, error) {
	amount = strings.TrimSpace(amount)
	if !amountPattern.MatchString(amount) {
		return 0, errors.New("Укажи цену в рублях, например 600 или 599,90.")
	}
	clean := strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", ",", ".").Replace(amount)
	parts := strings.SplitN(clean, ".", 2)
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || whole > 10_000_000_000 {
		return 0, errors.New("Цена вне допустимого диапазона.")
	}
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
		for len(fraction) < 2 {
			fraction += "0"
		}
	}
	frac, _ := strconv.ParseInt(fraction, 10, 64)
	cents := whole*100 + frac
	if cents <= 0 || cents >= 1_000_000_000_000 {
		return 0, errors.New("Цена вне допустимого диапазона.")
	}
	return cents, nil
}

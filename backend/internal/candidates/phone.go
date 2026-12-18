package candidates

import (
	"errors"
	"strings"
)

// NormalizePhone turns a Kazakhstan or international number into E.164
// (+77011234567). An empty value stays empty.
func NormalizePhone(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	for _, char := range value {
		if (char < '0' || char > '9') && !strings.ContainsRune("+ ()-", char) {
			return "", errors.New("phone contains unsupported characters")
		}
	}
	digits := strings.NewReplacer(" ", "", "(", "", ")", "", "-", "").Replace(value)
	if strings.HasPrefix(digits, "8") && len(digits) == 11 && (digits[1] == '6' || digits[1] == '7') {
		digits = "+7" + digits[1:]
	} else if !strings.HasPrefix(digits, "+") && len(digits) == 10 && (digits[0] == '6' || digits[0] == '7') {
		digits = "+7" + digits
	}
	if !strings.HasPrefix(digits, "+") || len(digits) < 9 || len(digits) > 16 || digits[1] == '0' {
		return "", errors.New("phone is not E.164 compatible")
	}
	for _, char := range digits[1:] {
		if char < '0' || char > '9' {
			return "", errors.New("phone is not E.164 compatible")
		}
	}
	if strings.HasPrefix(digits, "+7") && (len(digits) != 12 || (digits[2] != '6' && digits[2] != '7')) {
		return "", errors.New("invalid Kazakhstan phone")
	}
	return digits, nil
}

package prefs

import (
	"strconv"
	"strings"
)

// ParseInteger follows OCaml preference literals: decimal (including leading
// zeroes), explicit 0o/0x/0b bases, signs, and underscores after the first digit.
func ParseInteger(value string) (int64, error) {
	digits, sign := value, ""
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		sign, digits = digits[:1], digits[1:]
	}
	base := 10
	if len(digits) >= 2 && digits[0] == '0' {
		switch digits[1] {
		case 'o', 'O':
			base = 8
		case 'x', 'X':
			base = 16
		case 'b', 'B':
			base = 2
		}
		if base != 10 {
			digits = digits[2:]
		}
	}
	if digits == "" || digits[0] == '_' {
		return 0, &strconv.NumError{Func: "ParseInteger", Num: value, Err: strconv.ErrSyntax}
	}
	return strconv.ParseInt(sign+strings.ReplaceAll(digits, "_", ""), base, 64)
}

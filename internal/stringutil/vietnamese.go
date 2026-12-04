package stringutil

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// omnichannel: Vietnamese search ignores diacritics like Zalo ("huynh" finds "Huỳnh"). SQL folds
// columns with translate(lower(col), VietnameseFrom, VietnameseTo) instead of the unaccent
// extension, which needs a superuser to install; FoldVietnamese folds the query the same way.

var viBase = map[rune]rune{}

// VietnameseFrom / VietnameseTo are the translate() arguments (lowercase letters only: lower()
// runs first, the database collation is UTF-8 aware).
var VietnameseFrom, VietnameseTo string

func init() {
	for base, letters := range map[rune]string{
		'a': "àáảãạăằắẳẵặâầấẩẫậ",
		'e': "èéẻẽẹêềếểễệ",
		'i': "ìíỉĩị",
		'o': "òóỏõọôồốổỗộơờớởỡợ",
		'u': "ùúủũụưừứửữự",
		'y': "ỳýỷỹỵ",
		'd': "đ",
	} {
		for _, r := range letters {
			viBase[r] = base
		}
	}
	var from, to strings.Builder
	for r, base := range viBase {
		from.WriteRune(r)
		to.WriteRune(base)
	}
	VietnameseFrom, VietnameseTo = from.String(), to.String()
}

// FoldVietnamese lowercases s (NFC) and strips Vietnamese diacritics.
func FoldVietnamese(s string) string {
	return strings.Map(func(r rune) rune {
		if b, ok := viBase[r]; ok {
			return b
		}
		return r
	}, strings.ToLower(norm.NFC.String(s)))
}

// LikeContains is a LIKE pattern matching text anywhere, with %, _ and \ in text taken literally.
func LikeContains(text string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text) + "%"
}

package domain

import (
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/htmltext"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"unicode"
)

// ReadingMinutes 每种原文独立估算，不将语言回退计为已翻译。
func ReadingMinutes(content jsonmap.JSON) jsonmap.JSON {
	result := jsonmap.JSON{}
	for _, locale := range constants.SupportedLocales {
		raw, _ := content[locale].(string)
		units := 0
		inWord := false
		for _, r := range htmltext.StripToPlainText(raw) {
			switch {
			case unicode.Is(unicode.Han, r):
				units++
				inWord = false
			case unicode.IsLetter(r) || unicode.IsNumber(r):
				if !inWord {
					units += 2
				}
				inWord = true
			default:
				inWord = false
			}
		}
		// 每分钟约 400 个汉字或 200 个西文单词。
		result[locale] = (units + 399) / 400
	}
	return result
}

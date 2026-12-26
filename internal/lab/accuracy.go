package lab

import (
	"strings"
	"unicode"

	"echoink/internal/core"
)

// NormalizationRule raporlara yazılan kuralın açıklamasıdır; normalize ile birlikte değişir.
const NormalizationRule = "küçük harf (Türkçede I→ı, İ→i); kesme işareti silinir; diğer noktalama ve simgeler boşluk olur; art arda boşluklar birleşir; sayılar yazıya çevrilmez"

func normalize(s, lang string) string {
	if lang == "tr" {
		s = strings.ToLowerSpecial(unicode.TurkishCase, s)
	} else {
		s = strings.ToLower(s)
	}
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\'' || r == '’' || r == '‘' || r == 'ʼ':
			return -1
		case unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			return r
		}
		return ' '
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// Accuracy referansa göre sözcük (WER) ve harf (CER) hata oranını döndürür.
// Oran 1'i aşabilir: motor referansta olmayan sözcükler eklemiş olabilir.
func Accuracy(reference, got, lang string) (wer, cer float64, err error) {
	ref, hyp := normalize(reference, lang), normalize(got, lang)
	if ref == "" {
		return 0, 0, core.Errorf(core.KindInput, "referans metin boş")
	}
	rw, rc := strings.Fields(ref), []rune(ref)
	wer = float64(distance(rw, strings.Fields(hyp))) / float64(len(rw))
	cer = float64(distance(rc, []rune(hyp))) / float64(len(rc))
	return wer, cer, nil
}

// distance Levenshtein uzaklığıdır.
func distance[T comparable](a, b []T) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		diag := row[0]
		row[0] = i + 1
		for j := range b {
			cost := diag
			if a[i] != b[j] {
				cost++
			}
			diag = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}

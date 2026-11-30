package curriculum

import (
	"fmt"
	"strconv"
	"strings"
)

var (
	numUnits = []string{
		"zéro", "un", "deux", "trois", "quatre", "cinq", "six", "sept", "huit", "neuf",
		"dix", "onze", "douze", "treize", "quatorze", "quinze", "seize",
	}
	numTens = map[int]string{20: "vingt", 30: "trente", 40: "quarante", 50: "cinquante", 60: "soixante"}
)

// NumberWords spells n (below a thousand billion) the way the voice must say it: "soixante et
// onze", "quatre-vingts", "deux cent un". The digits stay on screen; the words
// only make the clip's text (and so its file name) unambiguous for the TTS.
func NumberWords(n int) string {
	switch {
	case n < 0:
		return "moins " + NumberWords(-n)
	case n <= 16:
		return numUnits[n]
	case n < 20:
		return "dix-" + numUnits[n-10]
	case n < 70:
		ten, unit := n/10*10, n%10
		switch unit {
		case 0:
			return numTens[ten]
		case 1:
			return numTens[ten] + " et un"
		}
		return numTens[ten] + "-" + numUnits[unit]
	case n < 80: // soixante-dix … soixante-dix-neuf
		if n == 71 {
			return "soixante et onze"
		}
		return "soixante-" + NumberWords(n-60)
	case n < 100: // quatre-vingts … quatre-vingt-dix-neuf
		if n == 80 {
			return "quatre-vingts"
		}
		return "quatre-vingt-" + NumberWords(n-80)
	case n < 1000:
		h, rest := n/100, n%100
		head := "cent"
		if h > 1 {
			head = numUnits[h] + " cent"
			if rest == 0 {
				head += "s"
			}
		}
		if rest == 0 {
			return head
		}
		return head + " " + NumberWords(rest)
	case n < 1000000:
		t, rest := n/1000, n%1000
		head := "mille"
		if t > 1 {
			// "cents" and "quatre-vingts" lose their s before mille.
			head = NumberWords(t)
			if strings.HasSuffix(head, "cents") || strings.HasSuffix(head, "quatre-vingts") {
				head = strings.TrimSuffix(head, "s")
			}
			head += " mille"
		}
		if rest == 0 {
			return head
		}
		return head + " " + NumberWords(rest)
	default:
		unit, size := "million", 1000000
		if n >= 1000000000 {
			unit, size = "milliard", 1000000000
		}
		t, rest := n/size, n%size
		head := NumberWords(t) + " " + unit
		if t > 1 {
			head += "s"
		}
		if rest == 0 {
			return head
		}
		return head + " " + NumberWords(rest)
	}
}

// Digits writes n as the child sees it: a thin space every three digits from
// 1 000 on ("2 345"), the French way.
func Digits(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Decimal writes thousandths as the child sees a decimal number: 2500 →
// "2,5", 345 → "0,345", 3000 → "3" — the French comma, no trailing zero.
func Decimal(milli int) string {
	whole, frac := milli/1000, milli%1000
	if frac == 0 {
		return Digits(whole)
	}
	return Digits(whole) + "," + strings.TrimRight(fmt.Sprintf("%03d", frac), "0")
}

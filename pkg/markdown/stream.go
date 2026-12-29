package markdown

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// complete returns an unfinished source in the form that its end most likely gets.
func complete(source string, inCode bool) string {
	source = trimPartialRune(source)
	from := strings.LastIndexByte(source, '\n') + 1
	last := strings.TrimSpace(source[from:])
	if inCode {
		if last != "" && (strings.Trim(last, "`") == "" || strings.Trim(last, "~") == "") {
			return source[:from]
		}
		return source
	}
	if last != "" && (strings.Trim(last, "-=*_#>+|:~` \t") == "" || isNumber(last)) {
		return source[:from]
	}
	at := strings.LastIndex(source, "\n\n") + 1
	for i := at; i < len(source); { // blocks also start without an empty line
		end := i + strings.IndexByte(source[i:], '\n')
		if end < i {
			end = len(source)
		}
		if line := strings.TrimLeft(source[i:end], " \t"); line == "" || strings.ContainsRune("#>|*+-", rune(line[0])) && !strings.HasPrefix(line, "**") ||
			isNumber(strings.SplitN(line, " ", 2)[0]) {
			at = i
		}
		i = end + 1
	}
	return source[:at] + closeInline(source[at:])
}

func trimPartialRune(s string) string {
	for i := len(s) - 1; i >= 0 && i >= len(s)-utf8.UTFMax; i-- {
		if utf8.RuneStart(s[i]) {
			if !utf8.FullRuneInString(s[i:]) {
				return s[:i]
			}
			break
		}
	}
	return s
}

// isNumber reports whether a word is the marker of a numbered list, or its start.
func isNumber(word string) bool {
	digits := strings.TrimRight(word, ".)")
	return digits != "" && len(word)-len(digits) <= 1 && strings.Trim(digits, "0123456789") == ""
}

const maxOpen = 16

// closeInline ends the styles and links that are open at the end of a paragraph.
func closeInline(s string) string {
	const blank = " \t\n"
	s = strings.TrimRight(s, blank)
	if s != "" && strings.IndexByte("*_~`", s[len(s)-1]) >= 0 { // what it closes is closed below
		s = strings.TrimRight(strings.TrimRight(s, s[len(s)-1:]), blank+"\\")
	}
	space := func(i int) bool { return i < 0 || i >= len(s) || strings.IndexByte(blank, s[i]) >= 0 }
	letter := func(i int) bool {
		return i >= 0 && i < len(s) && (s[i] >= utf8.RuneSelf || s[i] >= '0' && s[i] <= '9' || s[i]|0x20 >= 'a' && s[i]|0x20 <= 'z')
	}
	var open []string  // signs
	var brackets []int // the places of [ without ]
	code := ""
scan:
	for i := 0; i < len(s); {
		n := 1
		switch c := s[i]; c {
		case '\\':
			n = 2
		case '`':
			n = run(s, i)
			end := closingRun(s, i+n, n)
			if end < 0 {
				code = s[i : i+n]
				break scan
			}
			n = end - i
		case '*', '_', '~':
			n = run(s, i)
			opens, closes := !space(i+n), !space(i-1)
			if c == '_' {
				opens, closes = opens && !letter(i-1), closes && !letter(i+n)
			}
			left := n
			for closes && left > 0 && len(open) > 0 && open[len(open)-1][0] == c {
				last := &open[len(open)-1]
				took := min(left, len(*last))
				left -= took
				if *last = (*last)[took:]; *last == "" {
					open = open[:len(open)-1]
				}
			}
			if opens && left > 0 {
				open = append(open, s[i:i+left])
			}
		case '[':
			brackets = append(brackets, i)
		case ']':
			if len(brackets) == 0 {
				break
			}
			from := brackets[len(brackets)-1]
			brackets = brackets[:len(brackets)-1]
			switch rest := s[i+1:]; {
			case rest == "" && !letter(from-1) && i-from > 2: // most likely a link
				s += "()"
				n = len(s)
			case strings.HasPrefix(rest, "(") && !strings.Contains(rest, ")"):
				s = s[:i+1] + "()"
				n = len(s)
			}
		}
		i += n
	}
	if len(open) > maxOpen || len(brackets) > maxOpen { // no text of a person
		return s + code
	}
	for _, at := range slices.Backward(brackets) {
		if len(s)-at <= 2 { // such as the start of a task
			s = strings.TrimRight(s[:at], blank)
			continue
		}
		before := s[:at]
		if strings.HasSuffix(before, "!") {
			before = before[:at-1]
		}
		s = before + s[at+1:]
	}
	s += code
	for _, sign := range slices.Backward(open) {
		s += sign
	}
	return s
}

// run returns how often the character at i repeats.
func run(s string, i int) int {
	n := 1
	for i+n < len(s) && s[i+n] == s[i] {
		n++
	}
	return n
}

// closingRun returns the end of the next run of exactly n backticks, or -1.
func closingRun(s string, i, n int) int {
	for i < len(s) {
		if s[i] != '`' {
			i++
			continue
		}
		k := run(s, i)
		if i += k; k == n {
			return i
		}
	}
	return -1
}

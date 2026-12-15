package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	dateLayout     = "2006-01-02"
	maxNameLen     = 80
	maxTitleLen    = 200
	maxItemLen     = 300
	maxDescription = 5000
)

// cleanText обрезает пробелы и проверяет длину. what — что это, для текста ошибки:
// «название проекта», «пункт чек-листа» и т. п.
func cleanText(s, what string, max int, required bool) (string, error) {
	s = strings.TrimSpace(s)
	if required && s == "" {
		return "", fmt.Errorf("%s не может быть пустым", what)
	}
	if utf8.RuneCountInString(s) > max {
		return "", fmt.Errorf("%s длиннее %d символов", what, max)
	}
	return s, nil
}

func cleanDeadline(d string) (string, error) {
	d = strings.TrimSpace(d)
	if d == "" {
		return "", nil
	}
	if _, err := time.Parse(dateLayout, d); err != nil {
		return "", fmt.Errorf("неверная дата %q, нужен формат ГГГГ-ММ-ДД", d)
	}
	return d, nil
}

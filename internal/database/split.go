package database

import (
	"fmt"
	"strings"
	"unicode"
)

// splitSQL splits a migration file into statements on semicolons that are
// outside comments, quotes, and dollar-quoted bodies.
func splitSQL(input string) ([]string, error) {
	var stmts []string
	var b strings.Builder
	inSingle := false
	inLineComment := false
	inBlockComment := false
	dollarTag := ""

	for i := 0; i < len(input); i++ {
		c := input[i]

		switch {
		case inLineComment:
			b.WriteByte(c)
			if c == '\n' {
				inLineComment = false
			}
		case inBlockComment:
			b.WriteByte(c)
			if c == '*' && i+1 < len(input) && input[i+1] == '/' {
				b.WriteByte('/')
				i++
				inBlockComment = false
			}
		case dollarTag != "":
			if strings.HasPrefix(input[i:], dollarTag) {
				b.WriteString(dollarTag)
				i += len(dollarTag) - 1
				dollarTag = ""
				continue
			}
			b.WriteByte(c)
		case inSingle:
			b.WriteByte(c)
			if c == '\'' {
				if i+1 < len(input) && input[i+1] == '\'' {
					b.WriteByte('\'')
					i++
					continue
				}
				inSingle = false
			}
		case c == '-' && i+1 < len(input) && input[i+1] == '-':
			inLineComment = true
			b.WriteByte(c)
		case c == '/' && i+1 < len(input) && input[i+1] == '*':
			inBlockComment = true
			b.WriteByte(c)
		case c == '\'':
			inSingle = true
			b.WriteByte(c)
		case c == '$':
			tag, ok := readDollarTag(input[i:])
			if !ok {
				b.WriteByte(c)
				continue
			}
			dollarTag = tag
			b.WriteString(tag)
			i += len(tag) - 1
		case c == ';':
			if stmt := strings.TrimSpace(b.String()); stmt != "" && !commentsOnly(stmt) {
				stmts = append(stmts, stmt)
			}
			b.Reset()
		default:
			b.WriteByte(c)
		}
	}

	switch {
	case inSingle:
		return nil, fmt.Errorf("unterminated string literal")
	case dollarTag != "":
		return nil, fmt.Errorf("unterminated dollar quote")
	case inBlockComment:
		return nil, fmt.Errorf("unterminated block comment")
	}

	if stmt := strings.TrimSpace(b.String()); stmt != "" && !commentsOnly(stmt) {
		stmts = append(stmts, stmt)
	}
	return stmts, nil
}

func readDollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	for i := 1; i < len(s); i++ {
		if s[i] == '$' {
			body := s[1:i]
			if body == "" || isDollarIdent(body) {
				return s[:i+1], true
			}
			return "", false
		}
		if !isDollarIdentChar(s[i]) {
			return "", false
		}
	}
	return "", false
}

func isDollarIdent(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !isDollarIdentChar(byte(r)) {
			return false
		}
	}
	return true
}

func isDollarIdentChar(c byte) bool {
	return c == '_' || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c))
}

func commentsOnly(stmt string) bool {
	var b strings.Builder
	inLine := false
	inBlock := false
	for i := 0; i < len(stmt); i++ {
		c := stmt[i]
		switch {
		case inLine:
			if c == '\n' {
				inLine = false
			}
		case inBlock:
			if c == '*' && i+1 < len(stmt) && stmt[i+1] == '/' {
				i++
				inBlock = false
			}
		case c == '-' && i+1 < len(stmt) && stmt[i+1] == '-':
			inLine = true
			i++
		case c == '/' && i+1 < len(stmt) && stmt[i+1] == '*':
			inBlock = true
			i++
		default:
			b.WriteByte(c)
		}
	}
	return strings.TrimSpace(b.String()) == ""
}

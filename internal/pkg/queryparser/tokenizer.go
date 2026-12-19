package queryparser

import "strings"

type TokenType int

const (
	AND TokenType = iota
	OR
	NOT
	LPAREN
	RPAREN
	PHRASE
	END
)

type Token struct {
	Type  TokenType
	Value string
}

func (t Token) String() string {
	names := map[TokenType]string{AND: "AND", OR: "OR", NOT: "NOT", LPAREN: "LPAREN", RPAREN: "RPAREN", PHRASE: "PHRASE", END: "END"}
	if t.Type == PHRASE {
		return names[PHRASE] + "(" + t.Value + ")"
	}
	return names[t.Type]
}

var (
	tokAnd    = Token{AND, "AND"}
	tokOr     = Token{OR, "OR"}
	tokNot    = Token{NOT, "NOT"}
	tokLParen = Token{LPAREN, "("}
	tokRParen = Token{RPAREN, ")"}
	tokEnd    = Token{END, ""}
)

// Tokenizer splits a query into AND/OR/NOT, parentheses and phrases. Words
// that are not operators are joined, space separated, into one phrase.
type Tokenizer struct {
	query string
	pos   int
	next  Token
}

func NewTokenizer(query string) *Tokenizer {
	t := &Tokenizer{query: query}
	t.next = t.findNextToken()
	return t
}

func (t *Tokenizer) Peek() Token { return t.next }

func (t *Tokenizer) Next() Token {
	tok := t.next
	t.next = t.findNextToken()
	return tok
}

func (t *Tokenizer) findNextWord() string {
	start := t.pos
	for t.pos < len(t.query) && t.query[t.pos] != ' ' && t.query[t.pos] != '(' && t.query[t.pos] != ')' {
		t.pos++
	}
	return t.query[start:t.pos]
}

func (t *Tokenizer) findNextToken() Token {
	for t.pos < len(t.query) && t.query[t.pos] == ' ' {
		t.pos++
	}
	if t.pos >= len(t.query) {
		return tokEnd
	}
	switch t.query[t.pos] {
	case '(':
		t.pos++
		return tokLParen
	case ')':
		t.pos++
		return tokRParen
	}
	switch word := t.findNextWord(); word {
	case "AND":
		return tokAnd
	case "OR":
		return tokOr
	case "NOT":
		return tokNot
	default:
		var phrase strings.Builder
		phrase.WriteString(word)
		next := t.findNextToken()
		for next.Type == PHRASE {
			phrase.WriteString(" ")
			phrase.WriteString(next.Value)
			next = t.findNextToken()
		}
		// Hand the token that ended the phrase back to the caller.
		t.pos -= len(next.Value)
		return Token{PHRASE, phrase.String()}
	}
}

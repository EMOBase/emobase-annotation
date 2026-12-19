// Package queryparser turns a phenotype search string into an Elasticsearch
// query over phenotype groups.
//
// Grammar:
//
//	expr    -> term (OR expr)?
//	term    -> factor (AND term)?
//	factor  -> NOT factor | operand
//	operand -> PHRASE | LPAREN expr RPAREN
package queryparser

import (
	"fmt"

	"github.com/google/uuid"
)

// SearchAnalyzer is the synonym-aware analyzer defined on the phenotype index.
const SearchAnalyzer = "phenotype_search_analyzer"

type ParseError struct{ msg string }

func (e *ParseError) Error() string { return e.msg }

type Parser struct {
	tok *Tokenizer
	// DefaultPenetrance is the minimum penetrance a phenotype must have.
	DefaultPenetrance float32
	// StableInnerHitKeys names inner hits after the phrase instead of a random
	// id. For tests.
	StableInnerHitKeys bool
}

func New(defaultPenetrance float32) *Parser {
	return &Parser{DefaultPenetrance: defaultPenetrance}
}

type query = map[string]any

func (p *Parser) Parse(q string) (query, error) {
	p.tok = NewTokenizer(q)
	return p.expr()
}

func (p *Parser) expr() (query, error) {
	first, err := p.term()
	if err != nil {
		return nil, err
	}
	if p.tok.Peek().Type != OR {
		return first, nil
	}
	p.tok.Next()
	rest, err := p.expr()
	if err != nil {
		return nil, err
	}
	return query{"bool": query{"should": []query{first, rest}}}, nil
}

func (p *Parser) term() (query, error) {
	first, err := p.factor()
	if err != nil {
		return nil, err
	}
	if p.tok.Peek().Type != AND {
		return first, nil
	}
	p.tok.Next()
	rest, err := p.term()
	if err != nil {
		return nil, err
	}
	return query{"bool": query{"must": []query{first, rest}}}, nil
}

func (p *Parser) factor() (query, error) {
	if p.tok.Peek().Type == NOT {
		p.tok.Next()
		inner, err := p.factor()
		if err != nil {
			return nil, err
		}
		return query{"bool": query{"must_not": []query{inner}}}, nil
	}
	return p.operand()
}

func (p *Parser) operand() (query, error) {
	tok := p.tok.Next()
	switch tok.Type {
	case LPAREN:
		inner, err := p.expr()
		if err != nil {
			return nil, err
		}
		if closing := p.tok.Next(); closing.Type != RPAREN {
			return nil, &ParseError{fmt.Sprintf("Expected RPAREN but got: %s", closing)}
		}
		return inner, nil
	case PHRASE:
		return p.phrase(tok.Value), nil
	}
	return nil, &ParseError{fmt.Sprintf("Unexpected token: %s", tok)}
}

func (p *Parser) phrase(phrase string) query {
	innerHitKey := phrase
	if !p.StableInnerHitKeys {
		innerHitKey = uuid.NewString()
	}
	fields := []string{"phenotypes.description", "phenotypes.structures.termName"}
	simple := func(analyzer string) query {
		sqs := query{
			"query":                               phrase,
			"auto_generate_synonyms_phrase_query": false,
			"default_operator":                    "and",
			"flags":                               "WHITESPACE|NOT|PHRASE",
			"fields":                              fields,
		}
		if analyzer != "" {
			sqs["analyzer"] = analyzer
		}
		return sqs
	}
	constantScore := func(analyzer string, boost float64) query {
		return query{"constant_score": query{
			"filter": query{"simple_query_string": simple(analyzer)},
			"boost":  boost,
		}}
	}
	return query{"nested": query{
		"path": "phenotypes",
		"query": query{"bool": query{
			"should":               []query{constantScore("", 1000), constantScore(SearchAnalyzer, 1)},
			"minimum_should_match": "1",
			"filter": []query{{"range": query{
				"phenotypes.penetrance": query{"gte": p.DefaultPenetrance},
			}}},
		}},
		"inner_hits": query{"name": innerHitKey, "size": 100},
	}}
}

// Package gaf reads GO Annotation Files, format 2.2:
// http://geneontology.org/docs/go-annotation-file-gaf-format-2.2/
package gaf

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
)

// Open opens a GAF file, gunzipping it if it is gzip-compressed.
func Open(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	br := bufio.NewReader(f)
	magic, _ := br.Peek(2)
	if bytes.Equal(magic, []byte{0x1f, 0x8b}) {
		zr, err := gzip.NewReader(br)
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		return &closer{Reader: zr, closers: []io.Closer{zr, f}}, nil
	}
	return &closer{Reader: br, closers: []io.Closer{f}}, nil
}

type closer struct {
	io.Reader
	closers []io.Closer
}

func (c *closer) Close() error {
	var first error
	for _, cl := range c.closers {
		if err := cl.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Parse calls fn for every record. Comment and blank lines are skipped. A line
// with fewer than 15 or more than 17 columns is an error.
func Parse(r io.Reader, fn func(entity.GAFRecord) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if strings.HasPrefix(line, "!") || strings.TrimSpace(line) == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 15 {
			return fmt.Errorf("GAF line %d must have at least 15 columns, has %d", n, len(cols))
		}
		if len(cols) > 17 {
			return fmt.Errorf("GAF line %d has too many columns (%d)", n, len(cols))
		}
		rec := entity.GAFRecord{
			DB: cols[0], DBObjectID: cols[1], DBObjectSymbol: cols[2], Qualifier: cols[3],
			GOID: cols[4], DBReference: cols[5], Evidence: cols[6], WithOrFrom: cols[7],
			Aspect: cols[8], DBObjectName: cols[9], DBObjectSynonym: cols[10],
			DBObjectType: cols[11], Taxon: cols[12], Date: cols[13], AssignedBy: cols[14],
		}
		if len(cols) > 15 {
			rec.AnnotationExtension = cols[15]
		}
		if len(cols) > 16 {
			rec.GeneProductFormID = cols[16]
		}
		if err := fn(rec); err != nil {
			return err
		}
	}
	return sc.Err()
}

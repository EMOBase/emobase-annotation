package gaf

import (
	"strings"
	"testing"

	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
)

const sample = "!gaf-version: 2.2\n" +
	"FB\tFBgn0000008\ta\t\tGO:0007411\tFB:FBrf0\tIMP\t\tP\tname\tsyn\tgene\ttaxon:7227\t20240131\tFlyBase\t\t\n" +
	"\n" +
	"FB\tFBgn0000009\tb\t\tGO:0005515\tFB:FBrf1\tIPI\t\tF\tname\tsyn\tgene\ttaxon:7227\t20240131\tFlyBase\n"

func TestParse(t *testing.T) {
	var got []entity.GAFRecord
	if err := Parse(strings.NewReader(sample), func(r entity.GAFRecord) error { got = append(got, r); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].DBObjectID != "FBgn0000008" || got[1].GOID != "GO:0005515" || got[1].AssignedBy != "FlyBase" {
		t.Fatalf("unexpected records: %+v", got)
	}
	ann := entity.FromGAF(got[0])
	if ann.Status != entity.GOOfficial || ann.Term.ID != "GO:0007411" || ann.Term.Aspect != "P" || ann.GeneProduct != "gene" {
		t.Fatalf("FromGAF: %+v", ann)
	}
	line := ann.ToGAF().Line()
	if n := strings.Count(line, "\t"); n != 16 {
		t.Errorf("GAF line should have 17 columns, has %d", n+1)
	}
}

func TestParseRejectsShortLine(t *testing.T) {
	err := Parse(strings.NewReader("a\tb\tc\n"), func(entity.GAFRecord) error { return nil })
	if err == nil {
		t.Fatal("expected an error")
	}
}

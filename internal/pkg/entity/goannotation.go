package entity

import "strings"

type GOStatus string

const (
	GOUnreviewed  GOStatus = "UNREVIEWED"
	GOInternal    GOStatus = "INTERNAL"
	GOOfficial    GOStatus = "OFFICIAL"
	GOToBeDeleted GOStatus = "TO_BE_DELETED"
)

func (s GOStatus) Valid() bool {
	switch s {
	case GOUnreviewed, GOInternal, GOOfficial, GOToBeDeleted:
		return true
	}
	return false
}

type GOTerm struct {
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Aspect string `json:"aspect,omitempty"`
}

type GOAnnotation struct {
	ID          string   `json:"id,omitempty"`
	Gene        string   `json:"gene,omitempty"`
	Status      GOStatus `json:"status,omitempty"`
	Term        *GOTerm  `json:"term,omitempty"`
	GeneProduct string   `json:"geneProduct,omitempty"`
	Evidence    string   `json:"evidence,omitempty"`
	Reference   string   `json:"reference,omitempty"`
	Quotation   string   `json:"quotation,omitempty"`
	Taxon       string   `json:"taxon,omitempty"`
	Date        string   `json:"date,omitempty"`
	Lab         string   `json:"lab,omitempty"`
}

// GOAnnotationDoc is the stored form: the annotation plus the species whose
// gene it annotates. The species is not part of the API.
type GOAnnotationDoc struct {
	GOAnnotation
	Species string `json:"species"`
}

// GAFRecord is one line of a GO Annotation File (format 2.2).
type GAFRecord struct {
	DB, DBObjectID, DBObjectSymbol, Qualifier, GOID, DBReference, Evidence string
	WithOrFrom, Aspect, DBObjectName, DBObjectSynonym, DBObjectType, Taxon string
	Date, AssignedBy, AnnotationExtension, GeneProductFormID               string
}

func (r GAFRecord) Line() string {
	return strings.Join([]string{
		r.DB, r.DBObjectID, r.DBObjectSymbol, r.Qualifier, r.GOID, r.DBReference,
		r.Evidence, r.WithOrFrom, r.Aspect, r.DBObjectName, r.DBObjectSynonym,
		r.DBObjectType, r.Taxon, r.Date, r.AssignedBy, r.AnnotationExtension,
		r.GeneProductFormID,
	}, "\t")
}

// FromGAF converts an official record to an annotation (status OFFICIAL).
func FromGAF(r GAFRecord) GOAnnotation {
	return GOAnnotation{
		Gene:        r.DBObjectID,
		Status:      GOOfficial,
		Term:        &GOTerm{ID: r.GOID, Aspect: r.Aspect},
		GeneProduct: r.DBObjectType,
		Evidence:    r.Evidence,
		Reference:   r.DBReference,
		Taxon:       r.Taxon,
		Date:        r.Date,
	}
}

// ToGAF is the inverse of FromGAF, for official submission.
func (a GOAnnotation) ToGAF() GAFRecord {
	r := GAFRecord{
		DBObjectID:   a.Gene,
		DBReference:  a.Reference,
		Evidence:     a.Evidence,
		DBObjectType: a.GeneProduct,
		Taxon:        a.Taxon,
		Date:         a.Date,
	}
	if a.Term != nil {
		r.GOID = a.Term.ID
		r.Aspect = a.Term.Aspect
	}
	return r
}

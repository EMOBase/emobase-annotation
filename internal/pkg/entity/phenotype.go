package entity

import "time"

type DsRNA struct {
	Name     string `json:"name,omitempty"`
	Sequence string `json:"sequence,omitempty"`
}

type OntologyTerm struct {
	TermID   string `json:"termId,omitempty"`
	TermName string `json:"termName,omitempty"`
}

type ReferenceType string

const (
	ReferencePMID ReferenceType = "PMID"
	ReferenceDOI  ReferenceType = "DOI"
	ReferenceLAB  ReferenceType = "LAB"
)

type Reference struct {
	Type  ReferenceType `json:"type,omitempty"`
	Value string        `json:"value,omitempty"`
}

// Phenotype is one RNAi phenotype observation. Within the index it lives
// nested in its gene's PhenotypeGroup, so it carries no gene of its own once
// stored; Gene is only used on create.
type Phenotype struct {
	ID                string          `json:"id,omitempty"`
	Gene              string          `json:"gene,omitempty"`
	DsRNA             *DsRNA          `json:"dsRNA,omitempty"`
	Concentration     *float32        `json:"concentration,omitempty"` // ng/ul
	InjectedStage     string          `json:"injectedStage,omitempty"`
	InjectedStrain    string          `json:"injectedStrain,omitempty"`
	Reference         *Reference      `json:"reference,omitempty"`
	Description       string          `json:"description,omitempty"`
	Structures        []OntologyTerm  `json:"structures,omitempty"`
	Process           string          `json:"process,omitempty"`
	Penetrance        *float32        `json:"penetrance,omitempty"`
	NumberOfAnimals   *int            `json:"numberOfAnimals,omitempty"`
	ImageIDs          []string        `json:"imageIds,omitempty"`
	Images            []ImageMetadata `json:"images,omitempty"`
	DayPostInjection  *int            `json:"dayPostInjection,omitempty"`
	Comment           string          `json:"comment,omitempty"`
	IBeetleTopic      string          `json:"iBeetleTopic,omitempty"`
	IBeetleExperiment string          `json:"iBeetleExperiment,omitempty"`
	CreatedAt         *time.Time      `json:"createdAt,omitempty"`
}

// PhenotypeGroup is the stored document: all phenotypes of one gene.
type PhenotypeGroup struct {
	Gene       string      `json:"gene,omitempty"`
	Phenotypes []Phenotype `json:"phenotypes"`
}

type PhenotypeGroupSearchResult struct {
	Total int64            `json:"total"`
	Data  []PhenotypeGroup `json:"data"`
}

// Lethality is the death percentage after injection; -1 means unknown.
type Lethality struct {
	Dali11 float32 `json:"dali11"`
	Dali22 float32 `json:"dali22"`
	Dapi11 float32 `json:"dapi11"`
}

func UnknownLethality() Lethality { return Lethality{Dali11: -1, Dali22: -1, Dapi11: -1} }

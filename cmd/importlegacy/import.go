// Package importlegacy implements `import:legacy`: it copies the data of the
// Java ibb-phenotypeservice, ibb-goannotationservice, ibb-imageservice and
// ibb-publicationservice, which kept one unversioned index per kind, into the
// versioned indices of one data version.
package importlegacy

import (
	"context"
	"fmt"
	"slices"
	"strings"

	configs "github.com/EMOBase/emobase-annotation/internal/pkg/config"
	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	"github.com/EMOBase/emobase-annotation/internal/pkg/esx"
	"github.com/EMOBase/emobase-annotation/internal/pkg/genomics"
	repogo "github.com/EMOBase/emobase-annotation/internal/pkg/repository/goannotation"
	repoimage "github.com/EMOBase/emobase-annotation/internal/pkg/repository/image"
	repolethality "github.com/EMOBase/emobase-annotation/internal/pkg/repository/lethality"
	repophenotype "github.com/EMOBase/emobase-annotation/internal/pkg/repository/phenotype"
	repopublication "github.com/EMOBase/emobase-annotation/internal/pkg/repository/publication"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"
)

var datasets = []string{"phenotypes", "lethality", "images", "go", "publications"}

func Action(ctx context.Context, cmd *cli.Command) error {
	cfg, err := configs.LoadConfig(cmd.String("config"))
	if err != nil {
		return err
	}
	only := cmd.StringSlice("only")
	for _, o := range only {
		if !slices.Contains(datasets, o) {
			return fmt.Errorf("unknown dataset %q, expected one of %v", o, datasets)
		}
	}
	want := func(name string) bool { return len(only) == 0 || slices.Contains(only, name) }
	dry := cmd.Bool("dry-run")

	version, err := genomics.New(cfg.Genomics).Resolve(ctx, cmd.String("data-version"))
	if err != nil {
		return err
	}
	log.Info().Str("version", version.Name).Str("slug", version.Slug).Bool("dryRun", dry).Msg("importing into data version")

	es, err := esx.New(cfg.Elasticsearch.Addresses)
	if err != nil {
		return err
	}
	legacy := cmd.String("legacy-prefix")
	prefix, slug := cfg.Elasticsearch.IndexPrefix, version.Slug

	// Names the Java services gave their indices, from their compose settings:
	//   phenotypeservice: {p}-phenotypeservice-{phenotypegroups,lethality}
	//   goannotationservice: {p}-goannotationservice-{species}
	//   imageservice: {p}-imageservice-metadata-{ibeetle,community}
	//   publicationservice: {p}-publicationservice-publications
	phenotypes := repophenotype.New(es, prefix, "")
	lethality := repolethality.New(es, prefix)
	images := repoimage.New(es, prefix)
	goRepo := repogo.New(es, prefix)
	publications := repopublication.New(es, prefix)

	// ensure creates a destination index, except in a dry run, which writes
	// nothing.
	ensure := func(create func(context.Context, string) error) error {
		if dry {
			return nil
		}
		return create(ctx, slug)
	}

	// copy reindexes src into dst unless src is missing or this is a dry run.
	copy := func(label, src, dst, script string, params map[string]any) error {
		exists, err := es.Exists(ctx, src)
		if err != nil {
			return err
		}
		if !exists {
			log.Warn().Str("dataset", label).Str("source", src).Msg("legacy index not found, skipping")
			return nil
		}
		n, err := es.Count(ctx, src, nil)
		if err != nil {
			return err
		}
		log.Info().Str("dataset", label).Str("source", src).Str("dest", dst).Int64("documents", n).Msg("copying")
		if dry {
			return nil
		}
		total, err := es.Reindex(ctx, src, dst, script, params)
		if err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
		log.Info().Str("dataset", label).Int64("copied", total).Msg("copied")
		return nil
	}

	if want("phenotypes") {
		if err := ensure(phenotypes.EnsureIndex); err != nil {
			return err
		}
		if err := copy("phenotypes", legacy+"-phenotypeservice-phenotypegroups", phenotypes.IndexName(slug), "", nil); err != nil {
			return err
		}
	}
	if want("lethality") {
		if err := ensure(lethality.EnsureIndex); err != nil {
			return err
		}
		if err := copy("lethality", legacy+"-phenotypeservice-lethality", lethality.IndexName(slug), "", nil); err != nil {
			return err
		}
	}
	if want("images") {
		if err := ensure(images.EnsureIndex); err != nil {
			return err
		}
		for _, source := range []string{entity.ImageSourceIBeetle, entity.ImageSourceCommunity} {
			err := copy("images/"+source, legacy+"-imageservice-metadata-"+source, images.IndexName(slug),
				"ctx._source.source = params.source", map[string]any{"source": source})
			if err != nil {
				return err
			}
		}
	}
	if want("go") {
		if err := ensure(goRepo.EnsureIndex); err != nil {
			return err
		}
		goPrefix := legacy + "-goannotationservice-"
		names, err := es.IndexNames(ctx, goPrefix+"*")
		if err != nil {
			return err
		}
		for _, name := range names {
			species := strings.TrimPrefix(name, goPrefix)
			err := copy("go/"+species, name, goRepo.IndexName(slug),
				"ctx._source.species = params.species; ctx._source.remove('id')", map[string]any{"species": species})
			if err != nil {
				return err
			}
		}
	}
	if want("publications") {
		if err := ensure(publications.EnsureIndex); err != nil {
			return err
		}
		if err := copy("publications", legacy+"-publicationservice-publications", publications.IndexName(slug), "", nil); err != nil {
			return err
		}
	}
	return nil
}

// Package load implements `load`: it loads the bundled iBeetle datasets into
// one data version.
package load

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	configs "github.com/EMOBase/emobase-annotation/internal/pkg/config"
	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	"github.com/EMOBase/emobase-annotation/internal/pkg/esx"
	"github.com/EMOBase/emobase-annotation/internal/pkg/genomics"
	repogo "github.com/EMOBase/emobase-annotation/internal/pkg/repository/goannotation"
	repoimage "github.com/EMOBase/emobase-annotation/internal/pkg/repository/image"
	repolethality "github.com/EMOBase/emobase-annotation/internal/pkg/repository/lethality"
	repophenotype "github.com/EMOBase/emobase-annotation/internal/pkg/repository/phenotype"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"
)

var datasets = []string{"phenotypes", "lethality", "images", "go"}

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
	force := cmd.Bool("force")

	version, err := genomics.New(cfg.Genomics).Resolve(ctx, cmd.String("data-version"))
	if err != nil {
		return err
	}
	log.Info().Str("version", version.Name).Str("slug", version.Slug).Msg("loading into data version")

	es, err := esx.New(cfg.Elasticsearch.Addresses)
	if err != nil {
		return err
	}
	prefix, batch := cfg.Elasticsearch.IndexPrefix, cfg.Elasticsearch.BulkBatchSize
	slug := version.Slug
	phenotypeDir := filepath.Join(cfg.Data.Dir, "phenotypeservice")
	imageDir := filepath.Join(cfg.Data.Dir, "imageservice")

	if want("phenotypes") {
		repo := repophenotype.New(es, prefix, filepath.Join(phenotypeDir, "synonyms.txt"))
		n, err := repo.Count(ctx, slug)
		if err != nil {
			return err
		}
		if n > 0 && !force {
			log.Info().Int64("existing", n).Msg("phenotypes: version already has data, skipping (use --force)")
		} else {
			loaded, err := repo.BulkLoadNDJSON(ctx, slug, filepath.Join(phenotypeDir, "iBeetle_grouped_phenotypes.ndjson"), batch)
			if err != nil {
				return fmt.Errorf("phenotypes: %w", err)
			}
			log.Info().Int64("genes", loaded).Msg("phenotypes loaded")
		}
	}

	if want("lethality") {
		repo := repolethality.New(es, prefix)
		n, err := repo.Count(ctx, slug)
		if err != nil {
			return err
		}
		if n > 0 && !force {
			log.Info().Int64("existing", n).Msg("lethality: version already has data, skipping (use --force)")
		} else {
			loaded, err := repo.BulkLoadCSV(ctx, slug, filepath.Join(phenotypeDir, "iBeetle_lethality.csv"), batch)
			if err != nil {
				return fmt.Errorf("lethality: %w", err)
			}
			log.Info().Int64("ibNumbers", loaded).Msg("lethality loaded")
		}
	}

	if want("images") {
		repo := repoimage.New(es, prefix)
		n, err := repo.CountBySource(ctx, slug, entity.ImageSourceIBeetle)
		if err != nil {
			return err
		}
		if n > 0 && !force {
			log.Info().Int64("existing", n).Msg("images: version already has iBeetle images, skipping (use --force)")
		} else {
			loaded, err := repo.BulkLoadIBeetleTSV(ctx, slug, filepath.Join(imageDir, "ibeetle_images.tsv"), batch)
			if err != nil {
				return fmt.Errorf("images: %w", err)
			}
			log.Info().Int64("images", loaded).Msg("iBeetle images loaded")
		}
	}

	if want("go") {
		repo := repogo.New(es, prefix)
		for _, sp := range cfg.GO.Species {
			n, err := repo.CountBySpecies(ctx, slug, sp.Name)
			if err != nil {
				return err
			}
			if n > 0 && !force {
				log.Info().Str("species", sp.Name).Int64("existing", n).Msg("go: version already has annotations of this species, skipping (use --force)")
				continue
			}
			loaded, err := repo.BulkLoadGAF(ctx, slug, sp.Name, sp.GAF, batch)
			if err != nil {
				return fmt.Errorf("go %s: %w", sp.Name, err)
			}
			log.Info().Str("species", sp.Name).Int64("annotations", loaded).Msg("GO annotations loaded")
		}
	}
	return nil
}

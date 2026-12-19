package main

import (
	"context"
	"os"

	"github.com/EMOBase/emobase-annotation/cmd/api"
	"github.com/EMOBase/emobase-annotation/cmd/importlegacy"
	"github.com/EMOBase/emobase-annotation/cmd/load"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"
)

func main() {
	dataVersionFlag := &cli.StringFlag{
		Name:  "data-version",
		Usage: "Data version (genomics Version name) to write to. Default: the genomics default version",
	}

	cmd := &cli.Command{
		Name:  "emobase-annotation",
		Usage: "Phenotypes, GO annotations, images and publications of an EMOBase species",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "config",
				Aliases: []string{"c"},
				Value:   "internal/pkg/config/config.yaml",
				Usage:   "Configuration file",
			},
		},
		Commands: []*cli.Command{
			{
				Name:   "api",
				Usage:  "Run the API server",
				Action: api.Action,
			},
			{
				Name:  "load",
				Usage: "Load the bundled iBeetle datasets into a data version",
				Flags: []cli.Flag{
					dataVersionFlag,
					&cli.StringSliceFlag{
						Name:  "only",
						Usage: "Load only these datasets: phenotypes, lethality, images, go. Default: all",
					},
					&cli.BoolFlag{
						Name:  "force",
						Usage: "Load a dataset even if the version already has data of that kind",
					},
				},
				Action: load.Action,
			},
			{
				Name:  "import:legacy",
				Usage: "Copy the indices of the Java ibb-*service services into a data version",
				Flags: []cli.Flag{
					dataVersionFlag,
					&cli.StringFlag{
						Name:     "legacy-prefix",
						Required: true,
						Usage:    "EMOBASE_ES_INDEX_PREFIX the Java services used, e.g. lsta",
					},
					&cli.StringSliceFlag{
						Name:  "only",
						Usage: "Import only these datasets: phenotypes, lethality, images, go, publications. Default: all",
					},
					&cli.BoolFlag{
						Name:  "dry-run",
						Usage: "Only list what would be copied",
					},
				},
				Action: importlegacy.Action,
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal().Err(err).Msg("application crashed")
	}
}

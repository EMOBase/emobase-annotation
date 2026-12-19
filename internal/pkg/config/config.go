package configs

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

type Config struct {
	HTTP          HTTPConfig          `mapstructure:"http"`
	OpenAPI       OpenAPIConfig       `mapstructure:"openapi"`
	Elasticsearch ElasticsearchConfig `mapstructure:"elasticsearch"`
	Keycloak      KeycloakConfig      `mapstructure:"keycloak"`
	Genomics      GenomicsConfig      `mapstructure:"genomics"`
	Data          DataConfig          `mapstructure:"data"`
	GO            GOConfig            `mapstructure:"go_annotation"`
}

type HTTPConfig struct {
	Port int    `mapstructure:"port"`
	Mode string `mapstructure:"mode"`
}

type OpenAPIConfig struct {
	// ServerURL is the absolute public base URL advertised in the served
	// OpenAPI document. Empty keeps the spec's relative URL.
	ServerURL string `mapstructure:"server_url"`
}

type ElasticsearchConfig struct {
	Addresses []string `mapstructure:"addresses"`
	// IndexPrefix namespaces every index this service creates:
	// {prefix}-{kind}-{versionSlug}.
	IndexPrefix   string `mapstructure:"index_prefix"`
	BulkBatchSize int    `mapstructure:"bulk_batch_size"`
}

type KeycloakConfig struct {
	URL    string `mapstructure:"url"`
	Realm  string `mapstructure:"realm"`
	Issuer string `mapstructure:"issuer"`
	// RequiredRole is optional. Empty accepts any valid token, which is what
	// the services this one replaces did.
	RequiredRole  string `mapstructure:"required_role"`
	DevBypassAuth bool   `mapstructure:"dev_bypass_auth"`
}

type GenomicsConfig struct {
	// URL is the public API root of the genomics service, e.g.
	// http://portal/api/genomicsservice/v1. Empty disables the lookup: every
	// version name is accepted and DefaultVersionOverride must be set.
	URL string `mapstructure:"url"`
	// DefaultVersionOverride always replaces the genomics default version.
	// For local development and tests.
	DefaultVersionOverride string        `mapstructure:"default_version_override"`
	CacheTTL               time.Duration `mapstructure:"cache_ttl"`
	Timeout                time.Duration `mapstructure:"timeout"`
}

type DataConfig struct {
	// Dir holds the bundled datasets loaded by the load command:
	// phenotypeservice/{iBeetle_grouped_phenotypes.ndjson,iBeetle_lethality.csv,synonyms.txt}
	// and imageservice/ibeetle_images.tsv.
	Dir string `mapstructure:"dir"`
	// ImageDir is the root of the image files on disk.
	ImageDir        string `mapstructure:"image_dir"`
	CommunitySubdir string `mapstructure:"community_subdir"`
	MaxUploadBytes  int64  `mapstructure:"max_upload_bytes"`
}

type GOConfig struct {
	TargetSpecies string      `mapstructure:"target_species"`
	TargetTaxon   string      `mapstructure:"target_taxon"`
	Species       []GOSpecies `mapstructure:"species"`
}

type GOSpecies struct {
	Name string `mapstructure:"name"`
	GAF  string `mapstructure:"gaf"`
}

func LoadConfig(path string) (*Config, error) {
	v := viper.New()
	if path != "" {
		v.SetConfigFile(path)
	}
	v.SetConfigType("yaml")
	if err := v.ReadInConfig(); err != nil {
		log.Warn().Err(err).Msg("failed to read configuration file")
		return nil, err
	}

	envPrefix := "emobase_annotation"
	if p, ok := os.LookupEnv("EMOBASE_ANNOTATION_ENV_PREFIX"); ok {
		envPrefix = p
	}
	v.SetEnvPrefix(envPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "__", "-", "_"))
	v.AutomaticEnv()

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal configuration: %w", err)
	}
	if cfg.Genomics.URL == "" && cfg.Genomics.DefaultVersionOverride == "" {
		return nil, fmt.Errorf("genomics.url or genomics.default_version_override must be set")
	}
	log.Info().Interface("config", cfg).Msg("configuration loaded successfully")
	return &cfg, nil
}

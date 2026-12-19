# EMOBase Annotation

A Go service for the annotation data of an EMOBase species site: **RNAi
phenotypes, lethality, GO annotations, images and publications**. It replaces
four Java services, and keeps their routes:

| Replaced | Routes |
| --- | --- |
| `ibb-phenotypeservice` | `/phenotypes`, `/phenotype-groups/search`, `/lethality/{iB}` |
| `ibb-goannotationservice` | `/go-annotations/...` |
| `ibb-imageservice` | `/images`, `/image-metadata/...` |
| `ibb-publicationservice` | `/publications/...` |

Request and response JSON are the same as before. What is new is the **data
version**.

## Data versions

Every route takes an optional `?version=<name>`: the name of a
[genomics service](../emobase-genomics) **Version** (a database release; not an
assembly version). Without it, the genomics default version is used. The
service asks genomics `GET /versions`, caches the answer for 30 seconds and
keeps using the last answer if genomics goes away.

- An unknown version is **400**.
- If genomics cannot be reached and nothing is cached, the answer is **503**.
- Only versions that exist in genomics can be written to, so nobody can create
  indices with arbitrary names.

Each data version has its own Elasticsearch indices, named
`{index_prefix}-{kind}-{slug}`, where the slug is the version name lowercased
with runs of characters Elasticsearch forbids turned into `_` (the same rule as
genomics' `indexname.FromVersionName`):

| Kind | Index | Holds |
| --- | --- | --- |
| phenotypes | `…-phenotypes-{slug}` | one document per gene, phenotypes nested |
| lethality | `…-lethality-{slug}` | one document per iB number |
| goannotations | `…-goannotations-{slug}` | all species; the species is a field |
| images | `…-images-{slug}` | iBeetle and community image metadata; the source is a field |
| publications | `…-publications-{slug}` | one document per publication |

Indices are created on the first write to a version. Reading a version that has
no data returns empty results. Image files are not versioned: they live in
`data.image_dir`, and only their metadata belongs to a version.

## Run

```bash
go run ./cmd api -c internal/pkg/config/config.yaml
```

Needs Elasticsearch and, unless `genomics.default_version_override` is set, a
genomics service. Configuration is YAML with environment overrides named
`EMOBASE_ANNOTATION_<SECTION>__<FIELD>`, for example
`EMOBASE_ANNOTATION_ELASTICSEARCH__INDEX_PREFIX`. See
`internal/pkg/config/config.yaml`.

| Setting | Meaning |
| --- | --- |
| `elasticsearch.index_prefix` | Namespaces every index. Use one per species stack. |
| `genomics.url` | Public API root of the genomics service. |
| `genomics.default_version_override` | Skip genomics and always use this default (dev, tests). With no `genomics.url`, any version name is accepted. |
| `keycloak.*` | Token validation. `required_role` is empty by default: any valid token may use the protected routes, as before. |
| `data.dir` | Bundled datasets for `load`: `phenotypeservice/` and `imageservice/`. |
| `data.image_dir` | Image files. Community uploads go to `community_subdir`. |
| `go_annotation.target_species` | The species users annotate. `taxon` is stamped on new annotations. |

Protected routes (a valid bearer token): `DELETE /phenotypes/{id}`,
`PUT /go-annotations`, `POST /image-metadata/approve|reject`,
`DELETE /publications/{id}`. `GET /images/{id}` takes an optional token: without
one only approved images are served. A token that is present but invalid is 401.

API docs are served at `/docs` (OpenAPI at `/docs/openapi.yaml`).

## Commands

```text
server api                       run the API
server load                      load the bundled iBeetle datasets into a data version
server import:legacy             copy the old Java services' indices into a data version
```

`--data-version NAME` (default: the genomics default version) picks the version
for `load` and `import:legacy`.

**`load`** reads `data.dir`: `phenotypeservice/iBeetle_grouped_phenotypes.ndjson`,
`phenotypeservice/iBeetle_lethality.csv`, `phenotypeservice/synonyms.txt` (the
search synonyms, used when a phenotype index is created),
`imageservice/ibeetle_images.tsv`, plus the GAF files of
`go_annotation.species`. It skips a dataset the version already has, unless
`--force`; `--only phenotypes,lethality,images,go` picks datasets.

**`import:legacy`** is the one-off move from the Java services. They kept one
unversioned index per kind; this copies them with `_reindex` into the versioned
indices of one version and tags the documents (GO species, image source):

```bash
server import:legacy --legacy-prefix lsta --data-version v0.0.1 --dry-run
server import:legacy --legacy-prefix lsta --data-version v0.0.1
```

It reads `{p}-phenotypeservice-{phenotypegroups,lethality}`,
`{p}-goannotationservice-{species}`, `{p}-imageservice-metadata-{ibeetle,community}`
and `{p}-publicationservice-publications`, and can be repeated. The old indices
are left alone; delete them when you are satisfied.

## Layout

Like genomics: `repository` (Elasticsearch) → `usecase` → `api/handler` (Gin),
wired by hand in `internal/pkg/app`.

```text
cmd/{api,load,importlegacy}   subcommands
internal/pkg/app              wiring (used by cmd/api and the integration tests)
internal/pkg/api              router, handlers, middleware
internal/pkg/usecase/*        phenotype, lethality, goannotation, image, publication
internal/pkg/repository/*     Elasticsearch repositories, one per kind
internal/pkg/genomics         data version lookup (the genomics service client)
internal/pkg/queryparser      phenotype search query language -> Elasticsearch
internal/pkg/{esx,gaf,imageproc,storage,auth,indexname,config,entity,apperr,apires}
```

## Test

```bash
go test ./...                 # unit tests

docker run -d -p 9200:9200 -e discovery.type=single-node \
  -e xpack.security.enabled=false docker.elastic.co/elasticsearch/elasticsearch:8.17.4
ANNOTATION_TEST_ES=http://localhost:9200 go test ./...   # + end-to-end tests
```

The end-to-end tests drive the whole router against a real Elasticsearch, under
a random index prefix that they delete afterwards.

## Docker

```bash
docker build -t emobase-annotation:local .
docker run --rm emobase-annotation:local load --help
```

`.github/workflows/publish.yml` tests, then publishes
`ghcr.io/emobase/emobase-annotation` for amd64 and arm64.

## Differences from the Java services

- `?version=` on every route, and the per-version indices above.
- Search `total` is exact. Elasticsearch caps an uncounted total at 10,000,
  which the Java service reported; this one asks for the real number.
- The data version must exist in genomics (400 otherwise).
- Uploaded images must decode as JPEG, PNG or GIF (400 otherwise).
- Nested objects omit empty fields instead of returning `null`
  (`{"termName":"head"}`, not `{"termId":null,"termName":"head"}`).
- `PUT /go-annotations` only touches annotations of the target species.

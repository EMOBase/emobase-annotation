# CLAUDE.md

Go service for annotation data (phenotypes, lethality, GO annotations, images,
publications). It replaces ibb-phenotypeservice, ibb-goannotationservice,
ibb-imageservice and ibb-publicationservice and keeps their routes and JSON.
README.md has the user-facing description; this file is what to know before
changing it.

## Commands

```bash
go build ./... && go vet ./... && gofmt -l .
go test ./...                                           # unit tests
ANNOTATION_TEST_ES=http://localhost:9200 go test ./...  # + end-to-end (real ES 8.x)
```

No Go toolchain on the machine? Use `docker run --rm -v "$PWD":/src -w /src golang:1.25 ...`.
Give the Docker VM enough memory: compiling the Elasticsearch client is large.

## Rules that are easy to break

- **Version = a genomics data Version**, never an assembly version. The
  `middleware.Version` group resolves `?version=` (default: the genomics default)
  to a slug that every repository takes as its first argument. Do not add a route
  outside that group unless it is `/health` or `/docs`.
- **The slug must equal genomics' `indexname.FromVersionName`**. Index names are
  `{prefix}-{kind}-{slug}`; kinds are fixed words, so names never collide. Do not
  use wildcards over indices: a slug that is a prefix of another version's slug
  would match both. Species (GO) and source (images) are fields, not index
  suffixes, for the same reason.
- **Keep the Java contracts.** The web UI and querypipelineservice call these
  routes. Success responses are bare JSON (no `{data:...}` envelope, unlike
  genomics); errors use `apires.Fail`. `phenotypes` in a search group is always an
  array, even for `NOT` hits with no inner hits.
- **Auth**: `OptionalAuth` (token validated only if present; invalid is 401) for
  `GET /images/{id}`, `RequireAuth` for the protected routes. No role is required
  unless `keycloak.required_role` is set.
- **Searches ignore missing indices** (`ignore_unavailable`), so a version with no
  data reads as empty. Writes create the index on first use (`EnsureIndex`).
- Elasticsearch refuses `DELETE` with a wildcard; tests delete indices by name.

## Search

`internal/pkg/queryparser` is a port of the Java tokenizer and parser (AND/OR/NOT,
parentheses, phrases). Results were compared against the Java service on the real
iBeetle data and matched. If you change the query, compare again; `NOT x` queries
differ only in `total`, which here is exact.

package app_test

// End-to-end tests of the whole API against a real Elasticsearch. Run with
//
//	ANNOTATION_TEST_ES=http://localhost:9200 go test ./internal/pkg/app/
//
// They create indices under a random prefix and delete them afterwards.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/EMOBase/emobase-annotation/internal/pkg/app"
	configs "github.com/EMOBase/emobase-annotation/internal/pkg/config"
	"github.com/EMOBase/emobase-annotation/internal/pkg/esx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

func TestMain(m *testing.M) {
	zerolog.SetGlobalLevel(zerolog.WarnLevel)
	os.Exit(m.Run())
}

type env struct {
	t      *testing.T
	router *gin.Engine
}

// genomicsStub answers GET /versions with two versions; "v1" is the default.
func genomicsStub(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"versions":[{"name":"v1","isDefault":true},{"name":"Release 2","isDefault":false}],"total":2,"page":1,"pageSize":100}}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func setup(t *testing.T) *env {
	addr := os.Getenv("ANNOTATION_TEST_ES")
	if addr == "" {
		t.Skip("set ANNOTATION_TEST_ES to run the integration tests")
	}
	gin.SetMode(gin.TestMode)

	prefix := "it-" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	dir := t.TempDir()
	cfg := &configs.Config{
		Elasticsearch: configs.ElasticsearchConfig{Addresses: []string{addr}, IndexPrefix: prefix, BulkBatchSize: 100},
		Keycloak:      configs.KeycloakConfig{URL: "http://unused", Realm: "r", DevBypassAuth: true},
		Genomics:      configs.GenomicsConfig{URL: genomicsStub(t).URL, CacheTTL: time.Minute},
		Data:          configs.DataConfig{Dir: dir, ImageDir: dir, CommunitySubdir: "community", MaxUploadBytes: 10 << 20},
		GO:            configs.GOConfig{TargetSpecies: "tcas", TargetTaxon: "7070"},
	}
	router, err := app.NewRouter(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	// Elasticsearch refuses DELETE with a wildcard by default, so delete the
	// test indices by name.
	t.Cleanup(func() {
		es, err := esx.New([]string{addr})
		if err != nil {
			return
		}
		names, _ := es.IndexNames(context.Background(), prefix+"-*")
		for _, name := range names {
			req, _ := http.NewRequest(http.MethodDelete, addr+"/"+name, nil)
			if resp, err := http.DefaultClient.Do(req); err == nil {
				_ = resp.Body.Close()
			}
		}
	})
	return &env{t: t, router: router}
}

// token is an unsigned JWT; the test config bypasses signature checks.
func token() string {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	return enc(`{"alg":"none"}`) + "." + enc(`{"email":"tester@example.org"}`) + "."
}

func (e *env) do(method, path string, body io.Reader, contentType string, auth bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if auth {
		req.Header.Set("Authorization", "Bearer "+token())
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w
}

func (e *env) json(method, path string, v any, auth bool) *httptest.ResponseRecorder {
	var body io.Reader
	if v != nil {
		b, _ := json.Marshal(v)
		body = bytes.NewReader(b)
	}
	return e.do(method, path, body, "application/json", auth)
}

func (e *env) want(w *httptest.ResponseRecorder, status int) *httptest.ResponseRecorder {
	e.t.Helper()
	if w.Code != status {
		e.t.Fatalf("status %d, want %d: %s", w.Code, status, w.Body.String())
	}
	return w
}

func decode[T any](e *env, w *httptest.ResponseRecorder) T {
	e.t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		e.t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	return v
}

func pngBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 99, 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// multipartBody builds a form with a JSON "phenotype" part and image files.
func multipartBody(phenotype any, images ...[]byte) (*bytes.Buffer, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if phenotype != nil {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="phenotype"`)
		h.Set("Content-Type", "application/json")
		part, _ := mw.CreatePart(h)
		_ = json.NewEncoder(part).Encode(phenotype)
	}
	for i, img := range images {
		part, _ := mw.CreateFormFile("images", fmt.Sprintf("img%d.png", i))
		_, _ = part.Write(img)
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func samplePhenotype(gene, desc string) map[string]any {
	return map[string]any{
		"gene": gene, "concentration": 0.5, "injectedStage": "L1", "injectedStrain": "Ga-2",
		"reference":   map[string]any{"type": "LAB", "value": "Gregor Bucher"},
		"description": desc, "structures": []map[string]any{{"termName": "head"}},
		"penetrance": 0.6,
	}
}

func TestHealthAndVersions(t *testing.T) {
	e := setup(t)
	e.want(e.do("GET", "/health", nil, "", false), 200)
	e.want(e.do("GET", "/phenotypes/by-gene/G1", nil, "", false), 200)
	e.want(e.do("GET", "/phenotypes/by-gene/G1?version=Release%202", nil, "", false), 200)
	w := e.want(e.do("GET", "/phenotypes/by-gene/G1?version=nope", nil, "", false), 400)
	if !strings.Contains(w.Body.String(), "unknown version") {
		t.Errorf("body: %s", w.Body.String())
	}
	e.want(e.do("GET", "/docs/openapi.yaml", nil, "", false), 200)
}

func TestPhenotypeLifecycleAndVersions(t *testing.T) {
	e := setup(t)

	// Create with an image.
	body, ct := multipartBody(samplePhenotype("TC001", "head size decreased"), pngBytes(40, 30))
	w := e.want(e.do("POST", "/phenotypes", body, ct, false), 200)
	created := decode[map[string]any](e, w)
	id, _ := created["id"].(string)
	if id == "" || created["createdAt"] == nil {
		t.Fatalf("no id/createdAt: %v", created)
	}
	if _, has := created["gene"]; has {
		t.Errorf("stored phenotypes must not carry the gene: %v", created)
	}
	images, _ := created["images"].([]any)
	if len(images) != 1 {
		t.Fatalf("expected one image in the response: %v", created)
	}
	imageID := images[0].(map[string]any)["id"].(string)

	// Validation.
	for name, mutate := range map[string]func(map[string]any){
		"no gene":          func(p map[string]any) { delete(p, "gene") },
		"no penetrance":    func(p map[string]any) { delete(p, "penetrance") },
		"empty structures": func(p map[string]any) { p["structures"] = []any{} },
		"client-set id":    func(p map[string]any) { p["id"] = "x" },
	} {
		p := samplePhenotype("TC001", "x")
		mutate(p)
		b, c := multipartBody(p)
		e.want(e.do("POST", "/phenotypes", b, c, false), 400)
		_ = name
	}
	b, c := multipartBody(samplePhenotype("TC001", "x"), []byte("not an image"))
	e.want(e.do("POST", "/phenotypes", b, c, false), 400)

	// Read back by gene, with image metadata.
	list := decode[[]map[string]any](e, e.want(e.do("GET", "/phenotypes/by-gene/TC001", nil, "", false), 200))
	if len(list) != 1 || list[0]["id"] != id {
		t.Fatalf("by-gene: %v", list)
	}
	if imgs, _ := list[0]["images"].([]any); len(imgs) != 1 {
		t.Errorf("by-gene should include image metadata: %v", list[0])
	}

	// Search finds it, honours penetrance, supports operators.
	search := func(q string, extra string) map[string]any {
		return decode[map[string]any](e, e.want(e.do("GET", "/phenotype-groups/search?query="+strings.ReplaceAll(q, " ", "%20")+extra, nil, "", false), 200))
	}
	if r := search("head", ""); r["total"].(float64) != 1 {
		t.Errorf("search head: %v", r)
	}
	if r := search("head AND NOT size", ""); r["total"].(float64) != 0 {
		t.Errorf("search head AND NOT size: %v", r)
	}
	if r := search("leg OR size", ""); r["total"].(float64) != 1 {
		t.Errorf("search leg OR size: %v", r)
	}
	if r := search("head", "&penetrance=0.9"); r["total"].(float64) != 0 {
		t.Errorf("penetrance filter: %v", r)
	}
	data := search("head", "")["data"].([]any)
	g := data[0].(map[string]any)
	if g["gene"] != "TC001" || len(g["phenotypes"].([]any)) != 1 {
		t.Errorf("search hit: %v", g)
	}
	e.want(e.do("GET", "/phenotype-groups/search?query=(head", nil, "", false), 400)
	e.want(e.do("GET", "/phenotype-groups/search?query=", nil, "", false), 400)

	// A second phenotype for the same gene lands in the same group.
	b, c = multipartBody(samplePhenotype("TC001", "leg shortened"))
	e.want(e.do("POST", "/phenotypes", b, c, false), 200)
	if list := decode[[]map[string]any](e, e.want(e.do("GET", "/phenotypes/by-gene/TC001", nil, "", false), 200)); len(list) != 2 {
		t.Errorf("want 2 phenotypes, got %d", len(list))
	}

	// A NOT query matches a gene whose phenotypes all fail the phrase. Such a
	// group has no inner hits, and must still carry an empty list rather than
	// no "phenotypes" field.
	wing := samplePhenotype("TC002", "wing blistered")
	wing["structures"] = []map[string]any{{"termName": "wing"}}
	b, c = multipartBody(wing)
	e.want(e.do("POST", "/phenotypes", b, c, false), 200)
	notHead := search("NOT head", "")
	if notHead["total"].(float64) != 1 {
		t.Fatalf("NOT head: %v", notHead)
	}
	group := notHead["data"].([]any)[0].(map[string]any)
	if group["gene"] != "TC002" {
		t.Errorf("NOT head gene: %v", group)
	}
	if ps, ok := group["phenotypes"].([]any); !ok || len(ps) != 0 {
		t.Errorf("phenotypes of a NOT hit must be an empty list, got %v", group["phenotypes"])
	}

	// Another data version is a separate index.
	other := decode[[]any](e, e.want(e.do("GET", "/phenotypes/by-gene/TC001?version=Release%202", nil, "", false), 200))
	if len(other) != 0 {
		t.Errorf("version isolation broken: %v", other)
	}

	// The pending community image: anonymous 403, authenticated 200.
	e.want(e.do("GET", "/images/"+imageID, nil, "", false), 403)
	e.want(e.do("GET", "/images/"+imageID+"?h=25", nil, "", true), 200)

	// Delete needs a token, removes the phenotype and its image.
	e.want(e.do("DELETE", "/phenotypes/"+id, nil, "", false), 401)
	e.want(e.do("DELETE", "/phenotypes/"+id, nil, "", true), 204)
	if list := decode[[]map[string]any](e, e.want(e.do("GET", "/phenotypes/by-gene/TC001", nil, "", false), 200)); len(list) != 1 {
		t.Errorf("after delete want 1 phenotype, got %d", len(list))
	}
	e.want(e.do("GET", "/images/"+imageID, nil, "", true), 404)
}

func TestImages(t *testing.T) {
	e := setup(t)
	b, ct := multipartBody(nil, pngBytes(300, 250), pngBytes(10, 10))
	up := decode[[]map[string]any](e, e.want(e.do("POST", "/images", b, ct, false), 200))
	if len(up) != 2 || up[0]["status"] != "PENDING" {
		t.Fatalf("upload: %v", up)
	}
	id := up[0]["id"].(string)

	b, ct = multipartBody(nil)
	e.want(e.do("POST", "/images", b, ct, false), 400)

	pending := decode[[]map[string]any](e, e.want(e.do("GET", "/image-metadata/pending", nil, "", false), 200))
	if len(pending) != 2 {
		t.Errorf("pending: %v", pending)
	}
	meta := decode[[]map[string]any](e, e.json("POST", "/image-metadata/get", []string{id, "nope"}, false))
	if len(meta) != 1 || meta[0]["id"] != id {
		t.Errorf("metadata: %v", meta)
	}
	e.want(e.json("POST", "/image-metadata/get", []string{}, false), 400)

	e.want(e.json("POST", "/image-metadata/approve", []string{id}, false), 401)
	e.want(e.json("POST", "/image-metadata/approve", []string{id}, true), 204)

	// Approved: anonymous may read it, as a JPEG, at a bounded set of heights.
	w := e.want(e.do("GET", "/images/"+id+"?h=100", nil, "", false), 200)
	if ct := w.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("content type %q", ct)
	}
	if !strings.Contains(w.Header().Get("Cache-Control"), "max-age=864000") {
		t.Errorf("cache control %q", w.Header().Get("Cache-Control"))
	}
	e.want(e.do("GET", "/images/"+id+"?h=99", nil, "", false), 400)
	e.want(e.do("GET", "/images/missing", nil, "", false), 404)
	if got := len(decode[[]any](e, e.want(e.do("GET", "/image-metadata/pending", nil, "", false), 200))); got != 1 {
		t.Errorf("pending after approve: %d", got)
	}

	e.want(e.json("POST", "/image-metadata/reject", []string{id}, false), 401)
	e.want(e.json("POST", "/image-metadata/reject", []string{id}, true), 204)
	e.want(e.do("GET", "/images/"+id, nil, "", true), 404)

	// A malformed token is a 401 even where auth is optional.
	req := httptest.NewRequest("GET", "/images/"+id, nil)
	req.Header.Set("Authorization", "Bearer garbage")
	w2 := httptest.NewRecorder()
	e.router.ServeHTTP(w2, req)
	if w2.Code != 401 {
		t.Errorf("garbage token: %d", w2.Code)
	}
}

func TestGOAnnotations(t *testing.T) {
	e := setup(t)
	ann := map[string]any{
		"gene": "TC009", "term": map[string]any{"id": "GO:0007411", "name": "axon guidance", "aspect": "P"},
		"geneProduct": "gene", "evidence": "IMP", "reference": "PMID:1", "lab": "Bucher",
	}
	created := decode[map[string]any](e, e.want(e.json("POST", "/go-annotations/unreviewed", ann, false), 200))
	id, _ := created["id"].(string)
	if id == "" || created["status"] != "UNREVIEWED" || created["taxon"] != "taxon:7070" || len(fmt.Sprint(created["date"])) != 8 {
		t.Fatalf("created: %v", created)
	}
	bad := map[string]any{"gene": "x"}
	e.want(e.json("POST", "/go-annotations/unreviewed", bad, false), 400)

	byGenes := decode[[]map[string]any](e, e.want(e.do("GET", "/go-annotations/by-genes/TC009,TC010", nil, "", false), 200))
	if len(byGenes) != 1 || byGenes[0]["id"] != id {
		t.Errorf("by-genes: %v", byGenes)
	}
	review := decode[[]map[string]any](e, e.want(e.do("GET", "/go-annotations/for-internal-review", nil, "", false), 200))
	if len(review) != 1 {
		t.Errorf("for-internal-review: %v", review)
	}

	// Updates need a token; INTERNAL ones feed the official submission.
	patch := []map[string]any{{"id": id, "status": "INTERNAL"}}
	e.want(e.json("PUT", "/go-annotations", patch, false), 401)
	e.want(e.json("PUT", "/go-annotations", patch, true), 204)
	e.want(e.json("PUT", "/go-annotations", []map[string]any{}, true), 400)
	e.want(e.json("PUT", "/go-annotations", []map[string]any{{"status": "INTERNAL"}}, true), 400)
	if review := decode[[]any](e, e.want(e.do("GET", "/go-annotations/for-internal-review", nil, "", false), 200)); len(review) != 0 {
		t.Errorf("review should be empty: %v", review)
	}
	gaf := e.want(e.do("GET", "/go-annotations/for-official-submission", nil, "", false), 200).Body.String()
	lines := strings.Split(strings.TrimRight(gaf, "\n"), "\n")
	if len(lines) != 5 || !strings.HasPrefix(lines[0], "!gaf-version: 2.1") || !strings.Contains(lines[4], "TC009") || !strings.Contains(lines[4], "GO:0007411") {
		t.Errorf("GAF:\n%s", gaf)
	}
	if got := strings.Count(lines[4], "\t"); got != 16 {
		t.Errorf("GAF data line has %d tabs, want 16", got)
	}
	// The update kept the other fields.
	got := decode[[]map[string]any](e, e.want(e.do("GET", "/go-annotations/by-genes/TC009", nil, "", false), 200))
	if got[0]["lab"] != "Bucher" || got[0]["status"] != "INTERNAL" {
		t.Errorf("after patch: %v", got[0])
	}

	e.want(e.json("PUT", "/go-annotations/", []map[string]any{{"id": id, "status": "TO_BE_DELETED"}}, true), 204)
	if got := decode[[]any](e, e.want(e.do("GET", "/go-annotations/by-genes/TC009", nil, "", false), 200)); len(got) != 0 {
		t.Errorf("not deleted: %v", got)
	}
}

func TestPublicationsAndLethality(t *testing.T) {
	e := setup(t)
	pub := map[string]any{
		"doi": "10.1/x", "gene": "TC001", "authors": []map[string]any{{"firstName": "A", "lastName": "B"}},
		"title": "T", "abstract": "A", "reference": "R", "year": 2020,
	}
	created := decode[map[string]any](e, e.want(e.json("POST", "/publications", pub, false), 200))
	id := created["id"].(string)
	if id == "" {
		t.Fatal("no id")
	}
	w := e.want(e.json("POST", "/publications", pub, false), 400)
	if !strings.Contains(w.Body.String(), "DOI already exists") {
		t.Errorf("duplicate: %s", w.Body.String())
	}
	future := map[string]any{}
	for k, v := range pub {
		future[k] = v
	}
	future["doi"], future["year"] = "10.1/y", 3000
	e.want(e.json("POST", "/publications", future, false), 400)
	delete(future, "year")
	e.want(e.json("POST", "/publications", future, false), 400)

	got := decode[map[string]any](e, e.want(e.do("GET", "/publications/"+id, nil, "", false), 200))
	if got["abstract"] != "A" || got["id"] != id {
		t.Errorf("get: %v", got)
	}
	if list := decode[[]any](e, e.want(e.do("GET", "/publications/by-gene/TC001", nil, "", false), 200)); len(list) != 1 {
		t.Errorf("by-gene: %v", list)
	}
	if list := decode[[]any](e, e.want(e.do("GET", "/publications/by-gene/none", nil, "", false), 200)); len(list) != 0 {
		t.Errorf("by-gene none: %v", list)
	}
	e.want(e.do("GET", "/publications/missing", nil, "", false), 404)
	e.want(e.do("DELETE", "/publications/"+id, nil, "", false), 401)
	e.want(e.do("DELETE", "/publications/"+id, nil, "", true), 204)
	e.want(e.do("GET", "/publications/"+id, nil, "", false), 404)

	l := decode[map[string]float64](e, e.want(e.do("GET", "/lethality/iB_00002", nil, "", false), 200))
	if l["dali11"] != -1 || l["dali22"] != -1 || l["dapi11"] != -1 {
		t.Errorf("unknown lethality: %v", l)
	}
}

package SpectralSpy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
	"github.com/gin-gonic/gin"
)

func TestIdentify_HTTPContract(t *testing.T) {
	router, db := setupTestRouter(t)
	defer db.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/identify", bytes.NewBufferString(`{"fingerprints":[{"hash":"101","anchor_time":0}]}`))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"song_id", "confidence", "time_offset", "diagnostics"} {
		if _, ok := body[key]; !ok {
			t.Fatalf("missing response field %s", key)
		}
	}
	if len(body) != 4 {
		t.Fatalf("HTTP response shape changed: %s", response.Body.String())
	}
	var diag map[string]json.RawMessage
	if err := json.Unmarshal(body["diagnostics"], &diag); err != nil {
		t.Fatal(err)
	}
	keys := []string{"match_score", "query_hashes", "unique_db_hashes", "decode_time_ms", "extract_time_ms", "db_query_time_ms", "stream_time_ms", "match_time_ms", "total_time_ms"}
	for _, key := range keys {
		if _, ok := diag[key]; !ok {
			t.Fatalf("missing diagnostics field %s", key)
		}
	}
	if len(diag) != len(keys) {
		t.Fatal("diagnostic shape changed")
	}
}

func TestIdentify_AlignedEvidenceAndDuplicateScore(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	for _, statement := range []string{
		`INSERT INTO audio_hashes VALUES(1,'A',0),(2,'A',2048),(3,'A',4096),(1,'B',0),(2,'B',0)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	query := []fingerprint.Fingerprint{{Hash: 1}, {Hash: 2}, {Hash: 3}, {Hash: 2}}
	result, err := Identify(context.Background(), db, nil, query)
	if err != nil {
		t.Fatal(err)
	}
	if result.SongID != "B" || result.Diagnostics.MatchScore != 2 || result.Confidence != 2 || result.Diagnostics.QueryHashes != 4 {
		t.Fatalf("incorrect HTTP projection: %+v", result)
	}
}

func TestIdentify_LookupAcrossBatchBoundaries(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO audio_hashes VALUES(1,'batch',0),(901,'batch',0),(1801,'batch',0)`); err != nil {
		t.Fatal(err)
	}
	query := make([]fingerprint.Fingerprint, 1801)
	for i := range query {
		query[i].Hash = uint64(i + 1)
	}
	result, err := Identify(context.Background(), db, nil, query)
	if err != nil {
		t.Fatal(err)
	}
	if result.SongID != "batch" || result.Diagnostics.MatchScore != 3 || result.Diagnostics.UniqueDBHashes != 3 {
		t.Fatalf("batch lost matches: %+v", result)
	}
}

func TestIdentifier_CustomPolicyMapsToExistingNoMatch(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO audio_hashes VALUES(1,'A',0),(1,'B',0)`); err != nil {
		t.Fatal(err)
	}
	config := matching.DefaultConfig()
	config.MinConfidence = 1.1
	matcher, err := matching.New(config)
	if err != nil {
		t.Fatal(err)
	}
	identifier := NewIdentifier(db, matcher, nil)
	router := gin.New()
	router.POST("/identify", identifier.Handler())
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/identify", bytes.NewBufferString(`{"fingerprints":[{"hash":"1","anchor_time":0}]}`))
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound || response.Body.String() != `{"error":"No matching song found"}` {
		t.Fatalf("error contract changed: %d %s", response.Code, response.Body.String())
	}
}

func TestIdentify_ValidationAndCancellation(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Identify(ctx, db, nil, []fingerprint.Fingerprint{{Hash: 1}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	for _, anchor := range []float64{-1, math.NaN(), math.Inf(1)} {
		if _, err := Identify(context.Background(), db, nil, []fingerprint.Fingerprint{{Hash: 1, AnchorTime: anchor}}); !errors.Is(err, matching.ErrInvalidQuery) {
			t.Fatalf("invalid anchor accepted: %v", err)
		}
	}
	router := gin.New()
	router.POST("/identify", NewIdentifyHandler(db, nil))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/identify", bytes.NewBufferString(`{"fingerprints":[{"hash":"1","anchor_time":-1}]}`)))
	if response.Code != http.StatusBadRequest || response.Body.String() != `{"error":"Invalid fingerprints"}` {
		t.Fatalf("invalid query leaked: %d %s", response.Code, response.Body.String())
	}
}

func TestIdentifier_RejectsNondefaultCatalogProfile(t *testing.T) {
	config := fingerprint.DefaultConfig()
	config.HopSize /= 2
	engine, err := fingerprint.New(config)
	if err != nil {
		t.Fatal(err)
	}
	mc := matching.DefaultConfig()
	mc.Profile = engine.Profile()
	matcher, err := matching.New(mc)
	if err != nil {
		t.Fatal(err)
	}
	// No database should be queried when the extraction profile is unsupported.
	_, err = NewIdentifier(nil, matcher, nil).Identify(context.Background(), []fingerprint.Fingerprint{{Hash: 1}})
	if !errors.Is(err, matching.ErrIncompatibleProfile) {
		t.Fatalf("unsupported catalog profile accepted: %v", err)
	}
}

func TestIdentify_DatabaseFailuresAreNotPartialSuccess(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO audio_hashes VALUES(1,'good',0),(1,NULL,0)`); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/identify", NewIdentifyHandler(db, nil))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/identify", bytes.NewBufferString(`{"fingerprints":[{"hash":"1","anchor_time":0}]}`)))
	if response.Code != http.StatusInternalServerError || response.Body.String() != `{"error":"Internal server error"}` {
		t.Fatalf("partial success or database detail leaked: %d %s", response.Code, response.Body.String())
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Identify(context.Background(), db, nil, []fingerprint.Fingerprint{{Hash: 1}}); err == nil {
		t.Fatal("closed database accepted")
	}
}

func TestProcessSamples_CancellationDoesNotWrite(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := processSamples(ctx, db, "cancelled", t.TempDir(), make([]float64, 44100)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audio_hashes`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("cancelled extraction wrote fingerprints")
	}
}

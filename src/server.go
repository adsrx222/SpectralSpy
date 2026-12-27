package SpectralSpy

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/adsrx222/SpectralSpy/fingerprint"
	"github.com/adsrx222/SpectralSpy/matching"
	"github.com/gin-gonic/gin"
)

const MAX_REQUEST_LENGTH = 500000

var (
	ErrNoFingerprints      = errors.New("no fingerprints provided")
	ErrTooManyFingerprints = errors.New("too many fingerprints")
	ErrNoMatch             = errors.New("no matching song found")
)

type IdentifyRequest struct {
	Fingerprints []fingerprint.Fingerprint `json:"fingerprints"`
}

type Diagnostics struct {
	MatchScore     float64 `json:"match_score"`
	QueryHashes    int     `json:"query_hashes"`
	UniqueDBHashes int     `json:"unique_db_hashes"`
	DecodeTimeMs   int64   `json:"decode_time_ms"`
	ExtractTimeMs  int64   `json:"extract_time_ms"`
	DBQueryTimeMs  int64   `json:"db_query_time_ms"`
	StreamTimeMs   int64   `json:"stream_time_ms"`
	MatchTimeMs    int64   `json:"match_time_ms"`
	TotalTimeMs    int64   `json:"total_time_ms"`
}

type IdentifyResponse struct {
	SongID      string      `json:"song_id"`
	Confidence  float64     `json:"confidence"`
	TimeOffset  float64     `json:"time_offset"`
	Diagnostics Diagnostics `json:"diagnostics"`
}

type APIError struct {
	Error   string `json:"error"`
	Details string `json:"details,omitempty"`
}

// Identifier coordinates SQLite lookup and matching. It owns no connections and
// does not close db. Matcher and logger may be nil to select their defaults.
type Identifier struct {
	db      *sql.DB
	matcher *matching.Matcher
	logger  *slog.Logger
}

func NewIdentifier(db *sql.DB, matcher *matching.Matcher, logger *slog.Logger) *Identifier {
	if matcher == nil {
		matcher = matching.Default()
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Identifier{db: db, matcher: matcher, logger: logger}
}

// Identify preserves the original application entry point with default matching.
func Identify(ctx context.Context, db *sql.DB, logger *slog.Logger, fps []fingerprint.Fingerprint) (IdentifyResponse, error) {
	return NewIdentifier(db, nil, logger).Identify(ctx, fps)
}

func (i *Identifier) Identify(ctx context.Context, fps []fingerprint.Fingerprint) (IdentifyResponse, error) {
	if len(fps) == 0 {
		return IdentifyResponse{}, ErrNoFingerprints
	}
	if len(fps) > MAX_REQUEST_LENGTH {
		return IdentifyResponse{}, fmt.Errorf("%w: maximum %d fingerprints allowed", ErrTooManyFingerprints, MAX_REQUEST_LENGTH)
	}
	if err := ctx.Err(); err != nil {
		return IdentifyResponse{}, err
	}
	// This legacy schema stores no extraction metadata and ingestion uses the
	// default engine. Custom acceptance policies are supported, custom profiles
	// require a catalog adapter that records provenance.
	if err := i.matcher.CheckProfile(fingerprint.Default().Profile()); err != nil {
		return IdentifyResponse{}, err
	}
	if i.db == nil {
		return IdentifyResponse{}, errors.New("database is nil")
	}
	t := time.Now()
	seen := make(map[uint64]struct{}, len(fps))
	hashes := make([]uint64, 0, len(fps))
	for _, fp := range fps {
		if _, exists := seen[fp.Hash]; !exists {
			seen[fp.Hash] = struct{}{}
			hashes = append(hashes, fp.Hash)
		}
	}
	extractDuration := time.Since(t)
	occurrences, timing, err := lookupOccurrences(ctx, i.db, hashes)
	if err != nil {
		return IdentifyResponse{}, err
	}
	t = time.Now()
	result, err := i.matcher.Match(ctx, fps, occurrences)
	if err != nil {
		return IdentifyResponse{}, err
	}
	if result.Decision != matching.Matched {
		return IdentifyResponse{}, ErrNoMatch
	}
	matchDuration := time.Since(t)
	response := IdentifyResponse{
		SongID: result.Best.SongID, Confidence: result.Confidence, TimeOffset: result.Best.TimeOffset,
		Diagnostics: Diagnostics{
			MatchScore: result.Best.Score, QueryHashes: len(fps), UniqueDBHashes: len(occurrences),
			ExtractTimeMs: extractDuration.Milliseconds(), DBQueryTimeMs: timing.query.Milliseconds(),
			StreamTimeMs: timing.stream.Milliseconds(), MatchTimeMs: matchDuration.Milliseconds(),
		},
	}
	i.logger.Info("Identify completed", "song_id", response.SongID, "match_score", response.Diagnostics.MatchScore,
		"match_offset_sec", response.TimeOffset, "confidence", response.Confidence, "query_hashes", len(fps),
		"unique_db_hashes", len(occurrences), "timing_extract_ms", response.Diagnostics.ExtractTimeMs,
		"timing_db_query_ms", response.Diagnostics.DBQueryTimeMs, "timing_stream_ms", response.Diagnostics.StreamTimeMs,
		"timing_match_ms", response.Diagnostics.MatchTimeMs)
	return response, nil
}

func NewIdentifyHandler(db *sql.DB, logger *slog.Logger) gin.HandlerFunc {
	return NewIdentifier(db, nil, logger).Handler()
}

func (i *Identifier) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		t := time.Now()
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2*1024*1024)
		var req IdentifyRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			respondError(c, http.StatusBadRequest, "Invalid JSON payload")
			return
		}
		decodeDuration := time.Since(t)
		response, err := i.Identify(c.Request.Context(), req.Fingerprints)
		if err != nil {
			if status, _ := identifyErrorResponse(err); status == http.StatusInternalServerError {
				i.logger.Error("Identify failed", "err", err)
			}
			RespondIdentifyError(c, err)
			return
		}
		response.Diagnostics.DecodeTimeMs = decodeDuration.Milliseconds()
		response.Diagnostics.TotalTimeMs = time.Since(t).Milliseconds()
		c.JSON(http.StatusOK, response)
	}
}

func RespondIdentifyError(c *gin.Context, err error) {
	status, message := identifyErrorResponse(err)
	respondError(c, status, message)
}

func identifyErrorResponse(err error) (int, string) {
	switch {
	case errors.Is(err, ErrNoFingerprints):
		return http.StatusBadRequest, "No fingerprints provided"
	case errors.Is(err, ErrTooManyFingerprints):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, matching.ErrInvalidQuery):
		return http.StatusBadRequest, "Invalid fingerprints"
	case errors.Is(err, ErrNoMatch):
		return http.StatusNotFound, "No matching song found"
	default:
		return http.StatusInternalServerError, "Internal server error"
	}
}

func respondError(c *gin.Context, status int, message string) {
	c.JSON(status, APIError{Error: message})
}

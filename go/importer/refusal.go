package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
)

// The refusal codes, each an enumerated reason a /healthz answer and a log line may carry.
const (
	CodeSourceMissing = "source_missing"
	CodeSourceChanged = "source_changed"
	CodeSourceUnknown = "source_unknown"
	CodeIntegrity     = "integrity"
	CodeLowDisk       = "low_disk"
	CodeCheckFailed   = "check_failed"
	CodeCrashedTwice  = "crashed_twice"
	CodeNoImporter    = "no_importer"
	// CodeDirectoryUnavailable is a directory that could not answer the pre-flight: the next start tries again.
	CodeDirectoryUnavailable = "directory_unavailable"
	// CodeDirectoryMismatch is an imported directory user the directory does not give the role the source implied.
	CodeDirectoryMismatch = "directory_mismatch"
)

// codes maps each code to whether the next start tries the import again.
var codes = map[string]bool{
	CodeSourceMissing: false, CodeSourceChanged: false, CodeSourceUnknown: false, CodeIntegrity: false,
	CodeLowDisk: true, CodeCheckFailed: false, CodeCrashedTwice: false, CodeNoImporter: false,
	CodeDirectoryUnavailable: true, CodeDirectoryMismatch: false,
}

// Refusal is a refused import. The process stays up and serves only Handler; the code is all it reports. Counts, when
// set, are counts the log line carries beside the code, never an id or a name.
type Refusal struct {
	Code   string
	Counts Counts
}

func (r *Refusal) Error() string { return "importer: the import is refused: " + r.Code }

// Retryable reports whether the next start tries the import again rather than refusing at once.
func (r *Refusal) Retryable() bool { return codes[r.Code] }

// Handler answers GET /healthz with 503 and the code, and 404 to anything else.
func (r *Refusal) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(struct {
			Status string `json:"status"`
			Reason string `json:"reason"`
		}{"unavailable", r.Code})
	})
	return mux
}

// refusal returns err's own Refusal when it carries a known code, else a Refusal with code.
func refusal(err error, code string) *Refusal {
	var r *Refusal
	if errors.As(err, &r) {
		if _, known := codes[r.Code]; known {
			return r
		}
	}
	return &Refusal{Code: code}
}

// NoSource is the tenant-owned stub's Source: it imports nothing and refuses with no_importer.
type NoSource struct{}

var errNoImporter = &Refusal{Code: CodeNoImporter}

func (NoSource) Identify(context.Context, *sql.DB) (SourceID, error) {
	return SourceID{}, errNoImporter
}

func (NoSource) PreFlight(context.Context, *sql.DB) ([]Problem, error) { return nil, errNoImporter }

func (NoSource) Import(context.Context, *sql.Tx, *sql.DB) error { return errNoImporter }

func (NoSource) Check(context.Context, *sql.Tx, *sql.DB) (Counts, []Problem, error) {
	return nil, nil, errNoImporter
}

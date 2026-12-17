package rpc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/davcs86/homelab-tenant-kit/go/principal"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// idempotencyKeyHeader carries an outbox entry's key on a call to a replay-marked method.
const idempotencyKeyHeader = "Idempotency-Key"

// replayedHeader is set to "true" on the answer to a call whose key was seen: the stored answer, not a new one.
const replayedHeader = "x-replayed"

// replayRetention is how long a key's row is kept; older rows are deleted when a key is stored.
const replayRetention = 90 * 24 * time.Hour

// maxReplayResponse caps a stored answer, encoded; a larger one fails the call with internal.
const maxReplayResponse = 64 << 10

var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{22,64}$`)

// WithReplay has replay-marked methods honour the Idempotency-Key header, storing first answers in db's
// idempotency_keys, and lets every method call ReplayTx. Set it on the API's chain only.
func WithReplay(db *store.DB) Option { return func(c *chain) { c.replay = db } }

type replayStateKey struct{}

// replayState is one call's: key is empty for a call without the header.
type replayState struct {
	db        *store.DB
	now       func() time.Time
	prune     func(ctx context.Context, db *store.DB, cutoff int64) error
	log       *slog.Logger
	userID    string
	key       string
	procedure string
	hash      []byte
	used      bool
	replayed  bool
	// cause and causeErr explain an internal answer on the call's log line.
	cause    string
	causeErr error
}

// replayFor refuses the header where it is not honoured and returns the call's replay state, nil without WithReplay.
// On an OwnIdempotencyKey method the header is the handler's: left as sent, and the call is as one without it.
func (c *chain) replayFor(req connect.AnyRequest, rule MethodAccess, p principal.Principal) (*replayState, error) {
	keys, carried := req.Header()[http.CanonicalHeaderKey(idempotencyKeyHeader)]
	carried = carried && !rule.OwnIdempotencyKey
	if carried && (c.replay == nil || !rule.Replay || p.Kind != principal.User || !p.Session ||
		len(keys) != 1 || !idempotencyKeyPattern.MatchString(keys[0])) {
		return nil, Refuse(connect.CodeInvalidArgument, "idempotency_key_not_supported")
	}
	if c.replay == nil {
		return nil, nil
	}
	st := &replayState{db: c.replay, now: c.now, prune: c.prune, log: c.log, procedure: req.Spec().Procedure}
	if !carried {
		return st, nil
	}
	msg, _ := req.Any().(proto.Message)
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
	if err != nil {
		st.cause, st.causeErr = causeEncoding, err
		return st, connect.NewError(connect.CodeInternal, errors.New("internal error"))
	}
	sum := sha256.Sum256(b)
	st.userID, st.key, st.hash = p.UserID, keys[0], sum[:]
	return st, nil
}

// ReplayTx runs fn in a transaction on the store's writer and commits it. For a call carrying an Idempotency-Key, the
// key's row commits in the same transaction, and a repeat of the call returns the first answer without running fn.
// fn must have no effect outside tx, which would be repeated, and must neither commit nor roll back tx. Its error rolls
// back and is returned as is. A call carrying a key may use it once: a second use fails the call with internal.
func ReplayTx[T proto.Message](ctx context.Context, fn func(tx *sql.Tx) (T, error)) (T, error) {
	var zero T
	st, _ := ctx.Value(replayStateKey{}).(*replayState)
	if st == nil {
		return zero, connect.NewError(connect.CodeInternal, errors.New("rpc.ReplayTx needs the chain's rpc.WithReplay option"))
	}
	// A second keyed transaction would find the first's row and answer it without running fn.
	if st.used && st.key != "" {
		return zero, st.fail(ctx, causeUsedTwice, nil)
	}
	st.used = true
	tx, err := st.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return zero, st.fail(ctx, causeStore, err)
	}
	defer func() { _ = tx.Rollback() }()
	if st.key == "" {
		res, err := fn(tx)
		if err != nil {
			return zero, err
		}
		if err := tx.Commit(); err != nil {
			return zero, st.fail(ctx, causeStore, err)
		}
		return res, nil
	}

	now := st.now().Unix()
	cutoff := now - int64(replayRetention/time.Second)
	// Only this key's expired row: a broader delete here would hold row locks for the whole of fn.
	if _, err := tx.ExecContext(ctx, `DELETE FROM idempotency_keys WHERE user_id = $1 AND key = $2 AND created_at < $3`,
		st.userID, st.key, cutoff); err != nil {
		return zero, st.fail(ctx, causeStore, err)
	}
	var method string
	var hash, stored []byte
	err = tx.QueryRowContext(ctx, `SELECT method, request_hash, response FROM idempotency_keys WHERE user_id = $1 AND key = $2`,
		st.userID, st.key).Scan(&method, &hash, &stored)
	switch {
	case err == nil:
		if method != st.procedure || !bytes.Equal(hash, st.hash) {
			return zero, Refuse(connect.CodeFailedPrecondition, "idempotency_key_reused")
		}
		res := zero.ProtoReflect().New().Interface().(T)
		if err := proto.Unmarshal(stored, res); err != nil {
			return zero, st.fail(ctx, causeEncoding, err)
		}
		st.replayed = true
		return res, nil
	case !errors.Is(err, sql.ErrNoRows):
		return zero, st.fail(ctx, causeStore, err)
	}

	// The key is claimed before fn runs: a concurrent call with it waits here until this transaction ends.
	if _, err := tx.ExecContext(ctx, `INSERT INTO idempotency_keys (user_id, key, method, request_hash, response, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`, st.userID, st.key, st.procedure, st.hash, []byte{}, now); err != nil {
		if store.IsUniqueViolation(err) {
			return zero, connect.NewError(connect.CodeAborted, errors.New("the same key is being applied; retry"))
		}
		return zero, st.fail(ctx, causeStore, err)
	}
	res, err := fn(tx)
	if err != nil {
		return zero, err
	}
	b, err := proto.Marshal(res)
	if err != nil {
		return zero, st.fail(ctx, causeEncoding, err)
	}
	if len(b) > maxReplayResponse {
		return zero, st.fail(ctx, causeTooLarge, nil)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE idempotency_keys SET response = $1 WHERE user_id = $2 AND key = $3`,
		b, st.userID, st.key); err != nil {
		return zero, st.fail(ctx, causeStore, err)
	}
	if err := tx.Commit(); err != nil {
		return zero, st.fail(ctx, causeStore, err)
	}
	// Housekeeping, after the commit and outside the transaction: its failure must never fail the write.
	if err := st.prune(ctx, st.db, cutoff); err != nil {
		st.log.WarnContext(ctx, "replay prune failed", slog.String("procedure", st.procedure), slog.String("cause_error", err.Error()))
	}
	return res, nil
}

// pruneReplayKeys deletes the key rows created before cutoff, Unix seconds.
func pruneReplayKeys(ctx context.Context, db *store.DB, cutoff int64) error {
	_, err := db.Writer().ExecContext(ctx, `DELETE FROM idempotency_keys WHERE created_at < $1`, cutoff)
	return err
}

// The causes the call's log line carries for an internal answer.
const (
	causeStore     = "replay_store_failed"
	causeEncoding  = "replay_encoding_failed"
	causeTooLarge  = "replay_response_too_large"
	causeNotUsed   = "replay_tx_not_used"
	causeUsedTwice = "replay_tx_used_twice"
)

// fail answers a context that ended with its own code; otherwise it records cause, and err's text, for the call's log
// line and answers internal. err must never hold a header value, key or body.
func (st *replayState) fail(ctx context.Context, cause string, err error) error {
	switch ctxErr := ctx.Err(); {
	case errors.Is(ctxErr, context.DeadlineExceeded):
		return connect.NewError(connect.CodeDeadlineExceeded, ctxErr)
	case ctxErr != nil:
		return connect.NewError(connect.CodeCanceled, ctxErr)
	}
	st.cause, st.causeErr = cause, err
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

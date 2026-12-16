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
	log       *slog.Logger
	userID    string
	key       string
	procedure string
	hash      []byte
	used      bool
	replayed  bool
}

// replayFor refuses the header where it is not honoured and returns the call's replay state, nil without WithReplay.
func (c *chain) replayFor(req connect.AnyRequest, rule MethodAccess, p principal.Principal) (*replayState, error) {
	keys, carried := req.Header()[http.CanonicalHeaderKey(idempotencyKeyHeader)]
	if carried && (c.replay == nil || !rule.Replay || p.Kind != principal.User || !p.Session ||
		len(keys) != 1 || !idempotencyKeyPattern.MatchString(keys[0])) {
		return nil, Refuse(connect.CodeInvalidArgument, "idempotency_key_not_supported")
	}
	if c.replay == nil {
		return nil, nil
	}
	st := &replayState{db: c.replay, now: c.now, log: c.log, procedure: req.Spec().Procedure}
	if !carried {
		return st, nil
	}
	msg, _ := req.Any().(proto.Message)
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("internal error"))
	}
	sum := sha256.Sum256(b)
	st.userID, st.key, st.hash = p.UserID, keys[0], sum[:]
	return st, nil
}

// ReplayTx runs fn in a transaction on the store's writer and commits it. For a call carrying an Idempotency-Key, the
// key's row commits in the same transaction, and a repeat of the call returns the first answer without running fn.
// fn must have no effect outside tx: one would be repeated. Its error rolls back and is returned as is.
func ReplayTx[T proto.Message](ctx context.Context, fn func(tx *sql.Tx) (T, error)) (T, error) {
	var zero T
	st, _ := ctx.Value(replayStateKey{}).(*replayState)
	if st == nil {
		return zero, connect.NewError(connect.CodeInternal, errors.New("rpc.ReplayTx needs the chain's rpc.WithReplay option"))
	}
	st.used = true
	tx, err := st.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return zero, internalErr()
	}
	defer func() { _ = tx.Rollback() }()
	if st.key == "" {
		res, err := fn(tx)
		if err != nil {
			return zero, err
		}
		if err := tx.Commit(); err != nil {
			return zero, internalErr()
		}
		return res, nil
	}

	now := st.now().Unix()
	if _, err := tx.ExecContext(ctx, `DELETE FROM idempotency_keys WHERE created_at < $1`,
		now-int64(replayRetention/time.Second)); err != nil {
		return zero, internalErr()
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
			return zero, internalErr()
		}
		st.replayed = true
		return res, nil
	case !errors.Is(err, sql.ErrNoRows):
		return zero, internalErr()
	}

	// The key is claimed before fn runs: a concurrent call with it waits here until this transaction ends.
	if _, err := tx.ExecContext(ctx, `INSERT INTO idempotency_keys (user_id, key, method, request_hash, response, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`, st.userID, st.key, st.procedure, st.hash, []byte{}, now); err != nil {
		if store.IsUniqueViolation(err) {
			return zero, connect.NewError(connect.CodeAborted, errors.New("the same key is being applied; retry"))
		}
		return zero, internalErr()
	}
	res, err := fn(tx)
	if err != nil {
		return zero, err
	}
	b, err := proto.Marshal(res)
	if err != nil {
		return zero, internalErr()
	}
	if len(b) > maxReplayResponse {
		st.log.ErrorContext(ctx, "replay response over 64 KiB", slog.String("procedure", st.procedure), slog.Int("bytes", len(b)))
		return zero, internalErr()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE idempotency_keys SET response = $1 WHERE user_id = $2 AND key = $3`,
		b, st.userID, st.key); err != nil {
		return zero, internalErr()
	}
	if err := tx.Commit(); err != nil {
		return zero, internalErr()
	}
	return res, nil
}

func internalErr() error { return connect.NewError(connect.CodeInternal, errors.New("internal error")) }

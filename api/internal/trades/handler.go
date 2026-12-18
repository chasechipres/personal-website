package trades

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/chasechipres/personal-website/api/internal/httpx"
)

// MaxBody caps a request body. One trade is a few hundred bytes.
const MaxBody = 16 << 10

// Notifier hears about each newly stored trade (not replays of one already stored). It runs after
// the trade is committed, so a failure is logged and the request still succeeds.
type Notifier interface {
	TradeStored(ctx context.Context, id int64, t Trade) error
}

// Handler serves POST /api/ingest/trades. token is the shared secret fine-print sends as
// "Authorization: Bearer <token>"; an empty token turns ingestion off. notify may be nil.
func Handler(store Store, token string, log *slog.Logger, now func() time.Time, notify Notifier) http.Handler {
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			httpx.WriteError(w, http.StatusServiceUnavailable, "ingestion is turned off")
			return
		}
		// Compare hashes in constant time so the check doesn't leak the token's length or prefix.
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		gotSum := sha256.Sum256([]byte(got))
		if !ok || subtle.ConstantTimeCompare(gotSum[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="ingest"`)
			httpx.WriteError(w, http.StatusUnauthorized, "missing or wrong bearer token")
			return
		}

		key := r.Header.Get("Idempotency-Key")
		if !ValidKey(key) {
			httpx.WriteError(w, http.StatusBadRequest, "Idempotency-Key header required: 1-128 letters, digits or ._:-")
			return
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			httpx.WriteError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
			return
		}

		var t Trade
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBody))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&t); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "body too large")
				return
			}
			httpx.WriteError(w, http.StatusBadRequest, "body must be one JSON trade object")
			return
		}
		if dec.Decode(&struct{}{}) != io.EOF {
			httpx.WriteError(w, http.StatusBadRequest, "body must be one JSON trade object")
			return
		}
		if err := t.Normalize(now()); err != nil {
			var ve *ValidationError
			if errors.As(err, &ve) {
				httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "invalid trade", "problems": ve.Problems})
				return
			}
			httpx.WriteError(w, http.StatusUnprocessableEntity, "invalid trade")
			return
		}

		receipt, created, err := store.Insert(r.Context(), key, t.Hash(), t)
		switch {
		case errors.Is(err, ErrKeyReused):
			httpx.WriteError(w, http.StatusUnprocessableEntity, ErrKeyReused.Error())
		case err != nil:
			log.ErrorContext(r.Context(), "store trade", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "could not store the trade")
		case created:
			log.InfoContext(r.Context(), "trade stored", "id", receipt.ID, "instrument", t.Instrument, "side", t.Side)
			if notify != nil {
				// Finish even if fine-print hangs up now: the trade is stored either way.
				nctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
				if err := notify.TradeStored(nctx, receipt.ID, t); err != nil {
					log.WarnContext(r.Context(), "notify new trade", "id", receipt.ID, "err", err)
				}
				cancel()
			}
			httpx.WriteJSON(w, http.StatusCreated, receipt)
		default:
			// A retry of a request that already succeeded gets the original response, marked as a replay.
			w.Header().Set("Idempotent-Replayed", "true")
			httpx.WriteJSON(w, http.StatusCreated, receipt)
		}
	})
}

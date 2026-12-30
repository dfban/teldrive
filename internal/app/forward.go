package app

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/tgdrive/teldrive/v2/internal/api"
	"github.com/tgdrive/teldrive/v2/internal/telegramstore"
)

// Browser-only extension. Clients supply file IDs, never Telegram message IDs.
func withChannelForwarding(h *api.Handler, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/forward-channel" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			http.Error(w, "method not allowed", 405)
			return
		}
		if r.Method == http.MethodPost && (r.Header.Get("X-Teldrive-Forward") != "1" || !isSameOriginBrowserRequest(r)) {
			http.Error(w, "forbidden", 403)
			return
		}
		cookie, err := r.Cookie(accessCookieName)
		if err != nil {
			http.Error(w, "login required", 401)
			return
		}
		ctx := r.Context()
		who, err := h.Auth.AuthenticateBearer(ctx, cookie.Value)
		if err != nil {
			http.Error(w, "login required", 401)
			return
		}
		account, ok := h.TelegramAccount.(*telegramstore.GotdAccount)
		if !ok {
			http.Error(w, "Telegram unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			targets, err := account.ForwardTargets(ctx, who.UserID)
			if err != nil {
				http.Error(w, "channel discovery failed", 502)
				return
			}
			_ = json.NewEncoder(w).Encode(targets)
			return
		}
		var in struct {
			FileIDs   []uuid.UUID
			FileID    uuid.UUID
			ChannelID int64
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&in) != nil || in.ChannelID <= 0 {
			http.Error(w, "invalid request", 400)
			return
		}
		if len(in.FileIDs) == 0 && in.FileID != uuid.Nil {
			in.FileIDs = []uuid.UUID{in.FileID}
		}
		if len(in.FileIDs) == 0 || len(in.FileIDs) > 1000 {
			http.Error(w, "invalid selection", 400)
			return
		}
		var parts []telegramstore.ForwardPart
		for _, id := range in.FileIDs {
			rows, err := h.Catalog.Parts(ctx, who.UserID, id)
			if err != nil || len(rows) == 0 {
				http.Error(w, "file unavailable", 404)
				return
			}
			for _, row := range rows {
				parts = append(parts, telegramstore.ForwardPart{ChannelID: row.ChannelID, MessageID: row.MessageID})
			}
		}
		sent, err := account.ForwardParts(ctx, who.UserID, in.ChannelID, parts)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
		}
		_ = json.NewEncoder(w).Encode(map[string]int{"sent": sent, "total": len(parts)})
	})
}

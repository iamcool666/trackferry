package api

import (
	"encoding/json"
	"net/http"

	"trackferry/internal/intent"
)

const voiceCommandsSetting = "voice_commands"

func (s *Server) voiceCommands(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		raw, err := s.Store.Setting(r.Context(), voiceCommandsSetting)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		groups := intent.DefaultVoiceCommands()
		if raw != "" {
			var saved []intent.VoiceCommandGroup
			if json.Unmarshal([]byte(raw), &saved) == nil {
				groups = intent.CleanVoiceCommands(saved)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
	case http.MethodPut:
		var req struct { Groups []intent.VoiceCommandGroup `json:"groups"` }
		if !readJSON(w, r, &req) { return }
		groups := intent.CleanVoiceCommands(req.Groups)
		data, err := json.Marshal(groups)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		if err := s.Store.SetSetting(r.Context(), voiceCommandsSetting, string(data)); err != nil {
			writeError(w, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

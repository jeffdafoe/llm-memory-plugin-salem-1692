package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// admin_settings.go — LLM-1666. The settings window of the game, for an admin of the village:
//
//	GET  /api/village/admin/settings   the pages of the window, and every setting
//	POST /api/village/admin/settings   {"key": ..., "value": ...} changes one
//
// Values are strings as in the setting table, as on the umbilical's settings/set, which has the
// same checks (writeSetting).

// SettingsDTO is the whole window.
type SettingsDTO struct {
	Sections []SettingSectionDTO `json:"sections"`
	// Settings has every setting, by key. Those of the sections are here too.
	Settings []SettingDTO `json:"settings"`
}

// SettingSectionDTO is a page: its settings by key, in their order.
type SettingSectionDTO struct {
	Name  string   `json:"name"`
	About string   `json:"about"`
	Keys  []string `json:"keys"`
}

// SettingDTO is one setting. Name, About, Unit, Per, Opposite, Long and Heading are as in
// sim.SettingAbout, and only the settings of the sections have them.
type SettingDTO struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Value    string `json:"value"`
	Default  string `json:"default"`
	Name     string `json:"name,omitempty"`
	About    string `json:"about,omitempty"`
	Unit     string `json:"unit,omitempty"`
	Per      int    `json:"per,omitempty"`
	Opposite bool   `json:"opposite,omitempty"`
	Long     bool   `json:"long,omitempty"`
	Heading  string `json:"heading,omitempty"`
	// Fixed: the window cannot change it.
	Fixed bool `json:"fixed,omitempty"`
	// TakesEffect is sim.SettingEffect: "immediately", "on_restart", "never", or "unaudited" when
	// nobody has looked.
	TakesEffect string `json:"takes_effect"`
}

// settingAbouts are the words by key.
var settingAbouts = func() map[string]sim.SettingAbout {
	out := map[string]sim.SettingAbout{}
	for _, section := range sim.SettingSections {
		for _, about := range section.Settings {
			out[about.Key] = about
		}
	}
	return out
}()

// SetSettingDefaults gives the value of each setting that has no row (pg.DefaultSettings).
func (s *Server) SetSettingDefaults(defaults map[string]string) { s.settingDefaults = defaults }

func (s *Server) settingDTO(ws *sim.WorldSettings, spec sim.SettingSpec) SettingDTO {
	about := settingAbouts[spec.Key]
	return SettingDTO{
		Key: spec.Key, Kind: string(spec.Kind), Value: spec.Read(ws), Default: s.settingDefaults[spec.Key],
		Name: about.Name, About: about.About, Unit: about.Unit, Per: about.Per, Opposite: about.Opposite, Long: about.Long, Heading: about.Heading,
		Fixed: about.Fixed || spec.Effect == sim.SettingEffectNever, TakesEffect: string(spec.Effect),
	}
}

func (s *Server) handleAdminSettings(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	res, err := s.world.SendContext(r.Context(), adminCommand(user.Username, func(world *sim.World) (any, error) {
		// The setting names the games in test, so only an admin who may open each of them hears of
		// it: another one is a player too, and is not to read of a game before it is open to them.
		hidden := func(key string) bool {
			return key == sim.TestGamesSettingKey && !sim.MayOpenEachTestGame(world.Settings.TestGames, user.Username)
		}
		out := SettingsDTO{}
		for _, section := range sim.SettingSections {
			keys := make([]string, 0, len(section.Settings))
			for _, about := range section.Settings {
				if !hidden(about.Key) {
					keys = append(keys, about.Key)
				}
			}
			out.Sections = append(out.Sections, SettingSectionDTO{Name: section.Name, About: section.About, Keys: keys})
		}
		for _, spec := range sim.SettingSpecs() {
			if !hidden(spec.Key) {
				out.Settings = append(out.Settings, s.settingDTO(&world.Settings, spec))
			}
		}
		return out, nil
	}))
	s.answerSettings(w, res, err)
}

func (s *Server) handleAdminSettingSet(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthError(w, "invalid")
		return
	}
	// Without a value it is not a change to an empty one: that would take the privacy policy away.
	var req struct {
		Key   string  `json:"key"`
		Value *string `json:"value"`
	}
	if !decodeUmbilicalBodyOf(w, r, &req, 6*sim.MaxPrivacyPolicyBytes+1024) {
		return
	}
	if req.Value == nil {
		writeError(w, http.StatusBadRequest, "value is required")
		return
	}
	req.Key = strings.TrimSpace(req.Key)
	res, err := s.world.SendContext(r.Context(), adminCommand(user.Username, func(world *sim.World) (any, error) {
		if settingAbouts[req.Key].Fixed {
			return nil, errors.New("this cannot change here")
		}
		var before string
		if spec, ok := sim.SettingSpecByKey(req.Key); ok {
			before = spec.Read(&world.Settings)
		}
		spec, err := s.writeSetting(world, req.Key, *req.Value)
		if err != nil {
			return nil, err
		}
		log.Printf("httpapi: admin %q changes the setting %s from %.80q to %.80q", user.Username, spec.Key, before, spec.Read(&world.Settings))
		return s.settingDTO(&world.Settings, spec), nil
	}))
	s.answerSettings(w, res, err)
}

func (s *Server) answerSettings(w http.ResponseWriter, res any, err error) {
	switch {
	case err == nil:
		writeJSON(w, res)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
	case errors.Is(err, errAdminForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, errNameIsFixed):
		writeError(w, http.StatusConflict, err.Error())
	default: // the text says what is wrong with the value
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

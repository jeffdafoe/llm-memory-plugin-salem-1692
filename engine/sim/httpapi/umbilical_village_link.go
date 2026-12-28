package httpapi

import (
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagelink"
)

// UmbilicalVillageLinkDTO is the GET /api/village/umbilical/village-link response
// (LLM-1543). Link is null in a village that is not connected to others.
type UmbilicalVillageLinkDTO struct {
	ContractVersion int                 `json:"contract_version"`
	Now             time.Time           `json:"now"`
	Configured      bool                `json:"configured"`
	Link            *villagelink.Status `json:"link"`
}

func (s *Server) handleUmbilicalVillageLink(w http.ResponseWriter, _ *http.Request) {
	out := UmbilicalVillageLinkDTO{ContractVersion: ContractVersion, Now: time.Now().UTC()}
	if s.villageLink != nil {
		status, _ := s.villageLink.Status()
		out.Configured, out.Link = true, &status
	}
	writeJSON(w, out)
}

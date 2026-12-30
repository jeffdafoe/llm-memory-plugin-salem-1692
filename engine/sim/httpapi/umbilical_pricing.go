package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// umbilical_pricing.go — LLM-1379. GET /api/village/umbilical/pricing: why each
// good's market price is what it is. One row per priced good, as the last
// recompute saw it — what was read (demand at the last buyer, resales left out,
// unmet demand, standing shortages, sellers' stock, days since the last sale)
// and what the rules did with it (the rule that moved the price and the limit
// that bound it). Read-only. In pricing_engine_assist=off nothing recomputes, so
// the rows are those of the last recompute before it was turned off (or none).

// PricingRowDTO is one good. Coin figures are rounded to hundredths; the engine
// keeps them fractional.
type PricingRowDTO struct {
	Item      string  `json:"item"`
	Reference float64 `json:"reference"`
	// Price is the market price now; Previous the price before the last
	// recompute (0 = it was not priced before).
	Price    float64 `json:"price"`
	Previous float64 `json:"previous"`
	// Rule is what moved the price: start, pinned, off, stale, reversion,
	// deadband, market_up, market_down. Limit is what bound it: step_cap,
	// reference, floor, ceiling, cost_floor, or empty.
	Rule  string `json:"rule"`
	Limit string `json:"limit,omitempty"`
	// SoldUnits / Sales count demand at the last buyer; Resales are the sales
	// left out because the buyer sold the good on.
	SoldUnits int `json:"sold_units"`
	Sales     int `json:"sales"`
	Resales   int `json:"resales"`
	// UnmetUnits / UnmetOrders: expired and refused-for-stock orders.
	UnmetUnits  int `json:"unmet_units"`
	UnmetOrders int `json:"unmet_orders"`
	// ShortageUnits / Shortages: standing input shortages, units over the
	// window.
	ShortageUnits int `json:"shortage_units"`
	Shortages     int `json:"shortages"`
	// DemandPerDay is the weighted demand the cover is worked from.
	DemandPerDay float64 `json:"demand_per_day"`
	Supply       int     `json:"supply"`
	// CoverDays is supply ÷ demand a day; null when there is no demand.
	CoverDays *float64 `json:"cover_days"`
	// DaysSinceSale is null when no sale is on record.
	DaysSinceSale *float64 `json:"days_since_sale"`
	Stale         bool     `json:"stale"`
	Floor         float64  `json:"floor"`
	Ceiling       float64  `json:"ceiling"`
	// CostFloor is makings at market prices plus the margin; 0 = none, and
	// CostFloorNote then says why for a made good ("recipe cycle", "input
	// without a price").
	CostFloor     float64 `json:"cost_floor"`
	CostFloorNote string  `json:"cost_floor_note,omitempty"`
	Override      string  `json:"override,omitempty"`
	// Movement is the tier villagers are told in words when pricing is live:
	// snapped_up, steady, slow, unsold, or empty (nothing to say).
	Movement string `json:"movement,omitempty"`
	// PurseLift is the coins a meal carries on top of price because its cook is not
	// much richer than the ordinary villager; prompts show price + purse_lift.
	// CookPurse and MedianPurse are the two purses as they stand now, while the lift
	// is worked out once a game-day. Only on a meal eaten on the spot.
	PurseLift   int `json:"purse_lift,omitempty"`
	CookPurse   int `json:"cook_purse,omitempty"`
	MedianPurse int `json:"median_purse,omitempty"`
}

// UmbilicalPricingDTO is the GET /pricing response.
type UmbilicalPricingDTO struct {
	ContractVersion int    `json:"contract_version"`
	Assist          string `json:"pricing_engine_assist"`
	// ComputedAt is the last recompute; null before the first one.
	ComputedAt      *time.Time `json:"computed_at"`
	IntervalSeconds int        `json:"interval_seconds"`
	// HeldUntil is set while the sales record does not span the window (the
	// boot seed failed): every price is held until then. Null otherwise.
	HeldUntil *time.Time      `json:"held_until"`
	Rows      []PricingRowDTO `json:"rows"`
}

// handleUmbilicalPricing reads the last recompute on the world goroutine: the
// rows live on World and the recompute replaces them there, so an off-goroutine
// read could race it.
func (s *Server) handleUmbilicalPricing(w http.ResponseWriter, r *http.Request) {
	res, err := s.world.SendContext(r.Context(), sim.Command{Fn: func(world *sim.World) (any, error) {
		return sim.PricingReport(world), nil
	}})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	report, ok := res.(sim.PricingReportData)
	if !ok {
		writeError(w, http.StatusInternalServerError, "unexpected pricing result")
		return
	}
	writeJSON(w, umbilicalPricingFromReport(report))
}

func umbilicalPricingFromReport(report sim.PricingReportData) UmbilicalPricingDTO {
	out := UmbilicalPricingDTO{
		ContractVersion: ContractVersion,
		Assist:          string(report.Assist),
		IntervalSeconds: int(report.Interval / time.Second),
		Rows:            make([]PricingRowDTO, 0, len(report.Rows)),
	}
	if !report.ComputedAt.IsZero() {
		at := report.ComputedAt
		out.ComputedAt = &at
	}
	if !report.HeldUntil.IsZero() {
		until := report.HeldUntil
		out.HeldUntil = &until
	}
	for _, r := range report.Rows {
		row := PricingRowDTO{
			Item:          string(r.Item),
			Reference:     round2(r.Reference),
			Price:         round2(r.Price),
			Previous:      round2(r.Previous),
			Rule:          r.Rule,
			Limit:         r.Limit,
			SoldUnits:     r.SoldUnits,
			Sales:         r.Sales,
			Resales:       r.Resales,
			UnmetUnits:    r.UnmetUnits,
			UnmetOrders:   r.UnmetEvents,
			ShortageUnits: r.ShortageUnits,
			Shortages:     r.Shortages,
			DemandPerDay:  round2(r.DemandPerDay),
			Supply:        r.Supply,
			Stale:         r.Stale,
			Floor:         round2(r.Floor),
			Ceiling:       round2(r.Ceiling),
			CostFloor:     round2(r.CostFloor),
			CostFloorNote: r.CostFloorNote,
			Override:      r.Override,
			Movement:      string(r.Movement),
			PurseLift:     r.PurseLift,
			CookPurse:     r.CookPurse,
			MedianPurse:   r.MedianPurse,
		}
		if r.CoverKnown {
			c := round2(r.Cover)
			row.CoverDays = &c
		}
		if r.SoldEver {
			d := round2(r.DaysSinceSale)
			row.DaysSinceSale = &d
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

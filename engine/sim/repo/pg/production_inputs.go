package pg

import (
	"encoding/json"
	"log"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// production_inputs.go — actor.production_inputs (LLM-1538): what the start of the
// running batch took out of the pack, for the `produced` record when it is finished.
// NULL is "not known", or no batch; an empty list is a batch that needs no materials.

type productionInputJSON struct {
	Item string `json:"item"`
	Qty  int    `json:"qty"`
}

func encodeProductionInputs(pa *sim.ProductionActivity) any {
	if pa == nil || pa.Inputs == nil {
		return nil
	}
	list := make([]productionInputJSON, 0, len(pa.Inputs))
	for _, in := range pa.Inputs {
		list = append(list, productionInputJSON{Item: string(in.Kind), Qty: in.Qty})
	}
	blob, err := json.Marshal(list)
	if err != nil {
		return nil // cannot happen: the struct is a string and a number
	}
	return blob
}

// decodeProductionInputs reads the column. A value it cannot read counts as not known:
// it is only for the record, and the village must not fail to start over it.
func decodeProductionInputs(actorID string, blob []byte) []sim.ItemKindQty {
	if len(blob) == 0 {
		return nil
	}
	var list []productionInputJSON
	if err := json.Unmarshal(blob, &list); err != nil {
		log.Printf("pg actors: production_inputs of actor %s: %v", actorID, err)
		return nil
	}
	if list == nil {
		return nil // the JSON value null
	}
	inputs := make([]sim.ItemKindQty, 0, len(list))
	for _, in := range list {
		inputs = append(inputs, sim.ItemKindQty{Kind: sim.ItemKind(in.Item), Qty: in.Qty})
	}
	return inputs
}

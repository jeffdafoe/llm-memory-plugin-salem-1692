package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// field_handlers.go — LLM-1635, the "Field" tool of the editor (sim/field.go). For the
// village's admins:
//
//	GET  .../field/options — the crops, who harvests each, and the fences.
//	POST .../field/lay     — a new field on a rectangle of tiles, with one crop or several.
//	POST .../field/make    — one field of plants that stand together and are in none.
//	POST .../field/look    — how a field stands: its outline, crops and fence.
//	POST .../field/change  — make it larger or smaller, or move it.
//	POST .../field/give    — give it to another farmer.
//	POST .../field/fence   — a fence with a gate around a field that stands.
//	POST .../field/delete  — remove a field, or only its fence.
//	POST .../field/undo    — take the newest of these changes back.
//
// Each answer to a change, and the options, name the change that undo would take back.
//
// With dry_run they change nothing and answer what would happen. The preview in the
// editor draws that answer, and knows none of the rules itself.
//
// THE GROUND COMES SECOND. The earth under the plants is land, and land is stored apart from
// the objects: at once in the database, and not in the next checkpoint. So it cannot be in
// the one step that lays the field. The field is laid first, because then a field that is
// refused has changed nothing. What a failure leaves:
//
//   - The ground cannot be stored: the field stands on grass. The answer says so (ground), and
//     the owner paints the earth with the brush.
//   - The engine stops after the ground is stored and before a checkpoint has the field: the
//     field is lost, as every change in the editor since the last checkpoint is, and bare
//     earth is left, on which it can be laid again.

// fieldPartDTO is one thing that a plan lays.
type fieldPartDTO struct {
	Kind    string  `json:"kind"` // plant, fence, gate or crib
	AssetID string  `json:"asset_id"`
	State   string  `json:"state"`
	X       float64 `json:"x"` // world pixels, as in ObjectDTO
	Y       float64 `json:"y"`
}

type tileDTO struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type fieldProblemDTO struct {
	Code  string    `json:"code"`
	Text  string    `json:"text"`
	Tiles []tileDTO `json:"tiles"` // where it is; empty when it is no one place
}

type plantedCropDTO struct {
	Crop   string `json:"crop"`
	Name   string `json:"name"`
	Plants int    `json:"plants"`
}

func plantedCropsToWire(crops []sim.PlantedCrop) []plantedCropDTO {
	out := []plantedCropDTO{}
	for _, c := range crops {
		out = append(out, plantedCropDTO{Crop: string(c.Crop), Name: c.Name, Plants: c.Plants})
	}
	return out
}

// fieldPlanDTO is the answer of lay and fence.
type fieldPlanDTO struct {
	DryRun   bool              `json:"dry_run"`
	FieldID  string            `json:"field_id"` // in a dry run of lay it is nobody's yet
	Outline  areaDTO           `json:"outline"`
	Plants   int               `json:"plants"`
	Crops    []plantedCropDTO  `json:"crops"` // how many of those are of which crop
	Parts    []fieldPartDTO    `json:"parts"`
	Earth    []tileDTO         `json:"earth"`
	Problems []fieldProblemDTO `json:"problems"` // with one of them it is not laid
	Warnings []string          `json:"warnings"`
	// Ground is why the earth under a new field could not be painted, "" when it was.
	Ground string `json:"ground,omitempty"`
	// Of a change: how many of the plants are new, and how many went.
	New  int           `json:"new"`
	Gone int           `json:"gone"`
	Undo *fieldStepDTO `json:"undo,omitempty"`
	// Given is what a field brings to another farmer.
	Given *givenFieldDTO `json:"given,omitempty"`
}

type givenFieldDTO struct {
	From    string         `json:"from"` // names
	To      string         `json:"to"`
	Lines   []givenLineDTO `json:"lines"` // how much of each crop the new farmer keeps at most
	Crib    string         `json:"crib"`  // goes, stays or ""
	Baskets int            `json:"baskets"`
	Key     string         `json:"key"` // stands for all of this, and goes with the giving
}

type givenLineDTO struct {
	Name string `json:"name"`
	Max  int    `json:"max"`
}

// fieldStepDTO is the change that undo would take back next.
type fieldStepDTO struct {
	ID   string `json:"id"`
	What string `json:"what"` // "Field changed (wheat and carrots)"
}

// fieldUndo asks for that change, nil when there is none.
func (s *Server) fieldUndo(r *http.Request) *fieldStepDTO {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer cancel()
	res, err := s.world.SendContext(ctx, sim.LastFieldStep())
	if last, _ := res.(sim.FieldStep); err == nil && last.ID != "" {
		return &fieldStepDTO{ID: last.ID, What: last.What}
	}
	return nil
}

func fieldPlanToWire(p *sim.FieldPlan, dryRun bool) fieldPlanDTO {
	out := fieldPlanDTO{DryRun: dryRun, FieldID: p.FieldID, Outline: areaToWire(p.Outline), Plants: len(p.Kept) + len(p.Plants), New: len(p.Plants), Gone: len(p.Gone), Crops: plantedCropsToWire(p.Crops),
		Parts: []fieldPartDTO{}, Earth: []tileDTO{}, Problems: fieldProblemsToWire(p), Warnings: append([]string{}, p.Warnings...)}
	add := func(kind string, objects ...*sim.VillageObject) {
		for _, o := range objects {
			if o != nil {
				out.Parts = append(out.Parts, fieldPartDTO{Kind: kind, AssetID: string(o.AssetID), State: o.CurrentState, X: o.Pos.X, Y: o.Pos.Y})
			}
		}
	}
	add("plant", p.Kept...)
	add("plant", p.Plants...)
	add("fence", p.Fence...)
	add("gate", p.Gate)
	add("crib", p.Crib)
	for _, t := range p.Earth {
		out.Earth = append(out.Earth, tileDTO(t))
	}
	if g := p.Given; g != nil {
		out.Given = &givenFieldDTO{From: g.From, To: g.To, Lines: []givenLineDTO{}, Crib: g.Crib, Baskets: g.Baskets, Key: g.Key}
		for _, line := range g.Lines {
			out.Given.Lines = append(out.Given.Lines, givenLineDTO(line))
		}
	}
	return out
}

func fieldProblemsToWire(p *sim.FieldPlan) []fieldProblemDTO {
	out := []fieldProblemDTO{}
	for _, one := range p.Problems {
		dto := fieldProblemDTO{Code: one.Code, Text: one.Text, Tiles: []tileDTO{}}
		for _, t := range one.Tiles {
			dto.Tiles = append(dto.Tiles, tileDTO(t))
		}
		out = append(out, dto)
	}
	return out
}

type fieldChoiceDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type fieldCropDTO struct {
	Crop    string           `json:"crop"`
	Name    string           `json:"name"`
	Farmers []fieldChoiceDTO `json:"farmers"`
}

type fieldOptionsDTO struct {
	Crops  []fieldCropDTO   `json:"crops"`
	Fences []fieldChoiceDTO `json:"fences"` // the first is the one to offer first
	Undo   *fieldStepDTO    `json:"undo,omitempty"`
}

// handleFieldOptions lists what there is to choose from. Crops without a farmer are in it, so
// that the editor can say that nobody harvests them.
func (s *Server) handleFieldOptions(w http.ResponseWriter, r *http.Request) {
	out := fieldOptionsDTO{Crops: []fieldCropDTO{}, Fences: []fieldChoiceDTO{}}
	snap := s.world.Published()
	if snap == nil {
		writeError(w, http.StatusServiceUnavailable, "the village is not here yet")
		return
	}
	crops, fences := sim.FieldOptions(snap)
	for _, c := range crops {
		dto := fieldCropDTO{Crop: string(c.Crop), Name: c.Name, Farmers: []fieldChoiceDTO{}}
		for _, f := range c.Farmers {
			dto.Farmers = append(dto.Farmers, fieldChoiceDTO{ID: string(f.ID), Name: f.Name})
		}
		out.Crops = append(out.Crops, dto)
	}
	for _, f := range fences {
		out.Fences = append(out.Fences, fieldChoiceDTO{ID: string(f.ID), Name: f.Name})
	}
	out.Undo = s.fieldUndo(r)
	writeJSON(w, out)
}

// fieldLayRequest names two opposite corners of the outline, in tiles. They are pointers so
// that a missing one is refused, and is not tile 0.
type fieldLayRequest struct {
	Crop   string `json:"crop"`
	Farmer string `json:"farmer"`
	Fence  string `json:"fence"` // the asset; "" for no fence
	fieldCornersRequest
	Beds   []fieldBedRequest `json:"beds"` // the parts with another crop; may be missing
	DryRun bool              `json:"dry_run"`
}

type fieldCornersRequest struct {
	X1 *int `json:"x1"`
	Y1 *int `json:"y1"`
	X2 *int `json:"x2"`
	Y2 *int `json:"y2"`
}

type fieldBedRequest struct {
	Crop string `json:"crop"`
	fieldCornersRequest
}

func (c fieldCornersRequest) tiles() (from, to sim.TilePos, ok bool) {
	if c.X1 == nil || c.Y1 == nil || c.X2 == nil || c.Y2 == nil {
		return from, to, false
	}
	return sim.TilePos{X: *c.X1, Y: *c.Y1}, sim.TilePos{X: *c.X2, Y: *c.Y2}, true
}

func (s *Server) handleFieldLay(w http.ResponseWriter, r *http.Request) {
	var req fieldLayRequest
	user, ok := s.adminNPCRequest(w, r, &req)
	if !ok {
		return
	}
	spec := sim.FieldSpec{Crop: sim.ItemKind(req.Crop), Farmer: sim.ActorID(req.Farmer), Fence: sim.AssetID(req.Fence)}
	spec.From, spec.To, ok = req.tiles()
	for _, one := range req.Beds {
		bed := sim.FieldBed{Crop: sim.ItemKind(one.Crop)}
		var all bool
		bed.From, bed.To, all = one.tiles()
		ok = ok && all
		spec.Beds = append(spec.Beds, bed)
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "x1, y1, x2 and y2 are required: two corners, in tiles")
		return
	}
	if req.DryRun {
		if p, ok := s.fieldStep(w, r, user, sim.PlanField(spec, user)); ok {
			writeJSON(w, fieldPlanToWire(p.(*sim.FieldPlan), true))
		}
		return
	}
	log.Printf("admin AUDIT: admin=%q action=\"field.lay\" crop=%q farmer=%q fence=%q from=%v to=%v beds=%v", user, req.Crop, req.Farmer, req.Fence, spec.From, spec.To, spec.Beds)
	// From here to the end nobody else changes the land.
	s.terrainEditMu.Lock()
	defer s.terrainEditMu.Unlock()
	res, ok := s.fieldStep(w, r, user, sim.LayField(spec, user))
	if !ok {
		return
	}
	p := res.(*sim.FieldPlan)
	out := fieldPlanToWire(p, false)
	out.Ground = s.paintEarth(r, user, p.Earth)
	out.Undo = s.fieldUndo(r)
	writeJSON(w, out)
}

type fieldLookRequest struct {
	FieldID string `json:"field_id"`
}

type fieldLookResponse struct {
	FieldID string           `json:"field_id"`
	Outline areaDTO          `json:"outline"`
	Crops   []plantedCropDTO `json:"crops"`
	Fence   string           `json:"fence"` // the asset; "" without one
	Key     string           `json:"key"`   // stands for all that, and goes with a change
	Farmer  string           `json:"farmer"`
	Takers  []fieldChoiceDTO `json:"takers"` // to whom it can be given
}

func (s *Server) handleFieldLook(w http.ResponseWriter, r *http.Request) {
	var req fieldLookRequest
	user, ok := s.adminNPCRequest(w, r, &req)
	if !ok {
		return
	}
	if res, ok := s.fieldStep(w, r, user, sim.LookAtField(req.FieldID)); ok {
		f := res.(sim.StandingField)
		out := fieldLookResponse{FieldID: f.FieldID, Outline: areaToWire(f.Outline), Crops: plantedCropsToWire(f.Crops), Fence: string(f.Fence), Key: f.Key,
			Farmer: f.Farmer, Takers: []fieldChoiceDTO{}}
		for _, one := range f.Takers {
			out.Takers = append(out.Takers, fieldChoiceDTO{ID: string(one.ID), Name: one.Name})
		}
		writeJSON(w, out)
	}
}

type fieldGiveRequest struct {
	FieldID string `json:"field_id"`
	Key     string `json:"key"` // for a dry run from look, and else from the dry run
	Farmer  string `json:"farmer"`
	DryRun  bool   `json:"dry_run"`
}

func (s *Server) handleFieldGive(w http.ResponseWriter, r *http.Request) {
	var req fieldGiveRequest
	user, ok := s.adminNPCRequest(w, r, &req)
	if !ok {
		return
	}
	step := sim.PlanGiveField(req.FieldID, req.Key, sim.ActorID(req.Farmer), user)
	if !req.DryRun {
		log.Printf("admin AUDIT: admin=%q action=\"field.give\" field=%q farmer=%q", user, req.FieldID, req.Farmer)
		step = sim.GiveField(req.FieldID, req.Key, sim.ActorID(req.Farmer), user)
	}
	if p, ok := s.fieldStep(w, r, user, step); ok {
		out := fieldPlanToWire(p.(*sim.FieldPlan), req.DryRun)
		out.Undo = s.undoAfter(r, req.DryRun)
		writeJSON(w, out)
	}
}

// fieldChangeRequest is another outline for a field that stands. key is the one that the editor
// got from look; dx and dy say how far the whole field is moved, in tiles.
type fieldChangeRequest struct {
	FieldID string `json:"field_id"`
	Key     string `json:"key"`
	DX      int    `json:"dx"`
	DY      int    `json:"dy"`
	fieldCornersRequest
	DryRun bool `json:"dry_run"`
}

func (s *Server) handleFieldChange(w http.ResponseWriter, r *http.Request) {
	var req fieldChangeRequest
	user, ok := s.adminNPCRequest(w, r, &req)
	if !ok {
		return
	}
	from, to, ok := req.tiles()
	if !ok {
		writeError(w, http.StatusBadRequest, "x1, y1, x2 and y2 are required, in tiles")
		return
	}
	change := sim.FieldChange{FieldID: req.FieldID, Key: req.Key,
		Shift: sim.TileOffset{DX: req.DX, DY: req.DY}, From: from, To: to}
	if req.DryRun {
		if p, ok := s.fieldStep(w, r, user, sim.PlanFieldChange(change, user)); ok {
			writeJSON(w, fieldPlanToWire(p.(*sim.FieldPlan), true))
		}
		return
	}
	log.Printf("admin AUDIT: admin=%q action=\"field.change\" field=%q shift=%v from=%v to=%v", user, req.FieldID, change.Shift, from, to)
	s.terrainEditMu.Lock() // as in handleFieldLay
	defer s.terrainEditMu.Unlock()
	res, ok := s.fieldStep(w, r, user, sim.ChangeField(change, user))
	if !ok {
		return
	}
	p := res.(*sim.FieldPlan)
	out := fieldPlanToWire(p, false)
	out.Ground = s.paintEarth(r, user, p.Earth)
	out.Undo = s.fieldUndo(r)
	writeJSON(w, out)
}

type fieldUndoRequest struct {
	ID     string `json:"id"` // of the change that the editor was told of
	DryRun bool   `json:"dry_run"`
}

type fieldUndoResponse struct {
	DryRun  bool          `json:"dry_run"`
	What    string        `json:"what"`
	Go      int           `json:"go"`      // plants that go
	Return  int           `json:"return"`  // and that come back
	Baskets int           `json:"baskets"` // of corn in a crib that goes
	Undo    *fieldStepDTO `json:"undo,omitempty"`
}

func (s *Server) handleFieldUndo(w http.ResponseWriter, r *http.Request) {
	var req fieldUndoRequest
	user, ok := s.adminNPCRequest(w, r, &req)
	if !ok {
		return
	}
	step := sim.PlanUndoField(req.ID)
	if !req.DryRun {
		log.Printf("admin AUDIT: admin=%q action=\"field.undo\" step=%q", user, req.ID)
		step = sim.UndoField(req.ID)
	}
	if res, ok := s.fieldStep(w, r, user, step); ok {
		done := res.(sim.UndoneField)
		writeJSON(w, fieldUndoResponse{DryRun: req.DryRun, What: done.What, Go: done.Go, Return: done.Return, Baskets: done.Baskets, Undo: s.fieldUndo(r)})
	}
}

type fieldMakeRequest struct {
	ObjectID string `json:"object_id"` // one of the plants
	Key      string `json:"key"`       // of the answer to the dry run; needed without dry_run
	DryRun   bool   `json:"dry_run"`
}

type fieldMakeResponse struct {
	DryRun  bool             `json:"dry_run"`
	FieldID string           `json:"field_id"` // "" in a dry run
	Plants  int              `json:"plants"`
	Crops   []plantedCropDTO `json:"crops"`
	Key     string           `json:"key"` // stands for exactly these plants
	Undo    *fieldStepDTO    `json:"undo,omitempty"`
}

// undoAfter is fieldUndo after a change, and nil after a dry run.
func (s *Server) undoAfter(r *http.Request, dry bool) *fieldStepDTO {
	if dry {
		return nil
	}
	return s.fieldUndo(r)
}

func (s *Server) handleFieldMake(w http.ResponseWriter, r *http.Request) {
	var req fieldMakeRequest
	user, ok := s.adminNPCRequest(w, r, &req)
	if !ok {
		return
	}
	step := sim.PlanMakeField(sim.VillageObjectID(req.ObjectID))
	if !req.DryRun {
		log.Printf("admin AUDIT: admin=%q action=\"field.make\" object=%q", user, req.ObjectID)
		step = sim.MakeField(sim.VillageObjectID(req.ObjectID), req.Key)
	}
	if res, ok := s.fieldStep(w, r, user, step); ok {
		made := res.(sim.MadeField)
		writeJSON(w, fieldMakeResponse{DryRun: req.DryRun, FieldID: made.FieldID, Plants: len(made.Plants), Crops: plantedCropsToWire(made.Crops), Key: made.Key, Undo: s.undoAfter(r, req.DryRun)})
	}
}

type fieldFenceRequest struct {
	FieldID string `json:"field_id"`
	Fence   string `json:"fence"`
	DryRun  bool   `json:"dry_run"`
}

func (s *Server) handleFieldFence(w http.ResponseWriter, r *http.Request) {
	var req fieldFenceRequest
	user, ok := s.adminNPCRequest(w, r, &req)
	if !ok {
		return
	}
	step := sim.PlanFieldFence(req.FieldID, sim.AssetID(req.Fence), user)
	if !req.DryRun {
		log.Printf("admin AUDIT: admin=%q action=\"field.fence\" field=%q fence=%q", user, req.FieldID, req.Fence)
		step = sim.FenceField(req.FieldID, sim.AssetID(req.Fence), user)
	}
	if p, ok := s.fieldStep(w, r, user, step); ok {
		out := fieldPlanToWire(p.(*sim.FieldPlan), req.DryRun)
		out.Undo = s.undoAfter(r, req.DryRun)
		writeJSON(w, out)
	}
}

type fieldDeleteRequest struct {
	FieldID   string `json:"field_id"`
	OnlyFence bool   `json:"only_fence"`
	DryRun    bool   `json:"dry_run"`
}

// fieldDeleteResponse counts what is gone, or would be.
type fieldDeleteResponse struct {
	DryRun    bool `json:"dry_run"`
	Plants    int  `json:"plants"`
	Fence     int  `json:"fence"`
	Gate      bool `json:"gate"`
	Crib      bool `json:"crib"`
	Baskets   int  `json:"baskets"`    // of corn in that crib
	CribStays bool `json:"crib_stays"` // for another field of the farmer's
	Kept      int  `json:"kept"`       // pieces that a neighbor's fence uses too

	Undo *fieldStepDTO `json:"undo,omitempty"`
}

func (s *Server) handleFieldDelete(w http.ResponseWriter, r *http.Request) {
	var req fieldDeleteRequest
	user, ok := s.adminNPCRequest(w, r, &req)
	if !ok {
		return
	}
	check, remove := sim.CheckRemoveField, sim.RemoveField
	if req.OnlyFence {
		check, remove = sim.CheckRemoveFieldFence, sim.RemoveFieldFence
	}
	step := check(req.FieldID)
	if !req.DryRun {
		log.Printf("admin AUDIT: admin=%q action=\"field.delete\" field=%q only_fence=%v", user, req.FieldID, req.OnlyFence)
		step = remove(req.FieldID)
	}
	if res, ok := s.fieldStep(w, r, user, step); ok {
		gone := res.(sim.RemovedField)
		writeJSON(w, fieldDeleteResponse{DryRun: req.DryRun, Plants: gone.Plants, Fence: gone.Fence, Gate: gone.Gate,
			Crib: gone.Crib, Baskets: gone.Baskets, CribStays: gone.CribStays, Kept: gone.Kept, Undo: s.undoAfter(r, req.DryRun)})
	}
}

// fieldStep runs one step of the world for an admin. When it returns false it has written the
// answer.
//
// It is not bound to the request: with somebody who hangs up, a field could be laid of which
// the ground is never painted.
func (s *Server) fieldStep(w http.ResponseWriter, r *http.Request, user string, step sim.Command) (any, bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer cancel()
	res, err := s.world.SendContext(ctx, adminCommand(user, step.Fn))
	var refused sim.ErrFieldRefused
	switch {
	case err == nil:
		return res, true
	case errors.Is(err, errAdminForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.As(err, &refused):
		writeCoded(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "refused", "problems": fieldProblemsToWire(refused.Plan)})
	case errors.Is(err, sim.ErrFieldFarmer), errors.Is(err, sim.ErrFieldTaker):
		writeCoded(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "farmer"})
	case errors.Is(err, sim.ErrFieldChanged):
		writeCoded(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "changed"})
	case errors.Is(err, sim.ErrFieldStepLost), errors.Is(err, sim.ErrNoFieldStep):
		writeCoded(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "undo_lost"})
	case errors.Is(err, sim.ErrNoLoosePlant):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, sim.ErrFieldNotFound), errors.Is(err, sim.ErrFenceRunNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, sim.ErrFieldCrop), errors.Is(err, sim.ErrFieldBeds), errors.Is(err, sim.ErrUnknownAsset), errors.Is(err, sim.ErrFenceAssetUnsupported):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, sim.ErrVillageObjectIsStructure):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		// The world may still take the step later, when it is only slow.
		log.Printf("field: a step by %s: %v", user, err)
		writeError(w, http.StatusInternalServerError, "the village did not answer; look at the ground before you try again")
	}
	return nil, false
}

// paintEarth makes the ground under a new field bare earth. The answer is "" or why not. The
// caller holds terrainEditMu.
func (s *Server) paintEarth(r *http.Request, user string, earth []sim.TilePos) string {
	if len(earth) == 0 {
		return ""
	}
	if s.terrainWriter == nil || s.landGrower == nil {
		return "changing the land is not wired on this deploy"
	}
	if s.terrainBehind {
		return "the terrain can be saved again after the next start of the engine"
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.terrainSaveTimeout)
	defer cancel()
	res, err := s.world.SendContext(ctx, sim.Command{Fn: func(world *sim.World) (any, error) { return world.Terrain, nil }})
	now, _ := res.(*sim.Terrain)
	if err != nil || !now.Whole() {
		log.Printf("field: the land for %s: %v", user, err)
		return "could not read the terrain"
	}
	next, changed, err := now.Bare(earth)
	if err != nil {
		return err.Error()
	}
	if changed == 0 {
		return ""
	}
	_, problem := s.putLand(r, user, next, func(ctx context.Context) error { return s.terrainWriter.Save(ctx, next, user) })
	if problem != "" {
		return fmt.Sprintf("the earth is not painted: %s", problem)
	}
	return ""
}

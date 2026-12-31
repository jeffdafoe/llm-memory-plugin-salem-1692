package sim

import (
	cryptorand "crypto/rand"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// create_pc.go — PC onboarding (the v2 port of v1's pc/create). Materializes a
// brand-new PC actor for an already-authenticated user (identified by
// login_username), seeds needs, a starter purse and a tent (LLM-798), and
// places them in the village inn's common room. There is no free first night
// (LLM-798): a new player pitches their tent to have somewhere to sleep, or
// pays the keeper for a room.
//
// Lives in package sim (not httpapi) because materialization touches unexported
// world internals (the actor index, setActorInsideStructure, seedVisitorNeeds).
// The httpapi handler is a thin validate-and-delegate shell over this command,
// the same posture as sim.PayWithItem / sim.MoveActor.
//
// Onboarding context: there is no public account signup — a "player" is an
// llm-memory account provisioned out-of-band; this is only the in-village
// provisioning step. Idempotent: re-running for an existing PC updates the
// display name + sprite (and ensures needs), it does NOT re-place or re-equip —
// the realistic re-call is a name/sprite tweak.

// PCStarterCoins is the welcome purse a freshly-created PC starts with — enough
// to cover several nights of rent (default lodging is 28/week = 4/night) for a
// player who would rather sleep indoors than in their tent. Tunable.
const PCStarterCoins = 100

// ErrUnknownSprite is returned when CreatePC is given a sprite_id absent from
// the catalog. Exported so the httpapi handler maps it to 400 by identity.
var ErrUnknownSprite = errors.New("unknown sprite_id")

// ErrSpriteNotForPlayers is returned when the sprite_id is in the catalog but
// is not one a player may wear (playerMayWear). → 400 at the HTTP layer.
var ErrSpriteNotForPlayers = errors.New("sprite_id is not open to players")

// CreatePCResult reports the outcome of a CreatePC command.
type CreatePCResult struct {
	ActorID            ActorID
	Created            bool // false when an existing PC was updated instead
	LodgingStructureID StructureID
}

// CreatePC materializes or idempotently updates the PC actor for loginUsername.
// characterName is the in-world display name; spriteID is optional ("" = leave
// the sprite unset so the client opens its picker). now is the creation clock.
func CreatePC(loginUsername, characterName, spriteID string, now time.Time) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			if IsGuestLogin(loginUsername) {
				return CreatePCResult{}, ErrGuestNotEditable // his character is made at home
			}
			existingID, exists := findPCByLoginUsername(w, loginUsername) // "" for a new player
			// His row is still there, and a second one with the same login would make every
			// save of the village fail (LLM-1542).
			for _, a := range w.AwayActors {
				if a.LoginUsername == loginUsername {
					return CreatePCResult{}, ErrPlayerAway
				}
			}
			if spriteID != "" {
				sprite := w.Sprites[SpriteID(spriteID)]
				if sprite == nil {
					return CreatePCResult{}, ErrUnknownSprite
				}
				if !playerMayWear(w, existingID, sprite) {
					return CreatePCResult{}, ErrSpriteNotForPlayers
				}
			}

			// Same name validation every other name-write path applies
			// (SetActorDisplayName, CreateNPC). The httpapi handler pre-checks
			// too, but the command is the validation authority — this path was
			// the one name write with none of it (LLM-588).
			name := strings.TrimSpace(characterName)
			if name == "" || utf8.RuneCountInString(name) > MaxActorDisplayNameLen || containsControlChar(name) {
				return CreatePCResult{}, ErrInvalidDisplayName
			}

			// Idempotent update path: an existing PC for this login keeps its
			// row + lodging; we just refresh name/sprite and ensure needs.
			if exists {
				a := w.Actors[existingID]
				// Refuse a rename onto a name that is taken BEFORE mutating, so
				// a rejected rename leaves the PC untouched (LLM-588). A PC is
				// driven (login_username set), so an exact duplicate wouldn't
				// fail here — it fails the next CHECKPOINT against
				// actor_display_name_excl, killing durability for the whole
				// village (the LLM-580 incident). Keeping one's own name is a
				// no-op success, as SetActorDisplayName does: the rules apply
				// to a new name only, so a player named before a rule existed
				// keeps the character (LLM-1150).
				if a.DisplayName != name {
					if err := checkNewPlayerName(w, existingID, name); err != nil {
						return CreatePCResult{}, err
					}
				}
				a.DisplayName = name
				if spriteID != "" {
					a.SpriteID = SpriteID(spriteID)
				}
				if len(a.Needs) == 0 {
					a.Needs = seedVisitorNeeds()
				}
				return CreatePCResult{ActorID: existingID, Created: false}, nil
			}

			// The fresh PC is born driven, so it enters the constraint's
			// predicate the same way — gate before minting anything.
			if err := checkNewPlayerName(w, "", name); err != nil {
				return CreatePCResult{}, err
			}

			id := mintPCActorID(w)
			if id == "" {
				return CreatePCResult{}, fmt.Errorf("sim: CreatePC: actor-ID minting exhausted retries")
			}
			actor := &Actor{
				ID:            id,
				DisplayName:   name,
				Kind:          KindPC,
				LoginUsername: loginUsername,
				SpriteID:      SpriteID(spriteID), // "" when not yet picked
				Needs:         seedVisitorNeeds(),
				Goods:         GoodsOf(map[ItemKind]int{TentItemKind: 1}),
				Coins:         PCStarterCoins,
				State:         StateIdle,
			}
			w.Actors[id] = actor
			w.outdoorActors[id] = struct{}{}

			result := CreatePCResult{ActorID: id, Created: true}

			// Place in the inn's common room. Best-effort: with no lodging
			// structure placed, the PC is still created — just outdoors.
			if lodgingID, ok := findLodgingStructure(w); ok {
				// villageObjectForStructureOnly is the live anchor source —
				// the Shared-Identity Bridge guarantees a lodging Structure's
				// backing VillageObject exists, and vobj.Pos.Tile() reflects
				// any editor structure-moves since load (which the dropped
				// Structure.Position field could not, see ZBBS-WORK-342).
				// Asset existence is irrelevant here — we only need the pixel
				// anchor — so the asset-aware variant would over-couple a
				// catalog gap into "PC spawned outdoors."
				vobj, ok := villageObjectForStructureOnly(w, lodgingID)
				if !ok {
					// Bridge violation: a lodging Structure with no backing
					// VillageObject. The bridge is supposed to be verified at
					// deploy / load time; surface a loud signal so substrate
					// drift doesn't silently degrade to "PC always outdoors."
					log.Printf("sim: CreatePC: %s lodging structure %s has no backing VillageObject (Shared-Identity Bridge violation)", id, lodgingID)
				}
				if ok {
					actor.Pos = vobj.Pos.Tile()
					setActorInsideStructure(w, actor, lodgingID)
					result.LodgingStructureID = lodgingID
				}
			}

			// LLM-892: the first story beat.
			w.StartStoryForPC(actor, now)

			return result, nil
		},
	}
}

// ErrPlayerAway is returned when a player asks for a character while his own is away from
// the village (LLM-1542).
var ErrPlayerAway = errors.New("your character is away from the village")

// findPCByLoginUsername returns the id of the PC actor whose LoginUsername
// matches, or ok=false. Sim-package twin of httpapi.findPCByLogin (which can't
// be reached from here); login_username is unique by construction so the first
// match is authoritative.
func findPCByLoginUsername(w *World, loginUsername string) (ActorID, bool) {
	for id, a := range w.Actors {
		if a != nil && a.Kind == KindPC && a.LoginUsername == loginUsername && a.Guest == nil {
			return id, true
		}
	}
	return "", false
}

// findLodgingStructure picks the village's lodging structure: a structure-backed
// VillageObject tagged "lodging", preferring a pure inn over a tavern-combo
// (mirrors v1's IS_TAVERN ordering — a dedicated inn is the quintessential
// traveler's home), deterministic by id within a tier. ok=false when none is
// placed.
func findLodgingStructure(w *World) (StructureID, bool) {
	var pureInns, taverns []VillageObjectID
	for objID, o := range w.VillageObjects {
		if o == nil || !o.HasTag("lodging") {
			continue
		}
		if _, ok := w.Structures[StructureID(objID)]; !ok {
			continue
		}
		if o.HasTag("tavern") {
			taverns = append(taverns, objID)
		} else {
			pureInns = append(pureInns, objID)
		}
	}
	pick := func(ids []VillageObjectID) (StructureID, bool) {
		if len(ids) == 0 {
			return "", false
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		return StructureID(ids[0]), true
	}
	if id, ok := pick(pureInns); ok {
		return id, true
	}
	return pick(taverns)
}

// mintPCActorID generates a fresh random v4 UUID actor id (the actor.id column
// is uuid; v1 used gen_random_uuid()), retrying on the astronomically unlikely
// collision with an existing actor. "" on exhaustion.
func mintPCActorID(w *World) ActorID {
	for attempt := 0; attempt < 10; attempt++ {
		candidate := ActorID(newUUIDv4())
		if w.anyActor(candidate) == nil {
			return candidate
		}
	}
	return ""
}

// newUUIDv4 returns a canonical random version-4 UUID string. Uses crypto/rand
// (panics on read failure, like randomHex — we'd rather fail loudly than mint
// colliding ids).
func newUUIDv4() string {
	b := make([]byte, 16)
	if _, err := cryptorand.Read(b); err != nil {
		panic("sim: rand.Read failed: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

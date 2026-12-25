package sim

import "time"

// hitching_post.go — LLM-1582. A post at a building where a horse is tied up, with or
// without a cart. The team stands beside it, on its east or its west side, and looks at it.

// HitchingPostAsset is the catalog name of the post.
const HitchingPostAsset = "Hitching Post"

func isHitchingPost(w *World, obj *VillageObject) bool {
	asset := w.Assets[obj.AssetID]
	return asset != nil && asset.Name == HitchingPostAsset
}

// stopsAtPost lists the blocks on which a team stands at a post, each with its price:
// the head at the rope's length from it, and the hooves on a line with its foot, or
// else a tile further up.
func stopsAtPost(post Position) map[GridPoint]int {
	stops := map[GridPoint]int{}
	for _, x := range [2]int{post.X + 1, post.X - 2} {
		stops[GridPoint{X: x, Y: post.Y}] = 0
		stops[GridPoint{X: x, Y: post.Y - 1}] = cartCarryCost
	}
	return stops
}

// faceThePost turns a team that has come to its post toward it, if there is room.
func faceThePost(w *World, id CartID, now time.Time) {
	c := w.Environment.Carts[id]
	post := w.VillageObjects[c.Post]
	if post == nil {
		return
	}
	facing := "west"
	if post.Pos.Tile().X > c.At.X {
		facing = "east"
	}
	turned := *c
	turned.Facing = facing
	ground, err := newCartGround(w, id, movingCarts(w, id, c.At))
	if err != nil {
		return
	}
	under := map[GridPoint]bool{}
	newCartRig(cartBuilds[c.Kind], c.At, turned.heading()).touches(ground, under)
	if len(under) == 0 {
		turnCartByHand(w, id, facing, now)
	}
}

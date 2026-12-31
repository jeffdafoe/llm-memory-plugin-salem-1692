package sim

import (
	"fmt"
	"testing"
	"time"
)

// Two costs of a pack that every command pays: the copy of each pack in the snapshot, and the
// look for goods to put away. LLM-1682 compares them again.

// packedVillage has 40 people with 20 kinds of goods each, a worn coat and its seller among them.
func packedVillage() *World {
	w := NewWorld(Repository{})
	w.Actors = map[ActorID]*Actor{}
	for i := range 40 {
		counts := map[ItemKind]int{"coat": 2}
		for k := range 19 {
			counts[ItemKind(fmt.Sprintf("good_%02d", k))] = 5 + k
		}
		a := &Actor{ID: ActorID(fmt.Sprint("a", i)), Kind: KindNPCShared, Goods: GoodsOf(counts).
			WithGarmentWear(map[ItemKind]int{"coat": 90}).WithSpares(map[ItemKind][]int{"coat": {200}}).
			WithBought(map[ItemKind]Purchase{"good_03": {Seller: "Hannah Boggs", At: time.Unix(1000, 0)}})}
		w.Actors[a.ID] = a
	}
	return w
}

func BenchmarkPublish(b *testing.B) {
	w := packedVillage()
	for b.Loop() {
		w.buildPublishedSnapshot()
	}
}

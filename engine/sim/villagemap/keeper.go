package villagemap

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"sync"
)

// Keeper makes PNG files, one at a time, and keeps the last one until somebody asks for
// another picture or the village has changed. Its zero value is ready to use.
//
// The lock is held while it draws. So when many ask at once, the first one draws and the
// others get the same file, and drawing never takes more than one processor core. The
// world does not know of the lock and never waits for it.
type Keeper struct {
	mu   sync.Mutex
	name string // which picture file is: the version of the village and the choices
	file []byte
}

// PNG returns the picture as a file. The caller must not change it.
func (k *Keeper) PNG(ctx context.Context, v *Village, o Options) ([]byte, error) {
	plan, err := v.Plan(o)
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err // whoever asked has left while this waited for its turn
	}
	name := fmt.Sprint(v.version, plan, o.Numbers)
	// People walk all the time, so a picture with them is old at once.
	keep := len(o.People) == 0
	if keep && name == k.name {
		return k.file, nil
	}
	img, err := v.Draw(o)
	if err != nil {
		return nil, err
	}
	var file bytes.Buffer
	if err := png.Encode(&file, img); err != nil {
		return nil, err
	}
	if keep {
		k.name, k.file = name, file.Bytes()
	}
	return file.Bytes(), nil
}

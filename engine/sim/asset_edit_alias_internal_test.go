package sim

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// fullAsset is an asset with something in every field, also in those of its states,
// slots and so on. It is filled by reflection (Go's way to walk over the fields of a
// type at run time), so a field that somebody adds later is filled too.
func fullAsset() *Asset {
	var fill func(v reflect.Value)
	fill = func(v reflect.Value) {
		if v.Type() == reflect.TypeFor[time.Time]() {
			v.Set(reflect.ValueOf(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)))
			return
		}
		switch v.Kind() {
		case reflect.Pointer:
			v.Set(reflect.New(v.Type().Elem()))
			fill(v.Elem())
		case reflect.Slice:
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
			fill(v.Index(0))
		case reflect.Struct:
			for i := range v.NumField() {
				fill(v.Field(i))
			}
		case reflect.String:
			v.SetString("lit")
		case reflect.Int:
			v.SetInt(1)
		case reflect.Float64:
			v.SetFloat(1)
		case reflect.Bool:
			v.SetBool(true)
		default:
			panic("fullAsset and cloneAsset do not know this kind of field: " + v.Type().String())
		}
	}
	a := &Asset{}
	fill(reflect.ValueOf(a).Elem())
	return a
}

// The copy that an edit works on has the same values as the old asset and none of its
// memory. When this fails after a new field, copy that field in cloneAsset.
func TestCloneAssetSharesNothing(t *testing.T) {
	old := fullAsset()
	edited := cloneAsset(old)
	if !reflect.DeepEqual(old, edited) {
		t.Fatalf("the copy differs:\n%+v\n%+v", old, edited)
	}
	var compare func(at string, a, b reflect.Value)
	compare = func(at string, a, b reflect.Value) {
		switch a.Kind() {
		case reflect.Pointer:
			if a.Pointer() == b.Pointer() {
				t.Errorf("%s is shared", at)
			}
			compare(at, a.Elem(), b.Elem())
		case reflect.Slice:
			if a.Pointer() == b.Pointer() {
				t.Errorf("%s is shared", at)
			}
			compare(at+"[0]", a.Index(0), b.Index(0))
		case reflect.Struct:
			if a.Type() == reflect.TypeFor[time.Time]() {
				return // a plain value, whose inner pointer to the time zone is never written
			}
			for i := range a.NumField() {
				compare(at+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i))
			}
		}
	}
	compare("Asset", reflect.ValueOf(old), reflect.ValueOf(edited))

	if empty := cloneAsset(&Asset{}); !reflect.DeepEqual(empty, &Asset{}) {
		t.Errorf("the copy of an empty asset has something in it: %+v", empty)
	}
}

// Every command that edits an asset leaves a snapshot from before the edit as it was,
// and the next snapshot has the edit. A new command that edits assets belongs in this list.
func TestAssetEditsLeaveOldSnapshotsAlone(t *testing.T) {
	two, high := 2, 9
	for name, cmd := range map[string]Command{
		"door":            SetAssetDoorOffset("a", &two, &two),
		"door cleared":    SetAssetDoorOffset("a", nil, nil),
		"footprint":       SetAssetFootprint("a", 2, 3, 4, 5),
		"stand":           SetAssetStandOffset("a", &two, &two),
		"stand cleared":   SetAssetStandOffset("a", nil, nil),
		"visible inside":  SetAssetVisibleWhenInside("a", false),
		"tag added":       AddAssetStateTag("a", "lit", "aaa"),
		"tag removed":     RemoveAssetStateTag("a", "lit", "lit"),
		"refresh":         SetAssetRefreshDefaults("a", []*ObjectRefresh{{Attribute: "hunger", Amount: -2, MaxQuantity: &high, AvailableQuantity: &two, RefreshMode: RefreshModeContinuous}}),
		"refresh cleared": SetAssetRefreshDefaults("a", nil),
	} {
		t.Run(name, func(t *testing.T) {
			edited, other := fullAsset(), fullAsset()
			edited.States[0].Tags = append(make([]string, 0, 8), "lit") // room for a tag that append would write in place
			w := &World{Assets: map[AssetID]*Asset{"a": edited, "b": other}}
			before := w.buildPublishedSnapshot()
			was := asJSON(t, before.Assets)

			if _, err := cmd.Fn(w); err != nil {
				t.Fatal(err)
			}

			if now := asJSON(t, before.Assets); now != was {
				t.Errorf("the edit changed a published snapshot:\nwas %s\nnow %s", was, now)
			}
			// Behind the end of the old list of tags is room that the list does not show.
			if spare := edited.States[0].Tags[:2][1]; spare != "" {
				t.Errorf("the edit wrote %q into the memory of the old tags", spare)
			}
			after := w.buildPublishedSnapshot().Assets
			if asJSON(t, after["a"]) == asJSON(t, before.Assets["a"]) {
				t.Error("the next snapshot does not have the edit")
			}
			if len(after) != 2 || after["b"] != other {
				t.Errorf("the edit touched another asset: %v", after)
			}
		})
	}
}

// An edit that is refused changes nothing.
func TestRefusedAssetEditKeepsTheCatalog(t *testing.T) {
	a := fullAsset()
	w := &World{Assets: map[AssetID]*Asset{"a": a, "gone": nil}}
	for name, cmd := range map[string]Command{
		"no such asset":       SetAssetVisibleWhenInside("x", true),
		"an asset of nil":     SetAssetVisibleWhenInside("gone", true),
		"no such state":       AddAssetStateTag("a", "dark", "aaa"),
		"refresh, no asset":   SetAssetRefreshDefaults("x", nil),
		"a footprint below 0": SetAssetFootprint("a", -1, 0, 0, 0),
	} {
		if _, err := cmd.Fn(w); err == nil {
			t.Errorf("%s: no error", name)
		}
		if len(w.Assets) != 2 || w.Assets["a"] != a || !reflect.DeepEqual(a, fullAsset()) {
			t.Fatalf("%s: the catalog changed", name)
		}
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

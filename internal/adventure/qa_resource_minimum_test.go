package adventure_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// qartPool loads an adventure of one actor holding alfa as pool, and compiles it.
func qartPool(t *testing.T, pool string) ([]*vttv1.Envelope, error) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"rs/ruleset.json": `{ "id": "qart", "name": "QART", "format_version": "7", "version": "1", "properties": [
			{ "key": "alfa", "type": "resource", "name": "Alfa", "description": "A pool.", "thresholds": [] } ] }`,
		"rs/guide.md": "# QART\n",
		"adv/adventure.json": `{ "id": "qart-adv", "name": "QART", "format_version": "1", "ruleset": "qart",
			"opening_narration": "It begins.", "teams": [ { "id": "crew", "name": "Crew" } ] }`,
		"adv/guide.md": "# QART\n",
		"adv/scenes/one.json": `{ "id": "one", "name": "One", "grid_width": 2, "grid_height": 1,
			"tiles": { "0,0": "earth", "1,0": "earth" }, "placements": [
			{ "token_id": "tok", "actor_id": "act-one", "x": 0, "y": 0 } ] }`,
		"adv/actors/act-one.json": `{ "actor_id": "act-one", "name": "One", "kind": "non_party", "team": "crew",
			"resources": { "alfa": ` + pool + ` } }`,
	} {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(filepath.Join(dir, "rs"))
	if err != nil {
		t.Fatal(err)
	}
	adv, err := adventure.Load(filepath.Join(dir, "adv"), rs)
	if err != nil {
		return nil, err
	}
	batch, _, err := adventure.Compile(adv, engine.NewState())
	if err != nil {
		t.Fatal(err)
	}
	return batch, nil
}

// VTT-1493
func TestQARTAnActorsResourceStatesItsMinimum(t *testing.T) {
	for _, low := range []int32{-2147483648, -3, 0, 2} {
		for cur := int32(-4); cur <= 4; cur++ {
			pool := fmt.Sprintf(`{ "current": %d, "max": 5, "min": %d }`, cur, low)
			if low == 0 {
				pool = fmt.Sprintf(`{ "current": %d, "max": 5 }`, cur)
			}
			batch, err := qartPool(t, pool)
			if cur < low {
				if err == nil {
					t.Errorf("%s loads", pool)
				} else if !strings.Contains(err.Error(), "act-one.json") || !strings.Contains(err.Error(), "alfa") {
					t.Errorf("%s: the refusal names neither its file nor its field: %v", pool, err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s: %v", pool, err)
				continue
			}
			st := engine.NewState()
			for _, env := range batch {
				if err := engine.Apply(st, env); err != nil {
					t.Fatalf("%s: %v", pool, err)
				}
			}
			got := st.Actors["act-one"].Resources["alfa"]
			if got.Current != cur || got.Min != low || got.Max != 5 {
				t.Errorf("%s folds to %v", pool, got)
			}
		}
	}
	if _, err := qartPool(t, `{ "current": 1, "max": 5, "min": "0" }`); err == nil {
		t.Error("a minimum that is no number loads")
	}
}

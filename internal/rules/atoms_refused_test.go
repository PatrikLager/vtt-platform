package rules_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// VTT-1320
func TestARulesetWhoseDirectoryHoldsAtomsIsRefusedNamingThePath(t *testing.T) {
	dir := rulesetCopy(t, fixture(t, "valid"))
	if _, err := rules.Load(dir); err != nil {
		t.Fatalf("the fixture does not load before atoms is added: %v", err)
	}
	atoms := filepath.Join(dir, "atoms")
	if err := os.Mkdir(atoms, 0o755); err != nil {
		t.Fatal(err)
	}
	rs, err := rules.Load(dir)
	want := "rules: load " + atoms + `: this loader reads no atoms: an ability writes its` +
		` steps under "procedure", and steps abilities share stand in procedures/`
	if rs != nil || err == nil || err.Error() != want {
		t.Fatalf("Load = %v, %v\nwant no ruleset and %s", rs, err, want)
	}
}

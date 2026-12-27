package identity

import (
	"database/sql"
	"database/sql/driver"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sqlite "modernc.org/sqlite"
)

// Do not run these tests in parallel: driverName and the holding driver are
// both process-global (fault_internal_test.go).

const holdingDriverName = "sqlite-held-open"

// Keep closeMustWait short: every row pays it, and only a Close that does not
// wait returns within it, whatever its length.
const closeMustWait = 50 * time.Millisecond

type holdingDriver struct {
	inner   driver.Driver
	opens   atomic.Int64
	mu      sync.Mutex
	entered chan struct{}
	release chan struct{}
}

func (h *holdingDriver) Open(name string) (driver.Conn, error) {
	h.opens.Add(1)
	h.mu.Lock()
	entered, release := h.entered, h.release
	h.entered, h.release = nil, nil
	h.mu.Unlock()
	if entered != nil {
		close(entered)
		<-release
	}
	return h.inner.Open(name)
}

func (h *holdingDriver) arm() (entered, release chan struct{}) {
	entered, release = make(chan struct{}), make(chan struct{})
	h.mu.Lock()
	h.entered, h.release = entered, release
	h.mu.Unlock()
	return entered, release
}

var (
	held         = &holdingDriver{inner: &sqlite.Driver{}}
	registerHeld sync.Once
)

func withHoldingDriver(t *testing.T) {
	t.Helper()
	registerHeld.Do(func() { sql.Register(holdingDriverName, held) })
	prev := driverName
	driverName = holdingDriverName
	t.Cleanup(func() { driverName = prev })
}

// Keep one row per exported operation of *DB, in name order: the method-set
// comparison in TestCloseWaitsForEveryOperationUnderWay refuses anything else.
var operations = []struct {
	name string
	call func(d *DB, id, token string)
}{
	{"CreateInvite", func(d *DB, _, _ string) { _, _, _ = d.CreateInvite("Late", RoleSpectator) }},
	{"JoinAdmits", func(d *DB, _, _ string) { _, _ = d.JoinAdmits("no such secret", "Late") }},
	{"JoinBudget", func(d *DB, _, _ string) { _, _, _ = d.JoinBudget() }},
	{"JoinOpen", func(d *DB, _, _ string) { _ = d.JoinOpen() }},
	{"JoinSecret", func(d *DB, _, _ string) { _, _ = d.JoinSecret() }},
	{"List", func(d *DB, _, _ string) { _, _ = d.List() }},
	{"Lookup", func(d *DB, id, _ string) { _, _ = d.Lookup(id) }},
	{"Revoke", func(d *DB, id, _ string) { _ = d.Revoke(id) }},
	{"RotateJoinSecret", func(d *DB, _, _ string) { _, _ = d.RotateJoinSecret() }},
	{"SetJoinOpen", func(d *DB, _, _ string) { _ = d.SetJoinOpen(true, 1) }},
	{"Verify", func(d *DB, _, token string) { _, _ = d.Verify(token) }},
}

func openWithOneParticipant(t *testing.T, dir string) (d *DB, id, token string) {
	t.Helper()
	d, err := Open(filepath.Join(dir, "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	token, id, err = d.CreateInvite("Early", RoleSpectator)
	if err != nil {
		t.Fatal(err)
	}
	return d, id, token
}

// VTT-1235
func TestCloseWaitsForEveryOperationUnderWay(t *testing.T) {
	withHoldingDriver(t)

	var want []string
	methods := reflect.TypeOf(&DB{})
	for i := 0; i < methods.NumMethod(); i++ {
		if name := methods.Method(i).Name; name != "Close" {
			want = append(want, name)
		}
	}
	var rows []string
	for _, op := range operations {
		rows = append(rows, op.name)
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("the operations table holds %v; *DB's exported operations are %v", rows, want)
	}

	for _, op := range operations {
		t.Run(op.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "campaign")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			d, id, token := openWithOneParticipant(t, dir)
			// No idle connection: the operation has to open one of its own.
			d.db.SetMaxIdleConns(0)

			entered, release := held.arm()
			returned := make(chan struct{})
			go func() {
				defer close(returned)
				op.call(d, id, token)
			}()
			select {
			case <-entered:
			case <-returned:
				t.Fatalf("%s returned without opening a connection", op.name)
			}

			closed := make(chan error, 1)
			go func() { closed <- d.Close() }()
			select {
			case err := <-closed:
				t.Errorf("Close returned (%v) while %s was opening a connection", err, op.name)
				if err := os.Remove(filepath.Join(dir, "log.db")); err != nil {
					t.Fatal(err)
				}
				close(release)
				<-returned
			case <-time.After(closeMustWait):
				close(release)
				<-returned
				if err := <-closed; err != nil {
					t.Fatalf("Close: %v", err)
				}
				if err := os.Remove(filepath.Join(dir, "log.db")); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Remove(dir); err != nil {
				t.Errorf("the campaign directory is not empty after Close: %v", err)
			}
		})
	}
}

// VTT-1236
func TestAnOperationAfterCloseOpensNoConnection(t *testing.T) {
	withHoldingDriver(t)
	d, id, token := openWithOneParticipant(t, t.TempDir())
	// No idle connection: an operation the pool still serves has to open one.
	d.db.SetMaxIdleConns(0)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	for _, op := range operations {
		before := held.opens.Load()
		op.call(d, id, token)
		if after := held.opens.Load(); after != before {
			t.Errorf("%s opened a connection after Close", op.name)
		}
	}
}

package identity_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PatrikLager/vtt-platform/internal/identity"
)

type qaclAnswer struct {
	failed bool
	empty  bool
	err    error
}

type qaclSeed struct {
	token  string
	id     string
	victim string
	secret string
}

type qaclOp struct {
	name string
	run  func(db *identity.DB, s qaclSeed) qaclAnswer
}

var qaclCounter atomic.Int64

func qaclName(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, qaclCounter.Add(1))
}

const qaclBudget = 1 << 30

// Keep one row per exported operation of identity.DB other than Close.
func qaclOps() []qaclOp {
	return []qaclOp{
		{"CreateInvite", func(db *identity.DB, _ qaclSeed) qaclAnswer {
			tok, id, err := db.CreateInvite(
				qaclName("invite"), identity.RoleSpectator)
			return qaclAnswer{err != nil, tok == "" && id == "", err}
		}},
		{"JoinAdmits", func(db *identity.DB, s qaclSeed) qaclAnswer {
			ok, err := db.JoinAdmits(s.secret, qaclName("join"))
			return qaclAnswer{err != nil, !ok, err}
		}},
		{"JoinBudget", func(db *identity.DB, _ qaclSeed) qaclAnswer {
			admitted, limit, err := db.JoinBudget()
			return qaclAnswer{err != nil, admitted == 0 && limit == 0, err}
		}},
		{"JoinOpen", func(db *identity.DB, _ qaclSeed) qaclAnswer {
			open := db.JoinOpen()
			return qaclAnswer{!open, !open, nil}
		}},
		{"JoinSecret", func(db *identity.DB, _ qaclSeed) qaclAnswer {
			secret, err := db.JoinSecret()
			return qaclAnswer{err != nil, secret == "", err}
		}},
		{"List", func(db *identity.DB, _ qaclSeed) qaclAnswer {
			ps, err := db.List()
			return qaclAnswer{err != nil, len(ps) == 0, err}
		}},
		{"Lookup", func(db *identity.DB, s qaclSeed) qaclAnswer {
			p, err := db.Lookup(s.id)
			return qaclAnswer{err != nil, p == nil, err}
		}},
		{"Revoke", func(db *identity.DB, s qaclSeed) qaclAnswer {
			err := db.Revoke(s.victim)
			return qaclAnswer{err != nil, true, err}
		}},
		{"RotateJoinSecret", func(db *identity.DB, _ qaclSeed) qaclAnswer {
			secret, err := db.RotateJoinSecret()
			return qaclAnswer{err != nil, secret == "", err}
		}},
		{"SetJoinOpen", func(db *identity.DB, _ qaclSeed) qaclAnswer {
			err := db.SetJoinOpen(true, qaclBudget)
			return qaclAnswer{err != nil, true, err}
		}},
		{"Verify", func(db *identity.DB, s qaclSeed) qaclAnswer {
			p, err := db.Verify(s.token)
			return qaclAnswer{err != nil, p == nil, err}
		}},
	}
}

// Rmdir the directory this returns yourself: the tests assert on that removal.
func qaclOpen(t *testing.T) (db *identity.DB, dir, path string, s qaclSeed) {
	t.Helper()
	dir, err := os.MkdirTemp(t.TempDir(), "campaign")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	path = filepath.Join(dir, "log.db")
	db, err = identity.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if s.token, s.id, err = db.CreateInvite(
		qaclName("seed"), identity.RoleDM); err != nil {
		t.Fatalf("seed CreateInvite: %v", err)
	}
	if _, s.victim, err = db.CreateInvite(
		qaclName("victim"), identity.RoleSpectator); err != nil {
		t.Fatalf("seed CreateInvite: %v", err)
	}
	if s.secret, err = db.JoinSecret(); err != nil {
		t.Fatalf("seed JoinSecret: %v", err)
	}
	if err = db.SetJoinOpen(true, qaclBudget); err != nil {
		t.Fatalf("seed SetJoinOpen: %v", err)
	}
	return db, dir, path, s
}

func qaclClose(t *testing.T, db *identity.DB) bool {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- db.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Close: %v", err)
		}
		return true
	case <-time.After(30 * time.Second):
		t.Errorf("Close did not return within five seconds")
		return false
	}
}

func qaclListing(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{"<" + err.Error() + ">"}
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func qaclGone(t *testing.T, dir, when string) {
	t.Helper()
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s: directory is back or never left: stat err=%v, holds %v",
			when, err, qaclListing(dir))
	}
}

// Keep the workers calling until both removals are done: stopping them first
// leaves nothing racing the removal. linger only widens the gap between the two.
func qaclRace(t *testing.T, ops []qaclOp, workers int, linger bool) {
	t.Helper()
	db, dir, path, seed := qaclOpen(t)

	var (
		closed atomic.Bool
		stop   atomic.Bool
		wg     sync.WaitGroup
		mu     sync.Mutex
		late   []string
	)
	succeeded := make([]atomic.Int64, len(ops))
	afterClose := make([]atomic.Int64, len(ops))
	for i, op := range ops {
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for !stop.Load() {
					runtime.Gosched()
					begunAfterClose := closed.Load()
					a := op.run(db, seed)
					if !a.failed {
						succeeded[i].Add(1)
					}
					if !begunAfterClose {
						continue
					}
					afterClose[i].Add(1)
					if !a.failed || !a.empty {
						mu.Lock()
						late = append(late, fmt.Sprintf(
							"%s begun after Close returned: %+v", op.name, a))
						mu.Unlock()
					}
				}
			}()
		}
	}
	defer func() {
		stop.Store(true)
		wg.Wait()
		qaclGone(t, dir, "after the workers ended")
		mu.Lock()
		defer mu.Unlock()
		for _, l := range late {
			t.Error(l)
		}
	}()

	deadline := time.Now().Add(30 * time.Second)
	for i := range ops {
		for succeeded[i].Load() == 0 {
			if time.Now().After(deadline) {
				t.Errorf("%s never succeeded on the open handle: the race "+
					"would prove nothing", ops[i].name)
				qaclClose(t, db)
				_ = os.RemoveAll(dir)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}

	if !qaclClose(t, db) {
		return
	}
	closed.Store(true)

	if err := os.Remove(path); err != nil {
		t.Errorf("removing the campaign file after Close: %v", err)
	}
	if linger {
		time.Sleep(15 * time.Millisecond)
		for i := range ops {
			if afterClose[i].Load() == 0 {
				t.Logf("%s: no call begun after Close in the window",
					ops[i].name)
			}
		}
	}
	if names := qaclListing(dir); len(names) != 0 {
		t.Errorf("directory holds %v after Close and the file's removal",
			names)
	}
	if err := os.Remove(dir); err != nil {
		t.Errorf("removing the campaign directory after Close: %v", err)
		_ = os.RemoveAll(dir)
	}
	qaclGone(t, dir, "straight after rmdir")
	time.Sleep(5 * time.Millisecond)
}

// VTT-1235
func TestQACLCloseBesideEachOperationLeavesTheDirectoryRemovable(t *testing.T) {
	for _, op := range qaclOps() {
		t.Run(op.name, func(t *testing.T) {
			for round := 0; round < 6; round++ {
				qaclRace(t, []qaclOp{op}, 4, round%2 == 1)
				if t.Failed() {
					return
				}
			}
		})
	}
}

// VTT-1236
func TestQACLOperationAfterCloseCreatesNoFile(t *testing.T) {
	for _, op := range qaclOps() {
		t.Run(op.name, func(t *testing.T) {
			db, dir, path, seed := qaclOpen(t)
			if a := op.run(db, seed); a.failed {
				t.Fatalf("on the open handle: %+v", a)
			}
			if !qaclClose(t, db) {
				return
			}
			if err := os.Remove(path); err != nil {
				t.Fatalf("removing the campaign file: %v", err)
			}
			for i := 0; i < 3; i++ {
				_ = op.run(db, seed)
			}
			if names := qaclListing(dir); len(names) != 0 {
				t.Errorf("a call on the closed handle left %v", names)
			}
			if err := os.Remove(dir); err != nil {
				t.Errorf("removing the campaign directory: %v", err)
				_ = os.RemoveAll(dir)
			}
			_ = op.run(db, seed)
			qaclGone(t, dir, "after a call on the closed handle")
		})
	}
}

// VTT-070
func TestQACLOperationAfterCloseFailsWithNoResult(t *testing.T) {
	for _, op := range qaclOps() {
		t.Run(op.name, func(t *testing.T) {
			db, dir, _, seed := qaclOpen(t)
			defer func() { _ = os.RemoveAll(dir) }()
			before := op.run(db, seed)
			if before.failed {
				t.Fatalf("on the open handle: %+v", before)
			}
			if !qaclClose(t, db) {
				return
			}
			after := op.run(db, seed)
			if !after.failed {
				t.Errorf("on the closed handle: reported no failure")
			}
			if !after.empty {
				t.Errorf("on the closed handle: returned a result")
			}
			if errors.Is(after.err, identity.ErrInvalidToken) ||
				errors.Is(after.err, identity.ErrNameTaken) {
				t.Logf("closed handle answers with a domain error: %v",
					after.err)
			}
		})
	}
}

// VTT-070
func TestQACLCloseAfterCloseReturns(t *testing.T) {
	db, dir, path, _ := qaclOpen(t)
	if !qaclClose(t, db) {
		return
	}
	done := make(chan error, 1)
	go func() { done <- db.Close() }()
	select {
	case err := <-done:
		t.Logf("second Close answered: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatalf("second Close did not return within five seconds")
	}
	if err := os.Remove(path); err != nil {
		t.Errorf("removing the campaign file: %v", err)
	}
	if err := os.Remove(dir); err != nil {
		t.Errorf("removing the campaign directory: %v", err)
		_ = os.RemoveAll(dir)
	}
	qaclGone(t, dir, "after the second Close")
}

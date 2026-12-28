package gateway_test

import (
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/adventure"
	"github.com/PatrikLager/vtt-platform/internal/campaign"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
)

// teamTable is a table serving both shipped adventures, with its campaign in
// reach.
type teamTable struct {
	*adventureFixture
	c *campaign.Campaign
}

func newTeamTable(t *testing.T) *teamTable {
	t.Helper()
	path := filepath.Join(t.TempDir(), "campaign.db")
	c, err := campaign.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	ids, err := identity.Open(campaign.LogPath(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ids.Close() })
	dmToken, _, err := ids.CreateInvite("DM", identity.RoleDM)
	if err != nil {
		t.Fatal(err)
	}
	ambush, rats := loadGoblinAmbush(t, loadDnd45eMinimal(t)), loadCellarRats(t, loadTavernBrawl(t))
	srv := httptest.NewServer(gateway.New(c, ids).WithAdventures(
		map[string]*adventure.Adventure{ambush.ID: ambush, rats.ID: rats}).Handler())
	t.Cleanup(srv.Close)
	return &teamTable{adventureFixture: &adventureFixture{t: t, srv: srv, dmToken: dmToken}, c: c}
}

func (tt *teamTable) head(t *testing.T) int64 {
	t.Helper()
	_, stop, head, err := tt.c.Subscribe(0, 1<<12)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	return head
}

func (tt *teamTable) issue(t *testing.T, cmd *vttv1.ClientCommand) *vttv1.CommandResult {
	t.Helper()
	conn := tt.dial(tt.dmToken, tt.head(t))
	cmd.RequestId = fmt.Sprintf("team-table-%d", watchEventID.Add(1))
	sendCommand(t, conn, cmd)
	return readResult(t, conn)
}

func (tt *teamTable) accepted(t *testing.T, cmd *vttv1.ClientCommand) {
	t.Helper()
	if r := tt.issue(t, cmd); !r.GetOk() {
		t.Fatalf("%v was refused: %s", cmd.GetCommand(), r.GetError())
	}
}

// refused fails unless cmd is answered want and appends nothing.
func (tt *teamTable) refused(t *testing.T, cmd *vttv1.ClientCommand, want string) {
	t.Helper()
	before, head := tt.c.State(), tt.head(t)
	if r := tt.issue(t, cmd); r.GetOk() || r.GetError() != want {
		t.Errorf("%v answered ok=%v %q, want the refusal %q", cmd.GetCommand(), r.GetOk(), r.GetError(), want)
	}
	after := tt.c.State()
	if tt.head(t) != head || !reflect.DeepEqual(before.Teams, after.Teams) || len(before.Actors) != len(after.Actors) {
		t.Errorf("a refused %v changed the log, the teams or the actors", cmd.GetCommand())
	}
}

// everyPairHasAStance fails when st holds two teams and no stance for them,
// or fewer than want teams.
func everyPairHasAStance(t *testing.T, st *engine.State, want int) {
	t.Helper()
	if len(st.Teams) != want {
		t.Fatalf("the fold holds %d teams, want %d: %v", len(st.Teams), want, st.Teams)
	}
	for a := range st.Teams {
		for b := range st.Teams {
			if s := st.Stance(a, b); a != b && s != enemy && s != neutral && s != allied {
				t.Errorf("the fold holds %s and %s with the stance %v", a, b, s)
			}
		}
	}
}

// VTT-1282 VTT-1284
func TestALoadedAdventuresTeamsAreFoldedAndASecondAdventuresAreRefusedUntilAdded(t *testing.T) {
	tt := newTeamTable(t)
	tt.accepted(t, loadAdventureCmdFor("goblin-ambush"))
	st := tt.c.State()
	everyPairHasAStance(t, st, 2)
	if st.Teams["travellers"].Name != "The Travellers" || st.Stance("goblins", "travellers") != enemy {
		t.Errorf("the fold holds %v, want the adventure's two teams as enemies", st.Teams)
	}

	tt.refused(t, loadAdventureCmdFor("cellar-rats"),
		`adventure: compile: the adventure's team Hollis's Corner has no stance toward The Goblins, `+
			`a team this campaign holds and the adventure does not list: `+
			`add the team with add_team, id "hollis-corner" and name "Hollis's Corner", then load again`)

	tt.accepted(t, addTeamCmd("hollis-corner", "Hollis's Corner", toward("goblins", neutral, "travellers", neutral)...))
	tt.accepted(t, addTeamCmd("mara-corner", "Mara's Corner",
		toward("goblins", neutral, "travellers", neutral, "hollis-corner", allied)...))
	head := tt.head(t)
	tt.accepted(t, loadAdventureCmdFor("cellar-rats"))
	st = tt.c.State()
	everyPairHasAStance(t, st, 4)
	if got := st.Stance("hollis-corner", "mara-corner"); got != allied {
		t.Errorf("two teams the campaign held stand %v after the load, want the campaign's allied", got)
	}
	events, stop, now, err := tt.c.Subscribe(head, 1<<12)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for i := head; i < now; i++ {
		if env := <-events; env.GetTeamAdded() != nil || env.GetStanceChanged() != nil {
			t.Errorf("the load appended %v for a team the campaign held", env)
		}
	}
}

// VTT-1285
func TestALoadIsRefusedWhenTheCampaignHoldsItsTeamsIDUnderAnotherName(t *testing.T) {
	tt := newTeamTable(t)
	tt.accepted(t, addTeamCmd("goblins", "The Wolves"))
	tt.refused(t, loadAdventureCmdFor("goblin-ambush"),
		`adventure: compile: team id "goblins" is The Goblins in the adventure and The Wolves in this campaign`)
}

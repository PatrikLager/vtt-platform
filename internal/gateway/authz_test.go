package gateway_test

import (
	"errors"
	"strings"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/gateway"
	"github.com/PatrikLager/vtt-platform/internal/identity"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// moveTokenCmd builds a MoveToken ClientCommand targeting tokenID.
func moveTokenCmd(tokenID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_MoveToken{
		MoveToken: &vttv1.MoveTokenRequest{TokenId: tokenID, To: &vttv1.GridPosition{X: 1, Y: 1}},
	}}
}

// commandFor builds a minimal, valid ClientCommand for the given oneof field
// name. move_token targets "t1" so it composes with the ownership fixture
// shared by the table-driven test below.
func commandFor(t *testing.T, name string) *vttv1.ClientCommand {
	t.Helper()
	switch name {
	case "move_token":
		return moveTokenCmd("t1")
	case "grant_actor_control":
		return grantActorControlCmd("p-2")
	case "promote_participant":
		return promoteCmd("p-2", "spectator")
	case "remove_participant":
		return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveParticipant{
			RemoveParticipant: &vttv1.RemoveParticipant{ParticipantId: "p-2"},
		}}
	case "set_join_door":
		return &vttv1.ClientCommand{
			RequestId: "r-door",
			Command: &vttv1.ClientCommand_SetJoinDoor{
				SetJoinDoor: &vttv1.SetJoinDoor{Door: vttv1.JoinDoor_JOIN_DOOR_OPEN},
			},
		}
	case "rotate_join_link":
		return &vttv1.ClientCommand{
			RequestId: "r-rotate",
			Command: &vttv1.ClientCommand_RotateJoinLink{
				RotateJoinLink: &vttv1.RotateJoinLink{},
			},
		}
	case "revoke_actor_control":
		// Names "p-1", which is who the table test runs as — so the player
		// row exercises the SELF case, the only one a player may issue.
		return revokeActorControlCmd("p-1")
	case "add_actor":
		return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddActor{
			AddActor: &vttv1.AddActor{Actor: &vttv1.Actor{ActorId: "a2", Name: "Goblin",
				Kind: vttv1.ActorKind_ACTOR_KIND_NON_PARTY, TeamId: seedTeam}},
		}}
	case "place_token":
		return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_PlaceToken{
			PlaceToken: &vttv1.PlaceToken{TokenId: "t2", SceneId: "s1", ActorId: "a1"},
		}}
	case "describe_token":
		return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_DescribeToken{
			DescribeToken: &vttv1.DescribeToken{TokenId: "t1", Name: "a hunched goblin"},
		}}
	case "remove_actor":
		// Names "a1" — the actor ownershipFixture gives participant "p-1" —
		// deliberately, so authzCases' remove_actor/player cell is FALSE
		// against the strongest possible case: a player who controls this
		// very actor still may not remove it. See authzCases' own comment on
		// the remove_actor rows.
		return removeActorCmd("a1")
	case "remove_token":
		// Names "t1" — the same token ownershipFixture gives participant
		// "p-1" — but this row has no player cell true (see authzCases'
		// comment on remove_token below): Authorize never reaches an
		// ownership check for it, so the id chosen here is arbitrary for
		// authz purposes and only has to be a syntactically valid command.
		return removeTokenCmd("t1")
	case "start_session":
		return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_StartSession{
			StartSession: &vttv1.StartSession{Name: "session"},
		}}
	case "end_session":
		return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_EndSession{
			EndSession: &vttv1.EndSession{},
		}}
	case "use_ability":
		return useAbilityCmd("a1")
	case "reply_to_question":
		return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_ReplyToQuestion{
			ReplyToQuestion: &vttv1.ReplyToQuestion{UseId: "use-1", Given: &vttv1.Given{Ordinal: 1}}}}
	case "break_off_use":
		return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_BreakOffUse{
			BreakOffUse: &vttv1.BreakOffUse{UseId: "use-1"}}}
	case "remove_condition":
		return removeConditionCmd("a1")
	case "add_reference":
		return addReferenceCmd("a1", "r1", "echo", "mike", "lima")
	case "change_reference":
		return changeReferenceCmd("a1", "r1", "mike", "oscar")
	case "remove_reference":
		return removeReferenceCmd("a1", "r1")
	case "add_team":
		return addTeamCmd("band", "The Band")
	case "set_stance":
		return setStanceCmd("band", "pack", enemy)
	case "set_actor_team":
		return setActorTeamCmd("a1", "band")
	case "add_narration":
		return addNarrationCmd()
	case "add_whisper":
		return addWhisperCmd("a1")
	case "upsert_note":
		return upsertNoteCmd()
	case "delete_note":
		return deleteNoteCmd()
	case "load_adventure":
		return loadAdventureCmd()
	case "load_map":
		return loadMapCmd()
	case "open_door":
		// Scene "scn", not "s1": Task 6's adjacency check (mayWorkDoor) now
		// consults the state, and "scn" is where ownershipFixture's t1 sits —
		// at the zero position, adjacent to (0,1). See ownershipFixture's own
		// comment for why that placement is deliberate, not incidental.
		return openDoorCmd("scn", 0, 1)
	case "close_door":
		return closeDoorCmd("scn", 0, 1)
	case "set_viewpoint":
		// Name "a1", ownershipFixture's party member that p-1 controls: MayWatch
		// accepts it for the player and the spectator alike.
		return setViewpointCmd("a1")
	default:
		t.Fatalf("commandFor: unknown command name %q", name)
		return nil
	}
}

// setViewpointCmd builds a SetViewpoint naming actorID. Authorize runs MayWatch
// for every role, before the player-only rules.
func setViewpointCmd(actorID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_SetViewpoint{
		SetViewpoint: &vttv1.SetViewpoint{ActorId: actorID},
	}}
}

// loadAdventureCmd builds a minimal, valid LoadAdventure ClientCommand
// (adventure-format Task 4). Authorize never checks adventure existence —
// only role — so a bare id is a trivially valid command for authz purposes;
// the gateway handler (adventure.go) owns the "unknown adventure" lookup.
func loadAdventureCmd() *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_LoadAdventure{
		LoadAdventure: &vttv1.LoadAdventure{AdventureId: "goblin-ambush"},
	}}
}

// loadMapCmd builds a minimal, valid LoadMap ClientCommand (maps-as-geometry
// C1 remediation) — loadAdventureCmd's sibling. Authorize never checks map
// existence, only role, so a bare id is trivially valid for authz purposes;
// the gateway handler (map.go) owns the "unknown map" lookup.
func loadMapCmd() *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_LoadMap{
		LoadMap: &vttv1.LoadMap{MapId: "cellar"},
	}}
}

// addNarrationCmd builds an unanchored AddNarration out of character, which
// every role that may narrate may send (VTT-497): Authorize checks the
// speaker, never content or anchors, which the fold checks
// (internal/engine/apply.go).
func addNarrationCmd() *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddNarration{
		AddNarration: &vttv1.AddNarration{Text: "the door creaks open", OutOfCharacter: true},
	}}
}

// addWhisperCmd builds the DM's whisper to the party member to (VTT-587).
func addWhisperCmd(to string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_AddWhisper{
		AddWhisper: &vttv1.AddWhisper{Text: "an arrow from the dark", ToActorIds: []string{to}},
	}}
}

// upsertNoteCmd builds a minimal, valid UpsertNote ClientCommand.
func upsertNoteCmd() *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UpsertNote{
		UpsertNote: &vttv1.UpsertNote{Key: "n1", Title: "A Note", Text: "note text"},
	}}
}

// deleteNoteCmd builds a minimal, valid DeleteNote ClientCommand.
func deleteNoteCmd() *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_DeleteNote{
		DeleteNote: &vttv1.DeleteNote{Key: "n1"},
	}}
}

// useAbilityCmd builds a UseAbility ClientCommand acting AS actorID,
// self-targeting (a trivially valid target list for authz purposes —
// Authorize never checks ability/target validity, only role and actor
// ownership; that deeper validation is rules.Resolve's job, ruleset-
// interpreter Task 6).
func useAbilityCmd(actorID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_UseAbility{
		UseAbility: &vttv1.UseAbility{ActorId: actorID, AbilityId: "jab", TargetIds: []string{actorID}},
	}}
}

// removeConditionCmd builds a RemoveCondition ClientCommand acting AS
// actorID.
func removeConditionCmd(actorID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveCondition{
		RemoveCondition: &vttv1.RemoveCondition{ActorId: actorID, ConditionId: "dazed"},
	}}
}

// grantActorControlCmd builds a GrantActorControl naming participantID as the
// participant GAINING control of actor "a1".
func grantActorControlCmd(participantID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_GrantActorControl{
		GrantActorControl: &vttv1.GrantActorControl{ActorId: "a1", ParticipantId: participantID},
	}}
}

// revokeActorControlCmd builds a RevokeActorControl naming participantID as the
// participant LOSING control of actor "a1".
func revokeActorControlCmd(participantID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RevokeActorControl{
		RevokeActorControl: &vttv1.RevokeActorControl{ActorId: "a1", ParticipantId: participantID},
	}}
}

// promoteCmd builds a PromoteParticipant naming who is being promoted, and to
// what.
func promoteCmd(participantID, role string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_PromoteParticipant{
		PromoteParticipant: &vttv1.PromoteParticipant{ParticipantId: participantID, Role: role},
	}}
}

// openDoorCmd/closeDoorCmd build door commands with a caller-chosen scene and
// position, parameterized (unlike commandFor's fixed builders) so the
// adjacency tests below can place the door near or far from a token without
// a family of near-duplicate literals.
func openDoorCmd(sceneID string, x, y int32) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_OpenDoor{
		OpenDoor: &vttv1.OpenDoor{SceneId: sceneID, At: &vttv1.GridPosition{X: x, Y: y}},
	}}
}

func closeDoorCmd(sceneID string, x, y int32) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_CloseDoor{
		CloseDoor: &vttv1.CloseDoor{SceneId: sceneID, At: &vttv1.GridPosition{X: x, Y: y}},
	}}
}

// removeTokenCmd builds a minimal, valid RemoveToken ClientCommand
// (retraction-leaves Task 8). Authorize never checks token existence — only
// role — so a bare id is trivially valid for authz purposes; engine.Apply
// owns the "unknown token" rejection.
func removeTokenCmd(tokenID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveToken{
		RemoveToken: &vttv1.RemoveToken{TokenId: tokenID},
	}}
}

// removeActorCmd builds a minimal, valid RemoveActor ClientCommand
// (retraction-leaves Task 9). Authorize checks role and nothing else for this
// command — no ownership switch, exactly as removeTokenCmd's own comment says
// of remove_token — so a bare id is trivially valid for authz purposes;
// engine.Apply owns the "unknown actor" rejection and the gateway handler owns
// the token cascade.
func removeActorCmd(actorID string) *vttv1.ClientCommand {
	return &vttv1.ClientCommand{Command: &vttv1.ClientCommand_RemoveActor{
		RemoveActor: &vttv1.RemoveActor{ActorId: actorID},
	}}
}

// authzCase is one cell of the commands x roles authorization matrix. No
// count in this sentence: TestAuthorizeTableAllCommandsAllRoles asserts the
// total, and a comment here once said 21 while that assertion said 88 = 22 x
// 4 — the exact drift a count-free sentence exists to make impossible.
// want is written out LITERALLY per task-4-brief.md Step 1 — it must never
// be derived from commandRoles (the map under test) or this test proves
// nothing about the table's actual content.
type authzCase struct {
	command string
	role    identity.Role
	want    bool
}

// authzCases is the full 88-cell matrix (spec §4/§7): every command against
// every one of the four roles. It came DOWN to 88 on 2026-09-02, from 92, when
// create_scene left the platform (Patrik's ruling, 2026-09-01) — the third
// arrival at 88 and the second by subtraction. It reached 92 with
// retraction-leaves Task 9's remove_actor row, from an 88 that had itself been
// reached twice — see the end of this chain. 88 came first from 84 with
// visibility Task 6's set_viewpoint row, from 80 with the whole-branch-review
// C1 remediation's load_map row, from 72 with maps-as-geometry Task 1's
// open_door/close_door rows, from 52 with presence-and-actor-control Task 3's
// grant/revoke_actor_control rows, from 48 with adventure-format Task 4's
// load_adventure row, which itself grew from 36 with world-layer Task 3's
// add_narration/upsert_note/delete_note rows, and from 28 with
// ruleset-interpreter Task 6's use_ability/remove_condition rows — then SHRANK
// on 2026-08-31, back to 84, when retract_events left with retraction itself,
// and grew again the same day, back to 88, with retraction-leaves Task 8's
// remove_token row: a SECOND arrival at 88 from an unrelated row, not a round
// trip back to the one retraction took with it. move_token/player,
// use_ability/player, remove_condition/player, open_door/player and
// close_door/player are all TRUE here because the shared fixture in
// TestAuthorizeTableAllCommandsAllRoles gives participant "p-1" ownership of
// actor "a1" (and its token "t1", standing adjacent to the door commandFor
// builds) — the table alone allows it, and the dedicated ownership/adjacency
// tests below independently prove each additional check. add_narration/upsert_note/
// delete_note have NO ownership check at all (spec §5: "world facts are the
// DM's" is a role-only gate, unlike move_token/use_ability/remove_condition's
// per-actor ownership) — a plain role lookup is the entire story for these
// three rows. load_adventure is dm/agent only (spec §7: "the DM calls
// load_adventure when the table is ready") — same shape as add_actor/
// place_token, no ownership check, no player row.
var authzCases = []authzCase{
	{"move_token", identity.RoleDM, true},
	{"move_token", identity.RoleAgent, true},
	{"move_token", identity.RolePlayer, true},
	{"move_token", identity.RoleSpectator, false},

	{"add_actor", identity.RoleDM, true},
	{"add_actor", identity.RoleAgent, true},
	{"add_actor", identity.RolePlayer, false},
	{"add_actor", identity.RoleSpectator, false},

	{"place_token", identity.RoleDM, true},
	{"place_token", identity.RoleAgent, true},
	{"place_token", identity.RolePlayer, false},
	{"place_token", identity.RoleSpectator, false},

	// remove_token (retraction-leaves Task 8, spec §5.1: "takes a piece off
	// the board"). SAME ROLE SET AS place_token, deliberately, and the
	// symmetry is the reasoning: removal is place_token's inverse — taking a
	// piece OFF the board is authoring the board, not manipulating a piece
	// already on it — so a player who controls an actor and may MOVE its
	// token (move_token's ownership row, above) does not thereby get to
	// REMOVE it. That is a bigger, one-way decision (the log only goes
	// forward — there is no un-remove), symmetric with who may PLACE a token
	// in the first place, not with who may walk one around. No ownership
	// check: this row is a plain role lookup, the same shape place_token's
	// own row is.
	{"remove_token", identity.RoleDM, true},
	{"remove_token", identity.RoleAgent, true},
	{"remove_token", identity.RolePlayer, false},
	{"remove_token", identity.RoleSpectator, false},

	{"describe_token", identity.RoleDM, true},
	{"describe_token", identity.RoleAgent, true},
	{"describe_token", identity.RolePlayer, false},
	{"describe_token", identity.RoleSpectator, false},

	// remove_actor (retraction-leaves Task 9, spec §5.2). DM/AGENT ONLY, and
	// the reasoning is add_actor's row read backwards: remove_actor is
	// add_actor's inverse — it authors WHO IS IN THE WORLD — so it inherits
	// add_actor's role set, not move_token's.
	//
	// THE PLAYER CELL IS THE DECISION, and it is false against the strongest
	// case: commandFor builds this command naming "a1", the very actor
	// ownershipFixture gives participant "p-1", and a player who CONTROLS an
	// actor still may not remove it. Two reasons, and either alone is
	// sufficient. First, control is not ownership of existence: a player may
	// put a character DOWN (revoke_actor_control's own player row, which
	// names only themselves) and that is reversible and about who HOLDS the
	// actor; removal deletes it from the world for everyone, forward-only,
	// with no un-remove. Second, this command EMITS remove_token's event for
	// every token the actor has, and remove_token is dm/agent only — a player
	// row here would be a route around that row, clearing a board by
	// removing its actor. No ownership check either: like place_token's and
	// remove_token's, this row is a plain role lookup.
	{"remove_actor", identity.RoleDM, true},
	{"remove_actor", identity.RoleAgent, true},
	{"remove_actor", identity.RolePlayer, false},
	{"remove_actor", identity.RoleSpectator, false},

	{"start_session", identity.RoleDM, true},
	{"start_session", identity.RoleAgent, true},
	{"start_session", identity.RolePlayer, false},
	{"start_session", identity.RoleSpectator, false},

	{"end_session", identity.RoleDM, true},
	{"end_session", identity.RoleAgent, true},
	{"end_session", identity.RolePlayer, false},
	{"end_session", identity.RoleSpectator, false},

	{"use_ability", identity.RoleDM, true},
	{"use_ability", identity.RoleAgent, true},
	{"use_ability", identity.RolePlayer, true},
	{"use_ability", identity.RoleSpectator, false},

	{"reply_to_question", identity.RoleDM, true},
	{"reply_to_question", identity.RoleAgent, true},
	{"reply_to_question", identity.RolePlayer, true},
	{"reply_to_question", identity.RoleSpectator, false},
	{"break_off_use", identity.RoleDM, true},
	{"break_off_use", identity.RoleAgent, true},
	{"break_off_use", identity.RolePlayer, false},
	{"break_off_use", identity.RoleSpectator, false},
	{"remove_condition", identity.RoleDM, true},
	{"remove_condition", identity.RoleAgent, true},
	{"remove_condition", identity.RolePlayer, true},
	{"remove_condition", identity.RoleSpectator, false},

	{"add_reference", identity.RoleDM, true},
	{"add_reference", identity.RoleAgent, true},
	{"add_reference", identity.RolePlayer, false},
	{"add_reference", identity.RoleSpectator, false},

	{"change_reference", identity.RoleDM, true},
	{"change_reference", identity.RoleAgent, true},
	{"change_reference", identity.RolePlayer, false},
	{"change_reference", identity.RoleSpectator, false},
	{"add_team", identity.RoleDM, true},
	{"add_team", identity.RoleAgent, true},
	{"add_team", identity.RolePlayer, false},
	{"add_team", identity.RoleSpectator, false},
	{"set_stance", identity.RoleDM, true},
	{"set_stance", identity.RoleAgent, true},
	{"set_stance", identity.RolePlayer, false},
	{"set_stance", identity.RoleSpectator, false},
	{"set_actor_team", identity.RoleDM, true},
	{"set_actor_team", identity.RoleAgent, true},
	{"set_actor_team", identity.RolePlayer, false},
	{"set_actor_team", identity.RoleSpectator, false},

	{"remove_reference", identity.RoleDM, true},
	{"remove_reference", identity.RoleAgent, true},
	{"remove_reference", identity.RolePlayer, false},
	{"remove_reference", identity.RoleSpectator, false},

	{"add_narration", identity.RoleDM, true},
	{"add_narration", identity.RoleAgent, true},
	{"add_narration", identity.RolePlayer, true},
	{"add_narration", identity.RoleSpectator, false},

	// The player cell is false for this command's shape alone: a player's
	// whisper names no actor to whisper to (VTT-588), and
	// TestAPlayerWhispersToTheDMFromTheirOwnPartyMemberAlone holds its own.
	{"add_whisper", identity.RoleDM, true},
	{"add_whisper", identity.RoleAgent, true},
	{"add_whisper", identity.RolePlayer, false},
	{"add_whisper", identity.RoleSpectator, false},

	{"upsert_note", identity.RoleDM, true},
	{"upsert_note", identity.RoleAgent, true},
	{"upsert_note", identity.RolePlayer, false},
	{"upsert_note", identity.RoleSpectator, false},

	{"delete_note", identity.RoleDM, true},
	{"delete_note", identity.RoleAgent, true},
	{"delete_note", identity.RolePlayer, false},
	{"delete_note", identity.RoleSpectator, false},

	{"load_adventure", identity.RoleDM, true},
	{"load_adventure", identity.RoleAgent, true},
	{"load_adventure", identity.RolePlayer, false},
	{"load_adventure", identity.RoleSpectator, false},

	// load_map (whole-branch-review C1 remediation): dm/agent only, same
	// shape and same reasoning as load_adventure directly above — loading a
	// map rewrites the table's world, exactly like loading an adventure.
	{"load_map", identity.RoleDM, true},
	{"load_map", identity.RoleAgent, true},
	{"load_map", identity.RolePlayer, false},
	{"load_map", identity.RoleSpectator, false},

	// grant/revoke_actor_control (presence-and-actor-control Task 3, spec
	// §5.3). Handing a character to someone is the DM's, so grant has NO
	// player row. Revoke DOES: a player may put a character DOWN, naming
	// only THEMSELVES — you cannot take one from someone else. That is an
	// additional self-check, the same shape as the ownership helpers, and
	// the player cell below is true only because commandFor names "p-1",
	// which is the participant the table test runs as.
	// TestAuthorizePlayerRevokeOtherParticipantDenied proves the other half
	// independently — a row that only ever says yes is not a guard.
	{"grant_actor_control", identity.RoleDM, true},
	{"grant_actor_control", identity.RoleAgent, true},
	{"grant_actor_control", identity.RolePlayer, false},
	{"grant_actor_control", identity.RoleSpectator, false},

	{"revoke_actor_control", identity.RoleDM, true},
	{"revoke_actor_control", identity.RoleAgent, true},
	{"revoke_actor_control", identity.RolePlayer, true},
	{"revoke_actor_control", identity.RoleSpectator, false},

	// promote_participant (joining-a-table J3, spec §3.1a). DM and agent only,
	// with NO player row at all: a shared join link mints spectators, and a
	// player able to promote would make that link a path to authority in two
	// steps. TestASpectatorCannotPromoteItself covers the case the default
	// exists to prevent.
	// set_join_door / rotate_join_link (joining-a-table J6, spec §5). DM and
	// agent only, by the same argument that gates grant_actor_control: an OPEN
	// DOOR MINTS PARTICIPANTS. A spectator who could open one — and every
	// joiner through the shared link arrives as a spectator — could staff the
	// table with strangers, which is the exact thing admitting-as-spectator
	// exists to prevent.
	//
	// Rotation is gated for the mirror-image reason: it is the only way to
	// close a leaked link, so anyone who can rotate can also lock the DM's own
	// link out from under them mid-session.
	{"set_join_door", identity.RoleDM, true},
	{"set_join_door", identity.RoleAgent, true},
	{"set_join_door", identity.RolePlayer, false},
	{"set_join_door", identity.RoleSpectator, false},

	{"rotate_join_link", identity.RoleDM, true},
	{"rotate_join_link", identity.RoleAgent, true},
	{"rotate_join_link", identity.RolePlayer, false},
	{"rotate_join_link", identity.RoleSpectator, false},

	{"promote_participant", identity.RoleDM, true},
	{"promote_participant", identity.RoleAgent, true},
	{"promote_participant", identity.RolePlayer, false},
	{"promote_participant", identity.RoleSpectator, false},

	{"remove_participant", identity.RoleDM, true},
	{"remove_participant", identity.RoleAgent, true},
	{"remove_participant", identity.RolePlayer, false},
	{"remove_participant", identity.RoleSpectator, false},

	// open_door/close_door (maps-as-geometry Task 6, spec §6: "hard for
	// players, free for DM"). dm/agent/player all TRUE — a player may work a
	// door same as they may move a token — spectator FALSE, same shape as
	// every other command. The player cells are TRUE here only because
	// commandFor's open_door/close_door target a door adjacent to
	// ownershipFixture's t1 (mayWorkDoor, wired in through playerRules);
	// TestAuthorizePlayerMayNotWorkDistantDoor proves the OTHER direction —
	// a row that only ever says yes is not a guard, the same argument the
	// revoke_actor_control comment above already makes for its own player
	// cell. dm/agent are TRUE unconditionally: mayWorkDoor returns nil for
	// any non-player role before it ever looks at token position, which is
	// the mechanical form of "free for DM" — TestAuthorizeDMMayWorkDoorRegardlessOfTokenPosition
	// pins it with a token nowhere near the door.
	{"open_door", identity.RoleDM, true},
	{"open_door", identity.RoleAgent, true},
	{"open_door", identity.RolePlayer, true},
	{"open_door", identity.RoleSpectator, false},

	{"close_door", identity.RoleDM, true},
	{"close_door", identity.RoleAgent, true},
	{"close_door", identity.RolePlayer, true},
	{"close_door", identity.RoleSpectator, false},

	// set_viewpoint: the DM and the agent are sent the world and watch no log.
	// The player's and the spectator's cells are true only because a1 is a party
	// member p-1 controls; TestAuthorizeSpectatorMayNotPerchOnAnNpc and
	// viewpoint_test.go hold the refusals.
	{"set_viewpoint", identity.RoleDM, false},
	{"set_viewpoint", identity.RoleAgent, false},
	{"set_viewpoint", identity.RolePlayer, true},
	{"set_viewpoint", identity.RoleSpectator, true},
}

// ownershipFixture returns a State where actor "a1" is controlled by
// participant "p-1" and owns token "t1" — the shape the table-driven test's
// move_token/use_ability/remove_condition player cells need to legitimately
// come out true.
func ownershipFixture() *engine.State {
	st := engine.NewState()
	// Both fields, exactly as engine.Apply would leave them: the set is
	// authoritative and controller_id mirrors controller_ids[0]. Setting only
	// the scalar would build a state the fold cannot produce, and would make
	// this fixture disagree with production the moment authz reads the set.
	// KIND IS DECLARED, and it has to be: an absent kind is not a party member,
	// always (spec §5.1, 2026-08-24), and set_viewpoint's spectator cell asks
	// exactly that question. Leaving it silent would make this fixture disagree
	// with production in the one direction the matrix cannot see — a cell that
	// fails for a reason unrelated to authorization.
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		Kind:          vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		ControllerId:  "p-1",
		ControllerIds: []string{"p-1"},
	}
	// X/Y spelled out at (0,0) rather than left implicit: this position also
	// has to be adjacent to the door commandFor's open_door/close_door target
	// ((0,1) in this same scene, "scn") for the open_door/close_door player
	// cells in the matrix test to hold — see authzCases' own comment.
	st.Tokens["t1"] = engine.Token{ID: "t1", SceneID: "scn", ActorID: "a1", X: 0, Y: 0}
	// Ask a1, which p-1 controls: reply_to_question's player cell needs it.
	st.Waiting = &vttv1.UseAsked{UseId: "use-1", Question: &vttv1.Question{Ordinal: 1, AskedActorId: "a1"}}
	return st
}

func withOwnPartyMember(st *engine.State, participantID string) *engine.State {
	id := "own-" + participantID
	st.Actors[id] = &vttv1.Actor{ActorId: id, Name: "Own", Kind: vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		ControllerId: participantID, ControllerIds: []string{participantID}}
	return st
}

func authzCaseID(role identity.Role) string {
	if role == identity.RoleSpectator {
		return "s-1"
	}
	return "p-1"
}

// VTT-028 VTT-139 VTT-140 VTT-450 VTT-344 VTT-565 VTT-590
func TestAuthorizeTableAllCommandsAllRoles(t *testing.T) {
	if want := 4 * (&vttv1.ClientCommand{}).ProtoReflect().Descriptor().Oneofs().ByName("command").Fields().Len(); len(authzCases) != want {
		t.Fatalf("authzCases has %d entries, want %d, one for each role of each command", len(authzCases), want)
	}
	st := ownershipFixture()
	for _, tc := range authzCases {
		t.Run(tc.command+"/"+string(tc.role), func(t *testing.T) {
			p := &identity.Participant{ID: authzCaseID(tc.role), Role: tc.role}
			cmd := commandFor(t, tc.command)
			err := gateway.Authorize(p, cmd, st)
			got := err == nil
			if got != tc.want {
				t.Fatalf("Authorize(role=%s, cmd=%s) allowed=%v, want %v (err=%v)",
					tc.role, tc.command, got, tc.want, err)
			}
		})
	}
}

// VTT-463
func TestOnlyTheDMAndTheAgentMayDescribeAToken(t *testing.T) {
	st := ownershipFixture()
	for role, may := range map[identity.Role]bool{
		identity.RoleDM: true, identity.RoleAgent: true,
		identity.RolePlayer: false, identity.RoleSpectator: false,
	} {
		err := gateway.Authorize(&identity.Participant{ID: authzCaseID(role), Role: role}, commandFor(t, "describe_token"), st)
		if may && err != nil {
			t.Fatalf("%s: describe_token refused: %v", role, err)
		}
		if !may && !errors.Is(err, gateway.ErrUnauthorized) {
			t.Fatalf("%s: describe_token of a token their own actor stands on: err = %v, want ErrUnauthorized", role, err)
		}
	}
}

// VTT-142
func TestAuthorizePlayerOwnTokenOK(t *testing.T) {
	st := ownershipFixture()
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, moveTokenCmd("t1"), st); err != nil {
		t.Fatalf("want nil error moving own-controlled token, got %v", err)
	}
}

// VTT-142
func TestAuthorizePlayerOtherTokenDenied(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		// The SET too, not the scalar alone. controls() reads only the set,
		// so a scalar-only fixture is denied for being UNOWNED — which makes
		// this a duplicate of the controllerless test and silently unpins
		// "another participant controls it".
		ControllerId:  "someone-else",
		ControllerIds: []string{"someone-else"},
	}
	st.Tokens["t1"] = engine.Token{ID: "t1", SceneID: "scn", ActorID: "a1"}
	withOwnPartyMember(st, "p-1")
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, moveTokenCmd("t1"), st); err == nil {
		t.Fatal("want error moving a token controlled by another participant")
	}
}

// VTT-143
func TestAuthorizePlayerControllerlessActorTokenDenied(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{ActorId: "a1", Name: "Hero"} // ControllerId empty = DM/agent only
	st.Tokens["t1"] = engine.Token{ID: "t1", SceneID: "scn", ActorID: "a1"}
	withOwnPartyMember(st, "p-1")
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, moveTokenCmd("t1"), st); err == nil {
		t.Fatal("want error moving a controllerless actor's token as a player")
	}
}

// VTT-142
func TestAuthorizePlayerUnknownTokenDenied(t *testing.T) {
	st := withOwnPartyMember(engine.NewState(), "p-1")
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, moveTokenCmd("no-such-token"), st); err == nil {
		t.Fatal("want error moving an unknown token")
	}
}

// --- open_door / close_door adjacency (maps-as-geometry Task 6) -----------
//
// Same shape as the ownership tests above: the matrix cell shows only the
// permissive direction (a token happens to be adjacent), so these prove the
// other direction independently, plus the DM/agent bypass "hard for
// players, free for DM" is built on (Patrik, spec §6).

// doorFixture returns a State where actor "a1"/token "t1" belongs to
// participant "p-1", positioned at (x, y) in scene "scn" — parameterized so
// the adjacent and distant cases below share one shape while proving
// opposite outcomes.
func doorFixture(x, y int32) *engine.State {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		Kind:          vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
		ControllerId:  "p-1",
		ControllerIds: []string{"p-1"},
	}
	st.Tokens["t1"] = engine.Token{ID: "t1", SceneID: "scn", ActorID: "a1", X: x, Y: y}
	return st
}

// VTT-149
func TestAuthorizePlayerMayWorkAdjacentDoor(t *testing.T) {
	st := doorFixture(0, 0) // door at (0,1): dx=0, dy=1 — adjacent
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, openDoorCmd("scn", 0, 1), st); err != nil {
		t.Fatalf("want nil error opening a door a controlled token stands next to: %v", err)
	}
	if err := gateway.Authorize(p, closeDoorCmd("scn", 0, 1), st); err != nil {
		t.Fatalf("want nil error closing a door a controlled token stands next to: %v", err)
	}
}

// TestAuthorizePlayerMayNotWorkDistantDoor is the guard direction: without
// it, mayWorkDoor could always return nil for a player and every open_door/
// close_door player cell in the matrix would pass for the wrong reason.
// VTT-149
func TestAuthorizePlayerMayNotWorkDistantDoor(t *testing.T) {
	st := doorFixture(5, 5) // nowhere near the door at (0,1)
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, openDoorCmd("scn", 0, 1), st); err == nil {
		t.Fatal("want error opening a door with no controlled token nearby")
	}
	if err := gateway.Authorize(p, closeDoorCmd("scn", 0, 1), st); err == nil {
		t.Fatal("want error closing a door with no controlled token nearby")
	}
}

// TestAuthorizePlayerMayWorkAdjacentDoorAwayFromTheOrigin is the adjacent case
// with BOTH coordinates non-zero, and it exists because the fixture above
// cannot tell a subtraction from an addition: its token is at (0,0), so
// `tok.X - at.X` and `tok.X + at.X` are both 0 and both read as adjacent. Every
// adjacency assertion in this file sat on the one pair of coordinates where the
// operator does not matter.
//
// Kills ARITHMETIC_BASE and INVERT_NEGATIVES at authz.go:152:15. Here the token
// is at (3,3) and the door at (2,3): the true delta is 1 (adjacent), while the
// mutated sum is 5 — far enough to refuse a door the player is standing right
// beside.
// VTT-149
func TestAuthorizePlayerMayWorkAdjacentDoorAwayFromTheOrigin(t *testing.T) {
	st := doorFixture(3, 3) // door at (2,3): dx=1, dy=0 — adjacent
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, openDoorCmd("scn", 2, 3), st); err != nil {
		t.Fatalf("want nil error opening a door one square west of a controlled token: %v", err)
	}
	if err := gateway.Authorize(p, closeDoorCmd("scn", 2, 3), st); err != nil {
		t.Fatalf("want nil error closing a door one square west of a controlled token: %v", err)
	}
}

// TestAuthorizePlayerMayNotWorkADoorItStandsWestOrNorthOf is the refusal
// direction from the OTHER SIDE. TestAuthorizePlayerMayNotWorkDistantDoor puts
// its token at (5,5) and the door at (0,1), so both deltas are positive and
// abs() never has to do anything — which is why the whole suite could not tell
// `return -n` from `return n`.
//
// Kills ARITHMETIC_BASE and INVERT_NEGATIVES at authz.go:164:10. With abs()
// returning its argument unchanged, a negative delta of any size satisfies
// `<= 1`, so a player could work a door from any distance as long as it lay to
// the west or north of their token. Both axes are checked because the two
// comparisons in mayWorkDoor are separate expressions.
// VTT-149
func TestAuthorizePlayerMayNotWorkADoorItStandsWestOrNorthOf(t *testing.T) {
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	for _, c := range []struct {
		name         string
		tokX, tokY   int32
		doorX, doorY int32
	}{
		{"door four squares east", 1, 1, 5, 1},  // dx = -4
		{"door four squares south", 1, 1, 1, 5}, // dy = -4
	} {
		t.Run(c.name, func(t *testing.T) {
			st := doorFixture(c.tokX, c.tokY)
			if err := gateway.Authorize(p, openDoorCmd("scn", c.doorX, c.doorY), st); err == nil {
				t.Fatalf("opening a door at (%d,%d) from (%d,%d) was allowed — a negative "+
					"delta must be measured as distance, not passed through",
					c.doorX, c.doorY, c.tokX, c.tokY)
			}
			if err := gateway.Authorize(p, closeDoorCmd("scn", c.doorX, c.doorY), st); err == nil {
				t.Fatalf("closing a door at (%d,%d) from (%d,%d) was allowed",
					c.doorX, c.doorY, c.tokX, c.tokY)
			}
		})
	}
}

// TestAuthorizePlayerDoorAdjacencyIgnoresOtherScenes closes the gap between
// "position happens to be adjacent" and "adjacent in the right scene": a
// token that is numerically close but in a DIFFERENT scene must not count,
// or mayWorkDoor's scene filter is dead code no test would catch removing.
// VTT-149
func TestAuthorizePlayerDoorAdjacencyIgnoresOtherScenes(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		ControllerId:  "p-1",
		ControllerIds: []string{"p-1"},
	}
	st.Tokens["t1"] = engine.Token{ID: "t1", SceneID: "a-different-scene", ActorID: "a1", X: 0, Y: 0}
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, openDoorCmd("scn", 0, 1), st); err == nil {
		t.Fatal("want error: the adjacent token is in a different scene than the door")
	}
}

// TestAuthorizeDMMayWorkDoorRegardlessOfTokenPosition is the mechanical form
// of "free for DM": mayWorkDoor returns nil for a non-player role before it
// ever inspects token position, so a token nowhere near the door still lets
// the DM and agent through.
// VTT-147
func TestAuthorizeDMMayWorkDoorRegardlessOfTokenPosition(t *testing.T) {
	st := doorFixture(5, 5) // far from the door at (0,1) — irrelevant for dm/agent
	for _, role := range []identity.Role{identity.RoleDM, identity.RoleAgent} {
		p := &identity.Participant{ID: "someone-else", Role: role}
		if err := gateway.Authorize(p, openDoorCmd("scn", 0, 1), st); err != nil {
			t.Fatalf("%s must be free of the adjacency rule (Patrik: \"hard for players, "+
				"free for DM\"): %v", role, err)
		}
		if err := gateway.Authorize(p, closeDoorCmd("scn", 0, 1), st); err != nil {
			t.Fatalf("%s must be free of the adjacency rule: %v", role, err)
		}
	}
}

// TestAuthorizePlayerMayWorkDiagonallyAdjacentDoor pins CHEBYSHEV distance,
// not Manhattan. No pre-existing case above has |dx| = |dy| = 1: the two
// "adjacent" cases each vary a single axis (dx=0/dy=1, dx=1/dy=0), the two
// west/north cases vary a single axis too (dx=-4/dy=0, dx=0/dy=-4), and the
// remaining "distant" cases (e.g. token (5,5) against the door at (0,1):
// dx=5, dy=4) fail `<= 1` under either metric, so they cannot tell Chebyshev
// from Manhattan either. Here BOTH axes are 1 at once: Manhattan sums to 2
// and would refuse this door; Chebyshev takes the max, stays at 1, and
// allows it.
//
// Same scene and offsets as client/test/doors.test.ts's "player, controlled
// token at distance 1 diagonally" case (sub-project 12, dm-hands-and-
// retraction task 3, 2026-08-30), so both languages are pinned on the same
// numbers.
// VTT-149
func TestAuthorizePlayerMayWorkDiagonallyAdjacentDoor(t *testing.T) {
	st := doorFixture(4, 4) // door at (3,3): dx=1, dy=1 — diagonally adjacent
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, openDoorCmd("scn", 3, 3), st); err != nil {
		t.Fatalf("want nil error opening a door diagonally adjacent to a controlled token: %v", err)
	}
	if err := gateway.Authorize(p, closeDoorCmd("scn", 3, 3), st); err != nil {
		t.Fatalf("want nil error closing a door diagonally adjacent to a controlled token: %v", err)
	}
}

// TestAuthorizePlayerMayNotWorkDiagonallyDistantDoor is the refusal
// direction one square further out on the same diagonal (dx=2, dy=2) —
// Chebyshev distance 2, over the limit on both metrics, so this alone does
// not distinguish the two the way the adjacent case above does. It exists
// to pin the same offsets as doors.test.ts's paired "distance 2" case,
// keeping both languages' fixtures readable side by side.
// VTT-149
func TestAuthorizePlayerMayNotWorkDiagonallyDistantDoor(t *testing.T) {
	st := doorFixture(5, 5) // door at (3,3): dx=2, dy=2
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, openDoorCmd("scn", 3, 3), st); err == nil {
		t.Fatal("want error opening a door two squares away on both axes")
	}
	if err := gateway.Authorize(p, closeDoorCmd("scn", 3, 3), st); err == nil {
		t.Fatal("want error closing a door two squares away on both axes")
	}
}

// TestAuthorizePlayerMayNotWorkADoorTwoSquaresOffOnOneAxis holds each bound
// from above on its own. Keep the other delta at 1 in every row: at 2 on both
// axes either bound alone refuses.
// VTT-149
func TestAuthorizePlayerMayNotWorkADoorTwoSquaresOffOnOneAxis(t *testing.T) {
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, openDoorCmd("scn", 3, 3), doorFixture(4, 4)); err != nil {
		t.Fatalf("fixture: a token one square off on each axis must be allowed: %v", err)
	}
	for _, c := range []struct {
		name       string
		tokX, tokY int32
	}{
		{"dx 1, dy 2", 4, 5},
		{"dx 2, dy 1", 5, 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := doorFixture(c.tokX, c.tokY)
			if err := gateway.Authorize(p, openDoorCmd("scn", 3, 3), st); err == nil {
				t.Fatalf("opening the door at (3,3) from (%d,%d) was allowed", c.tokX, c.tokY)
			}
			if err := gateway.Authorize(p, closeDoorCmd("scn", 3, 3), st); err == nil {
				t.Fatalf("closing the door at (3,3) from (%d,%d) was allowed", c.tokX, c.tokY)
			}
		})
	}
}

// --- set_viewpoint: which shoulders exist (visibility Task 6) -------------

// TestAuthorizeSpectatorMayNotPerchOnAnNpc is the direction the matrix cell
// cannot prove. Its spectator cell is true because commandFor names an actor
// that reads as a party member; this asks the same question about the Goblin
// Archer and requires Authorize itself — not a menu, not a client — to say no.
// VTT-181
func TestAuthorizeSpectatorMayNotPerchOnAnNpc(t *testing.T) {
	st := ownershipFixture()
	// An actor with an EMPTY control set: DM/agent only, which is what "NPC"
	// means everywhere else in this file (see authorizeTokenOwnership).
	st.Actors["act-goblin-archer"] = &vttv1.Actor{ActorId: "act-goblin-archer", Name: "Goblin Archer"}

	p := &identity.Participant{ID: "s-1", Role: identity.RoleSpectator}
	if err := gateway.Authorize(p, setViewpointCmd("act-goblin-archer"), st); err == nil {
		t.Fatal("a spectator perched on the Goblin Archer would watch the ambush from " +
			"inside it: Authorize must refuse the perch")
	}
	// The control: the same spectator, the same command, an actor a player
	// controls. Without this the test above would pass against an Authorize
	// that refused every perch there is.
	if err := gateway.Authorize(p, setViewpointCmd("a1"), st); err != nil {
		t.Fatalf("a spectator may ride a party member's shoulder: %v", err)
	}
}

// --- use_ability / remove_condition actor ownership (Task 6) --------------
// Same shape as the move_token ownership tests above, checked against the
// actor's controller_ids directly, with no token between (SPEC-013).

// VTT-144
func TestAuthorizePlayerUseAbilityOwnActorOK(t *testing.T) {
	st := ownershipFixture()
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, useAbilityCmd("a1"), st); err != nil {
		t.Fatalf("want nil error using an ability as one's own controlled actor, got %v", err)
	}
}

// VTT-144
func TestAuthorizePlayerUseAbilityOtherActorDenied(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		// The SET too, not the scalar alone. controls() reads only the set,
		// so a scalar-only fixture is denied for being UNOWNED — which makes
		// this a duplicate of the controllerless test and silently unpins
		// "another participant controls it".
		ControllerId:  "someone-else",
		ControllerIds: []string{"someone-else"},
	}
	withOwnPartyMember(st, "p-1")
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, useAbilityCmd("a1"), st); err == nil {
		t.Fatal("want error using an ability as an actor controlled by another participant")
	}
}

// VTT-143
func TestAuthorizePlayerUseAbilityControllerlessActorDenied(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{ActorId: "a1", Name: "Hero"} // ControllerId empty = DM/agent only
	withOwnPartyMember(st, "p-1")
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, useAbilityCmd("a1"), st); err == nil {
		t.Fatal("want error using an ability as a controllerless actor")
	}
}

// VTT-144
func TestAuthorizePlayerUseAbilityUnknownActorDenied(t *testing.T) {
	st := withOwnPartyMember(engine.NewState(), "p-1")
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, useAbilityCmd("no-such-actor"), st); err == nil {
		t.Fatal("want error using an ability as an unknown actor")
	}
}

// VTT-144
func TestAuthorizePlayerRemoveConditionOwnActorOK(t *testing.T) {
	st := ownershipFixture()
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, removeConditionCmd("a1"), st); err != nil {
		t.Fatalf("want nil error removing a condition from one's own controlled actor, got %v", err)
	}
}

// VTT-144
func TestAuthorizePlayerRemoveConditionOtherActorDenied(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		// The SET too, not the scalar alone. controls() reads only the set,
		// so a scalar-only fixture is denied for being UNOWNED — which makes
		// this a duplicate of the controllerless test and silently unpins
		// "another participant controls it".
		ControllerId:  "someone-else",
		ControllerIds: []string{"someone-else"},
	}
	withOwnPartyMember(st, "p-1")
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, removeConditionCmd("a1"), st); err == nil {
		t.Fatal("want error removing a condition from an actor controlled by another participant")
	}
}

// TestAuthorizeUnknownCommandDeniedForEveryRole is the default-deny case:
// an empty/unset ClientCommand oneof is not in commandRoles at all, so it
// must be denied regardless of role.
// VTT-138
func TestAuthorizeUnknownCommandDeniedForEveryRole(t *testing.T) {
	st := withOwnPartyMember(engine.NewState(), "p-1")
	roles := []identity.Role{identity.RoleDM, identity.RoleAgent, identity.RolePlayer, identity.RoleSpectator}
	for _, role := range roles {
		t.Run(string(role), func(t *testing.T) {
			p := &identity.Participant{ID: authzCaseID(role), Role: role}
			if err := gateway.Authorize(p, &vttv1.ClientCommand{}, st); err == nil {
				t.Fatalf("want error for empty command, role %s", role)
			}
		})
	}
}

// --- Task 3: control is a SET -------------------------------------------
//
// The tests below are the ones that would have passed for the wrong reason
// under the old scalar check. Each names a state only a SET can express.

// TestAuthorizeSecondControllerMayMoveTheToken is the point of the whole
// change. Under the scalar rule this participant was denied, because
// controller_id can only ever hold ONE of the two.
// VTT-142
func TestAuthorizeSecondControllerMayMoveTheToken(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		ControllerId:  "p-1", // mirrors controller_ids[0]
		ControllerIds: []string{"p-1", "p-2"},
	}
	st.Tokens["t1"] = engine.Token{ID: "t1", SceneID: "scn", ActorID: "a1"}

	for _, id := range []string{"p-1", "p-2"} {
		p := &identity.Participant{ID: id, Role: identity.RolePlayer}
		if err := gateway.Authorize(p, moveTokenCmd("t1"), st); err != nil {
			t.Fatalf("participant %q is in controller_ids and must be allowed: %v", id, err)
		}
	}
}

// TestAuthorizeNonControllerStillDeniedWhenActorIsShared guards the direction
// that matters more: widening to a set must not widen to EVERYONE.
// VTT-142
func TestAuthorizeNonControllerStillDeniedWhenActorIsShared(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		ControllerId:  "p-1",
		ControllerIds: []string{"p-1", "p-2"},
	}
	st.Tokens["t1"] = engine.Token{ID: "t1", SceneID: "scn", ActorID: "a1"}
	withOwnPartyMember(st, "p-3")

	p := &identity.Participant{ID: "p-3", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, moveTokenCmd("t1"), st); err == nil {
		t.Fatal("a participant absent from controller_ids must be denied")
	}
}

// TestAuthorizeDMMayActOnAnActorAPlayerControls pins the property Patrik
// called out as non-negotiable: the DM can always grab a character token,
// even while a player controls it, WITHOUT revoking that player's control.
//
// It holds because ownership is consulted for RolePlayer only. That is easy
// to break by "tidying" the ownership check to run for every role, which
// reads like a tightening and would silently lock the DM out of every
// assigned character mid-session.
// VTT-147
func TestAuthorizeDMMayActOnAnActorAPlayerControls(t *testing.T) {
	st := ownershipFixture() // a1 controlled by p-1
	for _, role := range []identity.Role{identity.RoleDM, identity.RoleAgent} {
		p := &identity.Participant{ID: "someone-else", Role: role}
		if err := gateway.Authorize(p, moveTokenCmd("t1"), st); err != nil {
			t.Fatalf("%s must be able to act on a player-controlled actor: %v", role, err)
		}
		if err := gateway.Authorize(p, useAbilityCmd("a1"), st); err != nil {
			t.Fatalf("%s must be able to act AS a player-controlled actor: %v", role, err)
		}
	}
	// And the player keeps control throughout — grabbing is not a transfer.
	if ids := st.Actors["a1"].GetControllerIds(); len(ids) != 1 || ids[0] != "p-1" {
		t.Fatalf("controller_ids = %v, want [p-1] untouched by the DM acting", ids)
	}
}

// TestAuthorizePlayerRevokeSelfOK: a player may put a character down.
// VTT-145
func TestAuthorizePlayerRevokeSelfOK(t *testing.T) {
	st := ownershipFixture()
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, revokeActorControlCmd("p-1"), st); err != nil {
		t.Fatalf("a player naming THEMSELVES must be allowed to revoke: %v", err)
	}
}

// TestAuthorizePlayerRevokeOtherParticipantDenied is the other half, and the
// half that makes the player row a guard rather than an opening: a player may
// not take a character from someone else.
// VTT-145
func TestAuthorizePlayerRevokeOtherParticipantDenied(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		ControllerId:  "p-1",
		ControllerIds: []string{"p-1", "p-2"},
	}
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, revokeActorControlCmd("p-2"), st); err == nil {
		t.Fatal("a player naming ANOTHER participant must be denied — that is taking, not putting down")
	}
}

// TestAuthorizePlayerRevokeSelfOnAnActorTheyDoNotControlDenied closes the gap
// between "names themselves" and "has anything to give up". Without it, the
// self-check alone would let any player issue revoke against any actor.
// VTT-146
func TestAuthorizePlayerRevokeSelfOnAnActorTheyDoNotControlDenied(t *testing.T) {
	st := withOwnPartyMember(ownershipFixture(), "p-9") // a1 controlled by p-1, NOT p-9
	p := &identity.Participant{ID: "p-9", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, revokeActorControlCmd("p-9"), st); err == nil {
		t.Fatal("a player must not revoke control they never held")
	}
}

// TestAuthorizeEmptyParticipantMatchesNothing pins the guard in controls().
//
// Defence in depth, deliberately: T2's fold filters empty ids out of
// controller_ids, so this state should be unreachable through engine.Apply.
// It is built DIRECTLY here because that is the point — if an empty id ever
// reached state by a route the fold does not own, an empty participant id
// matching it would hand a stranger every such actor at the table. The two
// guards are independent, and this one is authz's own.
// VTT-148
func TestAuthorizeEmptyParticipantMatchesNothing(t *testing.T) {
	st := engine.NewState()
	st.Actors["a1"] = &vttv1.Actor{
		ActorId: "a1", Name: "Hero",
		ControllerIds: []string{""}, // only the fold's failure could produce this
	}
	st.Tokens["t1"] = engine.Token{ID: "t1", SceneID: "scn", ActorID: "a1"}

	p := &identity.Participant{ID: "", Role: identity.RolePlayer}
	if err := gateway.Authorize(p, moveTokenCmd("t1"), st); err == nil {
		t.Fatal("an empty participant id must never match an empty entry in controller_ids")
	}
}

// TestAuthorizeDMMayRevokeAnotherParticipantsControl is the half of §3.2 that
// the ownership tests cannot reach: grant/revoke route through
// authorizeSelfRevoke, not through the ownership helpers.
//
// The motivating case from spec §1 — a player leaves and the DM reclaims their
// character — needs the DM to name SOMEONE ELSE on an actor the DM does not
// control. Both those things are exactly what the player self-check forbids,
// so the DM's bypass of that check is load-bearing, and until this test existed
// it could be removed with the whole suite still green: every role in the
// matrix test runs as "p-1", so the DM and agent revoke cells passed the
// self-check VACUOUSLY rather than by bypassing it.
// VTT-147
func TestAuthorizeDMMayRevokeAnotherParticipantsControl(t *testing.T) {
	st := ownershipFixture() // a1 controlled by p-1
	for _, role := range []identity.Role{identity.RoleDM, identity.RoleAgent} {
		p := &identity.Participant{ID: "someone-else", Role: role}
		if err := gateway.Authorize(p, revokeActorControlCmd("p-1"), st); err != nil {
			t.Fatalf("%s must be able to revoke ANOTHER participant's control: %v", role, err)
		}
		if err := gateway.Authorize(p, grantActorControlCmd("p-2"), st); err != nil {
			t.Fatalf("%s must be able to grant control of a player-held actor: %v", role, err)
		}
	}
}

// --- promotion may not reach dm or agent (spec §3.1a) -----------------------

// VTT-899 VTT-900
func TestPromotionMayOnlyMakeASpectator(t *testing.T) {
	// The escalation path this guard exists to close: a shared join link mints
	// SPECTATORS, so if promotion could reach dm or agent, that link would be
	// a route to full authority in two steps — exactly what admitting people
	// as spectators is for. Minting a DM stays with `vtt invite`, out of band.
	st := ownershipFixture()
	dm := &identity.Participant{ID: "p-dm", Role: identity.RoleDM}

	if err := gateway.Authorize(dm, promoteCmd("p-2", "spectator"), st); err != nil {
		t.Fatalf("a DM must be able to make a participant a spectator: %v", err)
	}
	const byGrant = "A participant becomes a player when given a character."
	if err := gateway.Authorize(dm, promoteCmd("p-2", "player"), st); err == nil || err.Error() != byGrant {
		t.Fatalf("a promotion to player answered %v, want %q", err, byGrant)
	}
	for _, role := range []string{"dm", "agent"} {
		if err := gateway.Authorize(dm, promoteCmd("p-2", role), st); err == nil {
			t.Fatalf("promotion to %q must be refused even for a DM — the join link would "+
				"otherwise reach full authority in two steps", role)
		}
	}
	// And a role that is not a role at all.
	if err := gateway.Authorize(dm, promoteCmd("p-2", "superuser"), st); err == nil {
		t.Fatal("an unknown role must be refused")
	}
}

// VTT-899
func TestAnAgentMayNotPromoteAnyoneToDMOrAgent(t *testing.T) {
	// Keep the issuer an agent: an agent is an LLM's seat, and a promotion to dm
	// it could issue would make one injected tool call a permanent takeover. The
	// DM-shaped bypasses are TestPromotionMayOnlyMakeASpectator's
	// (SPEC-009, SPEC-013).
	st := ownershipFixture()
	agent := &identity.Participant{ID: "p-agent", Role: identity.RoleAgent}

	for _, role := range []string{"dm", "agent"} {
		if err := gateway.Authorize(agent, promoteCmd("p-2", role), st); err == nil {
			t.Fatalf("an agent must not be able to promote anyone to %q — one injected "+
				"tool call would otherwise be a permanent takeover", role)
		}
	}
	// AND THE POSITIVE HALF, so this cannot pass by refusing everything: the
	// agent is genuinely authorized to promote, which is what makes the two
	// refusals above a boundary rather than a blanket denial.
	if err := gateway.Authorize(agent, promoteCmd("p-2", "spectator"), st); err != nil {
		t.Fatalf("an agent must still be AUTHORIZED to make a participant a spectator: %v", err)
	}
}

// VTT-027
func TestASpectatorCannotPromoteItself(t *testing.T) {
	// NOT the same test as "a spectator cannot promote". The participant id in
	// the COMMAND and the id on the CONNECTION are different fields, and
	// confusing them is how revoke_actor_control's self-check nearly shipped
	// unpinned. Self-promotion is the case the spectator default exists to
	// prevent, so it gets its own assertion.
	st := ownershipFixture()
	me := &identity.Participant{ID: "p-self", Role: identity.RoleSpectator}
	if err := gateway.Authorize(me, promoteCmd("p-self", "player"), st); err == nil {
		t.Fatal("a spectator promoting ITSELF must be refused — anyone through the shared " +
			"link could otherwise make themselves a player")
	}
}

// TestEveryClientCommandHasRoleCells is the authz twin of
// TestEveryClientCommandConverts, and it exists because commandName and
// commandRoles are both HAND-WRITTEN LISTS over a oneof that grows.
//
// The failure mode is quieter than a missing conversion arm and so easier to
// ship: an unlisted command resolves to the empty name, misses commandRoles,
// and is denied for EVERY role. Fail-closed, which is the right direction —
// but the command is then advertised on the wire and through MCP while being
// impossible for anyone to issue, and the only symptom is a DM being told they
// "may not issue \"\"".
//
// The matrix beside this cannot catch it: its count is a literal, so a
// command added without cells leaves the count untouched and every existing
// case still passes. Reflection over the oneof is what makes forgetting
// impossible rather than merely unlikely.
//
// THE EXEMPTION LIST IS GONE, and its absence is the stronger statement.
// A `noRoleCells` map stood here from 2026-08-30 to 2026-08-31 holding exactly
// one name, retract_events, for the single day the contract still advertised a
// command no seat could issue. It exempted the commandRoles half only, never
// the commandName round-trip, precisely because a command nobody may issue
// still has to be NAMED when it is refused. That day ended when the oneof arm
// went (Task 7 of spec 2026-08-30-retraction-leaves), and with no arm left to
// exempt there is nothing for the list to hold: every command in the oneof now
// takes both halves of this check with no way out. A future removal that needs
// the hatch back can reintroduce it — deliberately, and with the same rule
// that it must not outlive the removal it belongs to.
func TestEveryClientCommandHasRoleCells(t *testing.T) {
	oneof := (&vttv1.ClientCommand{}).ProtoReflect().Descriptor().Oneofs().ByName("command")
	if oneof == nil {
		t.Fatal("vttv1.ClientCommand has no \"command\" oneof")
	}
	for i := range oneof.Fields().Len() {
		name := string(oneof.Fields().Get(i).Name())
		t.Run(name, func(t *testing.T) {
			// The name must round-trip through commandName, or authorization
			// is deciding about a command it cannot identify.
			if got := gateway.CommandNameForTest(commandFor(t, name)); got != name {
				t.Fatalf("commandName resolved %q to %q — an unlisted arm is denied for "+
					"every role, so this command is advertised and unusable", name, got)
			}
			if !gateway.HasRoleCellsForTest(name) {
				t.Fatalf("%q has no row in commandRoles, so no role may issue it", name)
			}
		})
	}
}

// VTT-038
func TestNoEventPayloadNamesARole(t *testing.T) {
	// Walks every message reachable from the payload oneof, recursively, and
	// refuses any field whose name contains "role". The Envelope's own fields
	// are NOT walked: actor_role sits there on purpose, a stamp about the
	// issuer that nothing folding an event reads.
	oneof := (&vttv1.Envelope{}).ProtoReflect().Descriptor().Oneofs().ByName("payload")
	if oneof == nil {
		t.Fatal("vttv1.Envelope has no \"payload\" oneof")
	}
	for i := range oneof.Fields().Len() {
		arm := oneof.Fields().Get(i)
		t.Run(string(arm.Name()), func(t *testing.T) {
			refuseRoleFields(t, arm.Message(), map[protoreflect.FullName]bool{})
		})
	}
}

// refuseRoleFields reports every field under md whose name contains "role",
// descending into message-typed fields once each.
func refuseRoleFields(t *testing.T, md protoreflect.MessageDescriptor, seen map[protoreflect.FullName]bool) {
	t.Helper()
	if seen[md.FullName()] {
		return
	}
	seen[md.FullName()] = true
	fields := md.Fields()
	for i := range fields.Len() {
		fd := fields.Get(i)
		if strings.Contains(strings.ToLower(string(fd.Name())), "role") {
			t.Errorf("%s.%s names a role — a role lives beside the credential, never in an event payload",
				md.FullName(), fd.Name())
		}
		if fd.Message() != nil {
			refuseRoleFields(t, fd.Message(), seen)
		}
	}
}

// TestEveryPlayerCommandHasARule diffs the two halves of the authorization
// policy against each other, which nothing did until 2026-09-12.
//
// commandRoles says which ROLES may issue a command; playerRules says what a
// player additionally has to own, control or stand next to. The second used to
// be a switch with no default, falling through to `return nil` — so a command
// that granted a player cell and had no ownership arm was permitted
// unconditionally. TestEveryClientCommandHasRoleCells cannot see that: it asks
// whether a command has a role row, not whether a player row was ruled on.
//
// THE ARM THAT NOW REFUSES IS THE FIX. This test is the consistency half, and
// measured, it is not the only thing that would catch a forgotten rule — the
// 88-cell matrix beside it catches one too, by flipping that cell to denied.
// What this adds is the two cases the matrix cannot reach: a player cell with
// no matrix row, and a rule outliving the cell it was written for.
//
// SEVEN COMMANDS GRANT A PLAYER CELL AND SIX RESTRICTED THEM. The seventh,
// add_narration, was deliberate and its reasoning was written on commandRoles'
// own row — but the reasoning was the only thing standing between "decided" and
// "forgotten", and a comment is not a gate. It is an entry in playerRules now,
// spelled unrestricted, so the next command to want that answer has to say it
// in the same place as the six that do not.
func TestEveryPlayerCommandHasARule(t *testing.T) {
	players := gateway.PlayerCommandsForTest()
	ruled := gateway.PlayerRuleCommandsForTest()

	has := map[string]bool{}
	for _, name := range ruled {
		has[name] = true
	}
	for _, name := range players {
		if !has[name] {
			t.Errorf("commandRoles lets a player issue %q and playerRules does not decide it — "+
				"the player half now refuses what it cannot rule on, so this command is "+
				"unusable rather than unguarded, but it is one or the other", name)
		}
	}

	// AND THE REVERSE, because a rule for a command no player may issue is
	// either a leftover or a role cell somebody removed and forgot to follow.
	allowed := map[string]bool{}
	for _, name := range players {
		allowed[name] = true
	}
	for _, name := range ruled {
		if !allowed[name] {
			t.Errorf("playerRules decides %q and commandRoles does not let a player issue it — "+
				"a rule with nothing to rule on", name)
		}
	}
}

// TestAPlayerCommandNobodyRuledOnIsRefused drives the arm the fix added.
//
// It cannot be reached through Authorize while the two tables agree — which
// TestEveryPlayerCommandHasARule requires — so without this the refusal would
// be a guard nobody drives, the shape this repo has been bitten by before.
// VTT-150
func TestAPlayerCommandNobodyRuledOnIsRefused(t *testing.T) {
	p := &identity.Participant{ID: "p-1", Role: identity.RolePlayer}
	err := gateway.AuthorizeUndecidedForTest(p, "a_command_nobody_ruled_on")
	if err == nil {
		t.Fatal("a player command with no rule was permitted — the fall-through this " +
			"replaced is exactly the leak direction: allowed by default")
	}
	if !errors.Is(err, gateway.ErrUnauthorized) {
		t.Errorf("refusal is %v, want it to read as ErrUnauthorized so the gateway maps it "+
			"to the same CommandResult every other refusal produces", err)
	}
	// The name must appear: a refusal that does not say what was refused sends
	// whoever reads the log looking through every command in the table.
	if !strings.Contains(err.Error(), "a_command_nobody_ruled_on") {
		t.Errorf("refusal %q does not name the command", err)
	}
}

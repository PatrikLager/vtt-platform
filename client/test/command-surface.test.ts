import "./support/dom"; // see that module: registers once, keeps real fetch/WebSocket

import { test, expect } from "bun:test";
import { create } from "@bufbuild/protobuf";
import { ClientCommandSchema, CommandResultSchema } from "../../contract/gen/ts/vtt/v1/commands_pb";
import * as commands from "../src/commands";
import { newState, type State } from "../src/state";
import { ActorKind, Question_Kind, Stance, UseAskedSchema } from "../../contract/gen/ts/vtt/v1/events_pb";
import type { Ability, Me } from "../src/metadata";
import { renderDMConsole } from "../src/view/dm";
import { renderPlayerPanel, type PlayerUIState } from "../src/view/player";
import { renderQuestion } from "../src/view/question";
import { NOVEMBER, abilityRefs } from "./support/held";

/**
 * WHERE A HUMAN REACHES EACH COMMAND.
 *
 * maps-as-geometry shipped with three commands (open_door, close_door,
 * load_map) that only the MCP agent could send: the web client had no builder
 * and no control, and nothing anywhere said so. Three arcs later it was still
 * true. This table is what says so.
 *
 * A count would rot by addition — the failure this table exists to prevent —
 * so nothing here asserts how many commands there are. It asserts that the
 * generated oneof and this table name the same set.
 */
type Surface =
  | "dm-console"
  | "player-panel"
  | "board"
  | "spectator"
  | "join-flow"
  // The form of an open question, drawn over the panel and the console.
  | "question"
  // CURRENTLY UNUSED, and kept deliberately — the same gravestone
  // internal/gateway/authz_test.go carries where its `noRoleCells` exemption
  // map stood. The variant arrived with this table (`a9bb0b0`); its only user
  // was ever the `retractEvents` row, which Task 3 of
  // docs/superpowers/plans/2026-08-31-retraction-leaves.md (`d3e2f28`) wrote
  // when retract_events became the one command no seat could issue, and Task 7
  // (`59542e1`) deleted along with the oneof arm itself. Every command in the
  // oneof now has a human surface with no way out.
  //
  // THE MACHINERY STAYS because the hatch is what makes "every command has a
  // surface" affordable to keep honest: the next command that genuinely nobody
  // can issue must be declarable, and it must cost a written `why`. What does
  // NOT stay is a guard that passes because its set is empty — see "a command
  // nobody can issue must say why" below, which now asserts the variant is
  // either used or provably unused rather than filtering an empty set and
  // reporting green.
  | "not-user-issued";

export const COMMAND_SURFACE: Record<
  string,
  {
    surface: Surface;
    /**
     * The control's data-action, for the panels. Task 4 fills these in and
     * asserts each one renders; declared here so the shape does not change
     * under a later task.
     *
     * MATCHED EXACTLY (controlExistsFor below), not by prefix — a prefix
     * match here would let a renamed action string (`"create-scene"` typo'd
     * to `"create-scene-v2"`, `"use-ability"` widened to
     * `"use-ability-target"`) keep passing, since the new string still
     * STARTS WITH the old one. Fix round 1 (2026-08-30) demonstrated exactly
     * that hole against the first draft of this table, which matched every
     * entry by prefix. Only `dynamic: true` below opts an entry OUT of exact
     * matching, and only the entries drawn once per roster row need to.
     */
    action?: string;
    /**
     * True for the entries whose control's data-action is not a single
     * literal string: dm.ts renders promoteParticipant and removeParticipant
     * per roster row as `demote-${participantId}` and `boot-${participantId}`
     * (dm-view.test.ts pins those exact dynamic strings), so no fixed action
     * string ever appears in the DOM for them.
     * `action` for such an entry is a PATTERN PREFIX, matched by
     * controlExistsFor as `^${action}.+` (at least one character after the
     * prefix, so the bare prefix itself — a row nobody renders — does not
     * count as a match) rather than by equality. Every other entry has no
     * reason to set this and is matched exactly.
     */
    dynamic?: true;
    /** Required when surface is "not-user-issued", and only then. */
    why?: string;
  }
> = {
  startSession: { surface: "dm-console", action: "start-session" },
  endSession: { surface: "dm-console", action: "end-session" },
  placeToken: { surface: "dm-console", action: "place-token" },
  describeToken: { surface: "dm-console", action: "describe-token" },
  addActor: { surface: "dm-console", action: "add-actor" },
  loadAdventure: { surface: "dm-console", action: "load-adventure" },
  loadMap: { surface: "dm-console", action: "load-map" },
  upsertNote: { surface: "dm-console", action: "upsert-note" },
  deleteNote: { surface: "dm-console", action: "delete-note" },
  addNarration: { surface: "dm-console", action: "add-narration" },
  // The Say's one Send carries a line and a whisper alike (/w in the console,
  // /dm in the panel).
  addWhisper: { surface: "dm-console", action: "add-narration" },
  removeCondition: { surface: "dm-console", action: "remove-condition" },
  addReference: { surface: "dm-console", action: "add-reference" },
  changeReference: { surface: "dm-console", action: "change-reference" },
  removeReference: { surface: "dm-console", action: "remove-reference" },
  addTeam: { surface: "dm-console", action: "add-team" },
  setStance: { surface: "dm-console", action: "set-stance" },
  setActorTeam: { surface: "dm-console", action: "set-actor-team" },
  replyToQuestion: { surface: "question", action: "reply" },
  breakOffUse: { surface: "question", action: "break-off-use" },
  grantActorControl: { surface: "dm-console", action: "grant-actor-control" },
  revokeActorControl: { surface: "dm-console", action: "revoke-actor-control" },
  promoteParticipant: { surface: "dm-console", action: "demote-", dynamic: true },
  removeParticipant: { surface: "dm-console", action: "boot-", dynamic: true },
  setJoinDoor: { surface: "join-flow" },
  rotateJoinLink: { surface: "join-flow" },
  moveToken: { surface: "board" },
  // A LIVE NEAR-MISS, recorded rather than fixed, because fixing it would
  // create the trap it warns about: dm.ts's join-door buttons ALREADY carry
  // data-action="open-door"/"close-door" while sending setJoinDoor (the
  // shared-link door, spec §2) — nothing to do with these two board
  // commands (the map-tile door, maps-as-geometry spec). Neither openDoor
  // nor closeDoor has an action here because board-surfaced commands never
  // do (they fire from a board click, not a button) and this test's filter
  // only looks at "dm-console"/"player-panel" rows. The moment either of
  // these two gains an `action` field, controlExistsFor would find the
  // JOIN-door button by that string and wrongly report the map-door command
  // reachable — a control that opens a different door entirely. Do NOT
  // rename the join-door actions to dodge this: client/e2e selects on
  // "open-door"/"close-door" exactly as they are today.
  openDoor: { surface: "board" },
  closeDoor: { surface: "board" },
  useAbility: { surface: "player-panel", action: "use-ability" },
  setViewpoint: { surface: "spectator" },
  // removeToken (retraction-leaves Task 8, fix round 1): a Remove button
  // beside Place token's own token-id input (view/dm.ts). This is a
  // restoration, not a new capability — Task 3 of this same branch deleted
  // the Undo group, and with it the only way a DM could take a token off the
  // board at all; this row and its control are what put that back.
  removeToken: { surface: "dm-console", action: "remove-token" },
  // removeActor (retraction-leaves Task 9): a Remove button beside Add
  // actor's own actor-id input (view/dm.ts), the same shape removeToken's
  // control has one group down. It gets a control for the reason Task 8's
  // review found for removeToken: this branch is the one that took the DM's
  // corrections away, and a removal the agent can issue and the DM cannot
  // reach is a capability the console loses on the branch that argues
  // corrections happen by appending.
  removeActor: { surface: "dm-console", action: "remove-actor" },
};

/** The oneof's case names, read from the generated descriptor. */
function commandCases(): string[] {
  const oneof = ClientCommandSchema.oneofs.find((o) => o.name === "command");
  if (!oneof) throw new Error("ClientCommand has no `command` oneof");
  return oneof.fields.map((f) => f.localName);
}

test("every command the contract defines has a declared human surface", () => {
  const declared = new Set(Object.keys(COMMAND_SURFACE));
  const missing = commandCases().filter((c) => !declared.has(c));
  expect(missing).toEqual([]);
});

test("the table declares nothing the contract does not define", () => {
  const defined = new Set(commandCases());
  const stale = Object.keys(COMMAND_SURFACE).filter((c) => !defined.has(c));
  expect(stale).toEqual([]);
});

test("a command nobody can issue must say why, so the hatch costs something", () => {
  // POSITIVE CONTROL FIRST, because this test filters a set that is empty
  // today: no row has used "not-user-issued" since `59542e1` deleted
  // retract_events from the oneof, so the assertion
  // below passes on a vacuum and would pass just as happily if the `why`
  // requirement were deleted outright. The rule is exercised against a
  // synthetic row instead, which is the only way it can be exercised at all
  // while the variant is unused.
  //
  // CHOSEN OVER "fail when the filtered set is empty", the other way to close
  // this. That guard would force a permanently fake row into the SHIPPED table
  // just to keep itself green — the stale artifact this file exists to avoid —
  // and it would red on the good news that every command is reachable. A
  // synthetic row inside the test costs nothing and tests the rule directly.
  const hatched: Record<string, { surface: Surface; why?: string }> = {
    ...COMMAND_SURFACE,
    ghostCommand: { surface: "not-user-issued" },
  };
  const bareWithGhost = Object.entries(hatched)
    .filter(([, v]) => v.surface === "not-user-issued" && !v.why?.trim())
    .map(([k]) => k);
  expect(bareWithGhost).toEqual(["ghostCommand"]);
  // ...and the same row WITH a reason is accepted, or the rule would be
  // "no command may ever take the hatch", which is not what it says.
  hatched["ghostCommand"] = { surface: "not-user-issued", why: "emitted by the server only" };
  expect(
    Object.entries(hatched)
      .filter(([, v]) => v.surface === "not-user-issued" && !v.why?.trim())
      .map(([k]) => k),
  ).toEqual([]);

  // THE REAL TABLE. Empty today; loud the day a row takes the hatch without
  // paying for it.
  const bare = Object.entries(COMMAND_SURFACE)
    .filter(([, v]) => v.surface === "not-user-issued" && !v.why?.trim())
    .map(([k]) => k);
  expect(bare).toEqual([]);
});

test("no command builder can create a scene, because the kernel does not make maps", () => {
  // Patrik, 2026-09-01: the kernel serves maps, it does not make them. A
  // create_scene is a ONE-SHOT command doing ITERATIVE work, so every mistake
  // is permanent — terrain authoring wants an editor, which is its own tool
  // and not an event-sourced kernel's job. This asserts the ABSENCE, so it is
  // written before the removal and must fail now.
  expect(Object.keys(commands).filter((k) => /createScene/i.test(k))).toEqual([]);
});

test("every command with a human surface has a builder in commands.ts", () => {
  // The builder's name is the case name: commands.ts has named them that way
  // since it was written, and this test is what keeps that true.
  const withoutBuilder = commandCases()
    .filter((c) => COMMAND_SURFACE[c]?.surface !== "not-user-issued")
    .filter((c) => typeof (commands as Record<string, unknown>)[c] !== "function");
  expect(withoutBuilder).toEqual([]);
});

test("no command builder can retract, because the platform cannot", () => {
  // Patrik, 2026-08-30: retraction leaves the platform. A retraction's purpose
  // is to make something not have happened, and it cannot do that — the player
  // read the log and knows what it said. This asserts the ABSENCE, so it was
  // written before the removal and failed until `59542e1` landed it; what it
  // does now is keep a builder from coming back.
  const retractors = Object.keys(commands).filter((k) => /retract/i.test(k));
  expect(retractors).toEqual([]);
});

// --- the control-level half (Task 4) ----------------------------------------
//
// The table above can name a surface without a real control ever existing for
// it — that was true of every dm-console/player-panel row until this task.
// The tests below render the ACTUAL panels against a fixture built to expose
// every group each one can show, and read the DOM rather than the table, so
// this cannot drift the way a second hand-maintained list would.

/**
 * A state rich enough to expose every group BOTH panels can render: a scene,
 * one actor the fixture participant controls with a token placed on it (so
 * player.ts's early "you control nothing" return never fires and the
 * targets/say-something sections build), and one condition on that actor (so
 * the DM console's "Remove condition" group — otherwise absent entirely,
 * per its own `if (condRow.length > 0)` — renders too), and one reference on
 * it, so the console's Catalogue group draws a change and a removal.
 */
function richState(): State {
  const st = newState();
  st.Scenes["s1"] = { ID: "s1", Name: "Hall", GridWidth: 4, GridHeight: 4 };
  st.Actors["a1"] = {
    actorId: "a1", name: "Hero", moduleId: "", attributes: {}, resources: {},
    categories: {}, perValue: {}, controllerId: "p-me", controllerIds: ["p-me"], teamId: "", kind: ActorKind.PARTY_MEMBER, 
    references: { "r-1": { entryId: "echo", place: "mike", state: "lima" } },
  };
  st.Tokens["t1"] = { ID: "t1", SceneID: "s1", ActorID: "a1", X: 1, Y: 1 };
  st.Conditions["a1"] = [{ ID: "prone", Source: "src", AppliedSeq: 1 }];
  // Two teams, so the Teams group draws a pair to set.
  st.Teams = {
    band: { Name: "The Band", Stances: { raiders: Stance.ENEMY } },
    raiders: { Name: "The Raiders", Stances: { band: Stance.ENEMY } },
  };
  return st;
}

/**
 * The DM console, rendered with adventures, maps, a joinLink, and a roster
 * holding one PLAYER, the one who controls a1 (so the demote-* row renders —
 * no row offers a promotion to player, and one row is enough to prove the
 * command has a reachable control at all). `open` picks which of the mutually
 * exclusive session groups shows: startSession and endSession can never both
 * render from one state (renderDMConsole's own `openSession ? [...] : [...]`),
 * so controlExistsFor below renders this fixture BOTH ways and searches across
 * both, rather than trying to make one state show both at once.
 */
function dmFixture(open: boolean): HTMLElement {
  const st = richState();
  if (open) st.Sessions.push({ ID: "sess-1", Name: "Night", StartSeq: 1, EndSeq: 0 });
  return renderDMConsole({
    st,
    adventures: [{ id: "adv-1", name: "Adventure" }],
    maps: [{ id: "map-1", name: "Map", gridWidth: 4, gridHeight: 4, cellPx: 64 }],
    abilities: [],
    // An entry and a place, so the Catalogue group draws an addition.
    catalogue: [{ id: "echo", name: "Echo", description: "", categories: {}, perValue: {}, form: "zulu", values: {} }],
    places: [{ key: "mike", name: "Mike", description: "", forms: ["zulu"], abilities: false, copies: true, states: ["lima"] }],
    guideFor: async () => null,
    participants: [{ participantId: "p-me", displayName: "Hero's Player" }],
    joinLink: { open: false, secret: "s3cret" },
    roster: [{ participantId: "p-me", name: "Hero's Player", role: "player" }],
    origin: "https://table.example",
    refreshSharing: () => {},
    // ok=true, not void: renderDMConsole's send field resolves to a real
    // CommandResult since 2026-09-02-art-is-a-flat-library Task 2
    // (client/src/view/dm.ts) — this fixture only cares that a command
    // FORM renders and dispatches, never what the server would answer.
    send: async () => create(CommandResultSchema, { ok: true }),
    rerender: () => {},
    notify: () => {},
    confirm: () => true,
    doorsArmed: false,
    toggleDoors: () => {},
  });
}

/**
 * The player panel, with one ability ARMED and a token in range of itself
 * (targetableTokens always includes the acting token at distance 0 — see
 * renderPlayerPanel's own comment on why that list can never be empty), so
 * the Targets section — the only place useAbility's control lives — builds.
 */
function playerFixture(): HTMLElement {
  const st = richState();
  const me: Me = { participantId: "p-me", name: "Hero's Player", role: "player" };
  const ability: Ability = { id: "poke", name: "Poke", range: 1, maxTargets: 1, usage: { kind: "atWill" } };
  const ui: PlayerUIState = { selectedActorId: "a1", selectedAbilityId: "poke", doorsArmed: false };
  st.Actors["a1"]!.references = { ...st.Actors["a1"]!.references, ...abilityRefs("poke") };
  return renderPlayerPanel(st, me, [ability], ui, async () => create(CommandResultSchema, { ok: true }), () => {},
    undefined, undefined, undefined, { places: [NOVEMBER] });
}

/** The form of a question asked of the DM, in the DM's window. */
function questionFixture(): HTMLElement {
  const st = richState();
  st.Waiting = create(UseAskedSchema, {
    useId: "use-1", soFar: { actorId: "a1", abilityId: "poke" },
    question: { ordinal: 1, kind: Question_Kind.RULING, wording: "Is it dark?", options: [{ label: "yes", name: "Yes" }] },
  });
  return renderQuestion({
    st, me: { participantId: "p-dm", name: "DM", role: "dm" }, abilities: [],
    ui: { selectedActorId: "", selectedAbilityId: "", doorsArmed: false },
    send: async () => create(CommandResultSchema, { ok: true }), rerender: () => {}, notify: () => {}, confirm: () => true,
  })!;
}

/**
 * Whether commandName's declared action renders SOMEWHERE across the
 * fixtures above. Looks the action up from COMMAND_SURFACE itself, so a
 * command declared with no action at all (the gap this task closes) reads as
 * unreachable rather than throwing — exactly the failure mode Step 2 of the
 * brief describes as the working list for this task.
 */
function controlExistsFor(commandName: string): boolean {
  const decl = COMMAND_SURFACE[commandName];
  const action = decl?.action;
  if (!decl || action === undefined) return false;
  // EXACT by default (`v === action`); PATTERN only for the one entry
  // declared `dynamic: true`, and even then it requires at least one
  // character after the prefix (`^${action}.+`) so the bare prefix string
  // itself — a row nothing ever renders — cannot count as a match. A CSS
  // attribute selector cannot express "at least one more character", which
  // is why this reads every data-action value and tests it in JS rather
  // than querying `[data-action^="..."]` directly.
  const pattern = decl.dynamic ? new RegExp(`^${action}.+`) : null;
  const matches = (value: string): boolean => (pattern ? pattern.test(value) : value === action);
  return [dmFixture(false), dmFixture(true), playerFixture(), questionFixture()].some((node) =>
    Array.from(node.querySelectorAll<HTMLElement>("[data-action]")).some((el) =>
      matches(el.dataset["action"] ?? ""),
    ),
  );
}

test("every command surfaced in a panel has a control a person can reach", () => {
  // Renders the real panels and looks for the real controls, so this table
  // cannot drift from the UI: the assertion reads the DOM, not the table.
  const unreachable = Object.entries(COMMAND_SURFACE)
    .filter(([, v]) => v.surface === "dm-console" || v.surface === "player-panel" || v.surface === "question")
    .filter(([name]) => !controlExistsFor(name))
    .map(([name]) => name);
  expect(unreachable).toEqual([]);
});

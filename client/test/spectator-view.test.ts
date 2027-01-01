import "./support/dom"; // see that module: registers once, keeps real fetch/WebSocket

import { test, expect, afterEach, spyOn } from "bun:test";
import { create, type DescMessage } from "@bufbuild/protobuf";
import {
  EnvelopeSchema, SessionStartedSchema, SessionEndedSchema, SceneCreatedSchema,
  ActorAddedSchema, TokenPlacedSchema, TokenMovedSchema, NarrationAddedSchema,
  NoteUpsertedSchema, NoteDeletedSchema, ConditionAppliedSchema,
  ConditionRemovedSchema, ResourceChangedSchema, AbilityUsedSchema,
  AttackRolledSchema, AdventureLoadedSchema, SceneSeenSchema,
  TokenRemovedSchema, ActorRemovedSchema, TokenHiddenSchema, TokenDescribedSchema,
  ActorControlGrantedSchema, ActorControlRevokedSchema, DoorOpenedSchema, DoorClosedSchema,
  WhisperAddedSchema, ResourceAddedSchema, ResourceRemovedSchema,
  RulesetNamedSchema, ReferenceAddedSchema, ReferenceRemovedSchema, ReferenceChangedSchema,
  TeamAddedSchema, StanceChangedSchema, ActorTeamChangedSchema, type Envelope,
  UseAskedSchema, UseRepliedSchema, UseBrokenOffSchema, QuestionClosedSchema,
} from "../../contract/gen/ts/vtt/v1/events_pb";
import { renderSpectator, describe as describeEvent, CELL, boardCamera, paneSize,
  DEFAULT_PANE_W, DEFAULT_PANE_H, type ViewExtras } from "../src/view/spectator";
import { newState, type State } from "../src/state";
import { fold } from "../src/fold";
import { ActorKind, NoteVisibility, Stance } from "../../contract/gen/ts/vtt/v1/events_pb";
import { renderPlayerPanel, type PlayerUIState } from "../src/view/player";
import type { Ability, Me, Property } from "../src/metadata";
import type { ClientCommand, CommandResult } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { paint, missingTileColors, type ImageMap } from "../src/view/canvas";
import { worldFromScreen } from "../src/view/camera";
import { cellFromPoint, type Geometry } from "../src/view/grid";
import { UNNAMED, namer } from "../src/view/naming";
import { ok, refused, held, settle } from "./support/answers";
import { NOVEMBER, abilityRefs } from "./support/held";
import { forgetTheSay, sayConsole } from "./support/say";
import { record } from "./support/ceiling";

afterEach(forgetTheSay);

/** Move an actor's control to someone else, mirror and set together. */
function reassign(a: { controllerId: string; controllerIds: string[] }, to: string): void {
  a.controllerId = to;
  a.controllerIds = [to];
}


const env = (seq: number, payload: Envelope["payload"]): Envelope =>
  create(EnvelopeSchema, { eventId: `e${seq}`, sequence: BigInt(seq), payload });

function world(): State {
  const st = newState();
  st.Scenes["s1"] = { ID: "s1", Name: "The Hall", GridWidth: 6, GridHeight: 4 };
  st.Actors["a1"] = {
    actorId: "a1", name: "Lera", moduleId: "", attributes: {},
    resources: { vigor: { current: 3, max: 10 } }, categories: {}, perValue: {}, controllerId: "p-me", controllerIds: ["p-me"], teamId: "", kind: ActorKind.PARTY_MEMBER, references: abilityRefs("jab", "poke", "m", "swing", "surge"),
  };
  st.Tokens["t1"] = { ID: "t1", SceneID: "s1", ActorID: "a1", X: 2, Y: 1 };
  st.Conditions["a1"] = [{ ID: "dazed", Source: "dm", AppliedSeq: 4 }];
  st.Notes["k"] = { Title: "A Note", Text: "body text", UpdatedSeq: 5, Visibility: NoteVisibility.PUBLIC };
  st.Sessions = [{ ID: "sess-1", Name: "Night One", StartSeq: 1, EndSeq: 0 }];
  return st;
}

function render(st: State, log: Envelope[] = [], extras: ViewExtras = {}): HTMLElement {
  const root = document.createElement("div");
  renderSpectator(root, st, log, "connected", extras);
  return root;
}

const DM: ViewExtras = { ticker: true };

test("the board draws a disc per token, with its initial", () => {
  const root = render(world());
  const tokens = root.querySelectorAll(".token");
  expect(tokens).toHaveLength(1);
  expect(root.querySelector(".initial")?.textContent).toBe("L");
});

// VTT-816
test("every resource shows as a current/max chip, named on hover", () => {
  const chip = render(world(), [], { dm: true }).querySelector(".chip") as HTMLElement;
  expect(chip.textContent).toBe("3/10");
  // The NAME is the tooltip, never abbreviated onto the face.
  expect(chip.title).toBe("vigor");
});

test("every condition shows as a dot carrying its name", () => {
  const dot = render(world()).querySelector(".dot") as HTMLElement;
  expect(dot.title).toBe("dazed");
});

test("a token is positioned by its grid coordinates, through the board camera", () => {
  // world()'s scene is 6x4, whose fit is scale 640/264 (binds on width) with
  // a non-zero offsetY -- NOT scale 1 / offset 0, so this cannot pass simply
  // because the camera was skipped. See boardCamera and fix round 1's finding.
  const tok = render(world()).querySelector(".token") as HTMLElement;
  const cam = boardCamera(6, 4);
  const px = (s: string) => parseFloat(s.replace("px", ""));
  expect(px(tok.style.left)).toBeCloseTo(2 * CELL * cam.scale + cam.offsetX, 6); // x=2
  expect(px(tok.style.top)).toBeCloseTo(1 * CELL * cam.scale + cam.offsetY, 6); // y=1
});

test("notes render with title and body", () => {
  const notes = render(world()).querySelector(".notes")!;
  expect(notes.textContent).toContain("A Note");
  expect(notes.textContent).toContain("body text");
});

// VTT-230
test("the notes panel marks every note that is not public as DM only", () => {
  const st = world();
  st.Notes = {
    pub: { Title: "Pub", Text: "p", UpdatedSeq: 1, Visibility: NoteVisibility.PUBLIC },
    sec: { Title: "Sec", Text: "s", UpdatedSeq: 2, Visibility: NoteVisibility.SECRET },
    none: { Title: "None", Text: "n", UpdatedSeq: 3, Visibility: NoteVisibility.UNSPECIFIED },
  };
  const byTitle = new Map(
    Array.from(render(st).querySelectorAll(".note")).map((n) => [n.querySelector("h3")!.firstChild!.textContent, n]),
  );
  for (const title of ["Sec", "None"]) {
    expect(byTitle.get(title)!.classList.contains("secret")).toBe(true);
    expect(byTitle.get(title)!.querySelector("h3 .secret-tag")?.textContent).toBe("DM only");
  }
  expect(byTitle.get("Pub")!.classList.contains("secret")).toBe(false);
  expect(byTitle.get("Pub")!.textContent).not.toContain("DM only");
});

test("an open session is named in the status bar", () => {
  expect(render(world()).querySelector(".session")?.textContent).toContain("Night One");
});

test("empty state reads honestly rather than rendering a blank panel", () => {
  const root = render(newState());
  expect(root.querySelector(".board")?.textContent).toContain("No scene");
  expect(root.querySelector(".feed")?.textContent).toContain("Nothing has happened");
  expect(root.querySelector(".notes")?.textContent).toContain("No notes");
});

// VTT-447
test("the ticker shows the newest event first", () => {
  const log = [
    env(1, { case: "sessionStarted", value: create(SessionStartedSchema, { name: "S" }) }),
    env(2, { case: "sceneCreated", value: create(SceneCreatedSchema, { sceneId: "s1", name: "H", gridWidth: 6, gridHeight: 4 }) }),
  ];
  const ticks = render(world(), log, DM).querySelectorAll(".tick");
  expect(ticks[0]!.textContent).toBe('scene "H"');
});

// VTT-393 VTT-447
test("each ticker row is its event's description alone, newest first", () => {
  const log = [
    env(1, { case: "sessionStarted", value: create(SessionStartedSchema, { name: "S" }) }),
    env(2, { case: "sceneCreated", value: create(SceneCreatedSchema, { sceneId: "s1", name: "H", gridWidth: 6, gridHeight: 4 }) }),
    env(3, { case: "tokenMoved", value: create(TokenMovedSchema, { tokenId: "t1", to: { x: 3, y: 4 } }) }),
  ];
  const ticks = Array.from(render(world(), log, DM).querySelectorAll(".ticker .tick"));
  expect(ticks.map((r) => r.textContent)).toEqual(["Lera moved to 3,4", 'scene "H"', "session started — S"]);
  for (const r of ticks) {
    expect(r.getAttributeNames()).toEqual(["class"]);
    expect(r.children.length).toBe(0);
  }
});

// VTT-448
test("the ticker is bounded — an all-night session must not render thousands of rows", () => {
  const log = Array.from({ length: 200 }, (_, i) =>
    env(i + 1, { case: "sessionStarted", value: create(SessionStartedSchema, { name: "S" }) }),
  );
  const ticks = render(world(), log, DM).querySelectorAll(".tick").length;
  expect(ticks).toBeLessThanOrEqual(40);
  // Paired lower bound: a ticker that rendered nothing at all would satisfy
  // the cap on its own, so the cap alone proves nothing.
  expect(ticks).toBeGreaterThan(0);
});

// VTT-821 VTT-818
test("the Events panel shows a move's reason, and the Story draws no move", () => {
  const log = [env(6, { case: "tokenMoved", value: create(TokenMovedSchema, {
    tokenId: "t1", to: { x: 3, y: 4 }, reason: "the floor gives way" }) })];
  const root = render(world(), log, DM);
  expect(root.querySelectorAll(".feed .beat")).toHaveLength(0);
  expect(root.querySelector(".ticker .tick")?.textContent).toBe("Lera moved to 3,4 — the floor gives way");
});

test("in-character speech is marked with its speaker; table talk is not", () => {
  const log = [
    env(1, { case: "narrationAdded", value: create(NarrationAddedSchema, { text: "Hi", as: "Goblin" }) }),
    env(2, { case: "narrationAdded", value: create(NarrationAddedSchema, { text: "ooc" }) }),
  ];
  const root = render(world(), log);
  expect(root.querySelector(".speaker")?.textContent).toBe("Goblin: ");
  expect(root.querySelectorAll(".narration")).toHaveLength(1);
});

// The Story's names: a party member, and a creature known by its token's name.
function storyWorld(): State {
  const st = newState();
  st.Actors["act-ama"] = {
    actorId: "act-ama", name: "Ama", moduleId: "", attributes: {}, resources: {},
    categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "", kind: ActorKind.PARTY_MEMBER, references: {},
  };
  st.Actors["act-gob"] = {
    actorId: "act-gob", name: "Goblin Cutter", moduleId: "", attributes: {}, resources: {},
    categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "", kind: ActorKind.NON_PARTY, references: {},
  };
  st.Tokens["tok-ama"] = { ID: "tok-ama", SceneID: "s", ActorID: "act-ama", X: 0, Y: 0 };
  st.Tokens["tok-gob"] = { ID: "tok-gob", SceneID: "s", ActorID: "act-gob", X: 1, Y: 0, Name: "a hunched goblin" };
  st.Teams = { raiders: { Name: "The Raiders", Stances: {} } };
  return st;
}
const STORY = namer(storyWorld(), [], false, [{ id: "cleave", name: "Cleave" }]);

const asked = (question: { askedActorId?: string }, given: { ordinal: number }[] = []) => create(UseAskedSchema, { useId: "u", given,
  soFar: { actorId: "act-ama", abilityId: "poke", targetIds: ["act-gob"] }, question: { ordinal: 1, wording: "What follows?", ...question } });
const replied = (given: { chosenNames?: string[]; number?: number; targetId?: string; text?: string }) =>
  create(UseRepliedSchema, { useId: "u", given });

// VTT-476 VTT-475 VTT-1230 VTT-1231 VTT-1232 VTT-816 VTT-814 VTT-821 VTT-985
test("describe renders a real label for every event kind, not the fallback", () => {
  const gob = { actorId: "act-gob" };
  const cases: [Envelope, string][] = [
    [env(1, { case: "sessionStarted", value: create(SessionStartedSchema, { name: "S" }) }),
      "session started — S"],
    [env(2, { case: "sessionEnded", value: create(SessionEndedSchema, {}) }),
      "session ended"],
    [env(3, { case: "sceneCreated", value: create(SceneCreatedSchema, { sceneId: "s", name: "N", gridWidth: 1, gridHeight: 1 }) }),
      'scene "N"'],
    [env(4, { case: "actorAdded", value: create(ActorAddedSchema, {
      actor: { actorId: "act-ama", name: "Ama", kind: ActorKind.PARTY_MEMBER } }) }),
      "Ama is in the party"],
    [env(5, { case: "actorAdded", value: create(ActorAddedSchema, {
      actor: { actorId: "act-gob", name: "Goblin Cutter", kind: ActorKind.NON_PARTY } }) }),
      "a hunched goblin comes into sight"],
    [env(6, { case: "tokenPlaced", value: create(TokenPlacedSchema, {
      tokenId: "tok-gob", sceneId: "s", actorId: "act-gob", position: { x: 1, y: 2 } }) }),
      "a hunched goblin is at 1,2"],
    [env(7, { case: "tokenMoved", value: create(TokenMovedSchema, { tokenId: "tok-ama", to: { x: 3, y: 4 } }) }),
      "Ama moved to 3,4"],
    [env(8, { case: "tokenMoved", value: create(TokenMovedSchema, { tokenId: "tok-ama", to: { x: 3, y: 4 }, reason: "r" }) }),
      "Ama moved to 3,4 — r"],
    [env(9, { case: "tokenRemoved", value: create(TokenRemovedSchema, { tokenId: "tok-gob" }) }),
      "a hunched goblin taken off the board"],
    [env(10, { case: "tokenHidden", value: create(TokenHiddenSchema, { tokenId: "tok-gob" }) }),
      "a hunched goblin went out of sight"],
    [env(11, { case: "tokenDescribed", value: create(TokenDescribedSchema, { tokenId: "tok-gob", name: "x" }) }),
      "a hunched goblin described"],
    [env(12, { case: "actorRemoved", value: create(ActorRemovedSchema, gob) }),
      "a hunched goblin left"],
    [env(13, { case: "conditionApplied", value: create(ConditionAppliedSchema, { ...gob, conditionId: "prone" }) }),
      "a hunched goblin gained prone"],
    [env(14, { case: "conditionRemoved", value: create(ConditionRemovedSchema, { ...gob, conditionId: "prone" }) }),
      "a hunched goblin lost prone"],
    [env(15, { case: "resourceChanged", value: create(ResourceChangedSchema, { actorId: "act-ama", resource: "vigor", newValue: 7 }) }),
      "Ama vigor → 7"],
    [env(16, { case: "abilityUsed", value: create(AbilityUsedSchema, {
      actorId: "act-ama", abilityId: "cleave", targetIds: ["act-gob", "act-ama"] }) }),
      "Ama used Cleave on a hunched goblin, Ama"],
    [env(17, { case: "abilityUsed", value: create(AbilityUsedSchema, {
      actorId: "act-ama", abilityId: "cleave", targetIds: ["act-gob", "act-ama"],
      outcomes: [{ targetId: "act-gob", result: "hit", total: 17 }, { targetId: "act-ama", result: "miss", total: 3 }] }) }),
      "Ama used Cleave on a hunched goblin: hit, rolled 17; on Ama: miss, rolled 3"],
    [env(18, { case: "abilityUsed", value: create(AbilityUsedSchema, { actorId: "act-ama", abilityId: "rally", targetIds: ["act-ama"] }) }),
      "Ama used an ability on Ama"],
    [env(19, { case: "actorControlGranted", value: create(ActorControlGrantedSchema, { actorId: "act-ama" }) }),
      "control of Ama given"],
    [env(20, { case: "actorControlRevoked", value: create(ActorControlRevokedSchema, { actorId: "act-ama" }) }),
      "control of Ama taken back"],
    [env(21, { case: "doorOpened", value: create(DoorOpenedSchema, { sceneId: "s", at: { x: 3, y: 1 } }) }),
      "a door opened at 3,1"],
    [env(22, { case: "doorClosed", value: create(DoorClosedSchema, { sceneId: "s", at: { x: 3, y: 1 } }) }),
      "a door closed at 3,1"],
    [env(23, { case: "sceneSeen", value: create(SceneSeenSchema, { sceneId: "s" }) }),
      "the view changed"],
    [env(24, { case: "narrationAdded", value: create(NarrationAddedSchema, { text: "Hi", as: "Goblin" }) }),
      "Goblin: Hi"],
    [env(25, { case: "narrationAdded", value: create(NarrationAddedSchema, { text: "ooc" }) }),
      "ooc"],
    [env(26, { case: "noteUpserted", value: create(NoteUpsertedSchema, { key: "k", title: "t", text: "x" }) }),
      'note "k" updated'],
    [env(27, { case: "noteDeleted", value: create(NoteDeletedSchema, { key: "k" }) }),
      'note "k" withdrawn'],
    [env(28, { case: "attackRolled", value: create(AttackRolledSchema, { total: 17 }) }),
      "roll 17"],
    [env(29, { case: "adventureLoaded", value: create(AdventureLoadedSchema, { adventureId: "adv" }) }),
      "adventure adv loaded"],
    [env(30, { case: "whisperAdded", value: create(WhisperAddedSchema, { text: "psst", toActorIds: ["act-ama"] }) }),
      "The DM whispers to Ama: psst"],
    [env(31, { case: "whisperAdded", value: create(WhisperAddedSchema, { text: "I saw it", fromActorId: "act-ama" }) }),
      "Ama whispers to the DM: I saw it"],
    [env(34, { case: "resourceAdded", value: create(ResourceAddedSchema, {
      actorId: "act-ama", resource: "vigor", value: { current: 0, max: 3 } }) }),
      "Ama now has vigor at 0"],
    [env(35, { case: "resourceRemoved", value: create(ResourceRemovedSchema, { actorId: "act-ama", resource: "vigor" }) }),
      "Ama no longer has vigor"],
    [env(36, { case: "rulesetNamed", value: create(RulesetNamedSchema, { rulesetId: "qa-rules", version: "2", name: "Plain Rules" }) }),
      "rules: Plain Rules, version 2"],
    [env(37, { case: "referenceAdded", value: create(ReferenceAddedSchema, {
      actorId: "act-ama", referenceId: "r-echo", reference: { entryId: "echo", place: "mike", state: "lima" } }) }),
      "Ama now holds echo in mike (lima)"],
    [env(38, { case: "referenceRemoved", value: create(ReferenceRemovedSchema, { actorId: "act-gob", referenceId: "r-delta" }) }),
      "a hunched goblin no longer holds r-delta"],
    [env(39, { case: "referenceChanged", value: create(ReferenceChangedSchema, {
      actorId: "act-ama", referenceId: "r-echo", place: "kilo" }) }),
      "Ama's r-echo is now in kilo"],
    [env(40, { case: "teamAdded", value: create(TeamAddedSchema, { teamId: "raiders", name: "The Raiders" }) }),
      "team The Raiders added"],
    [env(41, { case: "stanceChanged", value: create(StanceChangedSchema, { teamA: "raiders", teamB: "herd", stance: Stance.ENEMY }) }),
      "The Raiders and a team are now enemies"],
    [env(42, { case: "stanceChanged", value: create(StanceChangedSchema, { teamA: "herd", teamB: "raiders", stance: Stance.NEUTRAL }) }),
      "a team and The Raiders are now neutral"],
    [env(43, { case: "stanceChanged", value: create(StanceChangedSchema, { teamA: "raiders", teamB: "raiders", stance: Stance.ALLIED }) }),
      "The Raiders and The Raiders are now allied"],
    [env(44, { case: "actorTeamChanged", value: create(ActorTeamChangedSchema, { actorId: "act-ama", teamId: "raiders" }) }),
      "Ama is now on The Raiders"],
    [env(45, { case: "actorTeamChanged", value: create(ActorTeamChangedSchema, { actorId: "act-gob" }) }),
      "a hunched goblin left the team"],
    [env(46, { case: "useAsked", value: asked({ askedActorId: "act-gob" }) }),
      "Ama used an ability on a hunched goblin — a hunched goblin is asked: What follows?"],
    [env(47, { case: "useAsked", value: asked({}, [{ ordinal: 1 }]) }), "the DM is asked: What follows?"],
    [env(48, { case: "useReplied", value: replied({ chosenNames: ["A shove", "A trip"] }) }), "the reply: A shove, A trip"],
    [env(49, { case: "useReplied", value: replied({ number: 0 }) }), "the reply: 0"],
    [env(50, { case: "useReplied", value: replied({ targetId: "act-gob" }) }), "the reply: a hunched goblin"],
    [env(51, { case: "useReplied", value: replied({ text: "Halt!" }) }), "the reply: Halt!"],
    [env(52, { case: "useReplied", value: replied({}) }), "a reply was given"],
    [env(53, { case: "useBrokenOff", value: create(UseBrokenOffSchema, { useId: "u" }) }), "the ability was broken off"],
    [env(54, { case: "questionClosed", value: create(QuestionClosedSchema, { useId: "u" }) }), "the question is closed"],
  ];

  for (const [e, want] of cases) {
    expect(describeEvent(e, STORY)).toBe(want);
  }
  const covered = new Set(cases.map(([e]) => e.payload.case));
  for (const f of EnvelopeSchema.oneofs.find((o) => o.name === "payload")!.fields) {
    expect(covered.has(f.localName as Envelope["payload"]["case"])).toBe(true);
  }
});

test("the Events panel writes the dice a use has rolled behind its question, and the Story does not", () => {
  const log = [env(1, { case: "useAsked", value: create(UseAskedSchema, { useId: "u", soFar: { actorId: "act-ama", abilityId: "poke",
    targetIds: ["act-gob"], rolls: [{ expression: "1d20", results: [14], sides: [20], total: 14, targetId: "act-gob" }] },
    question: { ordinal: 1, wording: "What follows?" } }) })];
  const root = render(storyWorld(), log, { ticker: true, dm: true });
  const line = "Ama used an ability on Goblin Cutter — the DM is asked: What follows?";
  expect(Array.from(root.querySelectorAll(".feed .mechanical"), (n) => n.textContent)).toEqual([line]);
  expect(Array.from(root.querySelectorAll(".ticker .tick"), (n) => n.textContent)).toEqual([`${line} | Goblin Cutter: 1d20 = 14 [d20 14]`]);
});

const useOf = (seq: number, abilityId: string, outcomes: { targetId: string; result: string; total: number }[]) =>
  env(seq, { case: "abilityUsed", value: create(AbilityUsedSchema, {
    actorId: "act-gob", abilityId, targetIds: ["act-ama"], outcomes }) });
const HIT = [{ targetId: "act-ama", result: "hit", total: 23 }];

// VTT-1230
test("a use of an ability no list holds reads an ability, with outcomes and without, and holds its id nowhere", () => {
  for (const dm of [false, true]) {
    const who = dm ? "Goblin Cutter" : "a hunched goblin";
    for (const list of [undefined, [], [{ id: "cleave", name: "Cleave" }]]) {
      const names = namer(storyWorld(), [], dm, list);
      expect(describeEvent(useOf(1, "goblin-scimitar", HIT), names)).toBe(`${who} used an ability on Ama: hit, rolled 23`);
      expect(describeEvent(useOf(2, "goblin-scimitar", []), names)).toBe(`${who} used an ability on Ama`);
    }
  }
});

// VTT-1231
test("a use of an ability a list holds reads its display name, or its id when that name is empty", () => {
  const names = namer(storyWorld(), [], false, [{ id: "cleave", name: "Cleave" }, { id: "goblin-scimitar", name: "" }]);
  expect(describeEvent(useOf(1, "cleave", HIT), names)).toBe("a hunched goblin used Cleave on Ama: hit, rolled 23");
  expect(describeEvent(useOf(2, "cleave", []), names)).toBe("a hunched goblin used Cleave on Ama");
  expect(describeEvent(useOf(3, "goblin-scimitar", HIT), names)).toBe("a hunched goblin used goblin-scimitar on Ama: hit, rolled 23");
  expect(describeEvent(useOf(4, "goblin-scimitar", []), names)).toBe("a hunched goblin used goblin-scimitar on Ama");
});

// VTT-1230 VTT-1231
test("the Story and the Events panel write an ability for a use no list holds, and the name of one a list holds, for a player and a DM", () => {
  const log = [useOf(1, "goblin-scimitar", HIT), useOf(2, "goblin-scimitar", []), useOf(3, "cleave", HIT)];
  for (const dm of [false, true]) {
    const who = dm ? "Goblin Cutter" : "a hunched goblin";
    const lines = [`${who} used an ability on Ama: hit, rolled 23`, `${who} used an ability on Ama`,
      `${who} used Cleave on Ama: hit, rolled 23`];
    const root = render(storyWorld(), log, { ticker: true, dm, abilities: [{ id: "cleave", name: "Cleave", range: 1, maxTargets: 1, usage: { kind: "atWill" } }] });
    expect(Array.from(root.querySelectorAll(".feed .mechanical"), (n) => n.textContent)).toEqual(lines);
    expect(Array.from(root.querySelectorAll(".ticker .tick"), (n) => n.textContent)).toEqual([...lines].reverse());
    expect(root.textContent).not.toContain("goblin-scimitar");
  }
});

// VTT-1458 VTT-985
test("the Story and the Events panel word a rulesetNamed by the ruleset's name and its version, with an event id or none", () => {
  const named = (eventId: string, seq: number, version: string) => create(EnvelopeSchema, {
    eventId, sequence: BigInt(seq),
    payload: { case: "rulesetNamed", value: create(RulesetNamedSchema, { rulesetId: "qa-rules", version, name: "Plain Rules" }) },
  });
  const log = [named("", 1, "1"), named("e2", 2, "1.1")];
  const root = render(fold(log), log, { ticker: true, dm: true });
  expect(Array.from(root.querySelectorAll(".feed .beat p"), (n) => n.textContent))
    .toEqual(["rules: Plain Rules, version 1", "rules: Plain Rules, version 1.1"]);
  expect(Array.from(root.querySelectorAll(".ticker .tick"), (n) => n.textContent))
    .toEqual(["rules: Plain Rules, version 1.1", "rules: Plain Rules, version 1"]);
  expect(root.textContent).not.toContain("qa-rules");
});

// What C7 fills in a payload of every case: the fixture's actor and token ids.
function sampleOf(desc: DescMessage): Envelope["payload"]["value"] {
  const init: Record<string, unknown> = {};
  for (const f of desc.fields) {
    if (["actorId", "attackerId", "targetId"].includes(f.localName)) init[f.localName] = "act-gob";
    if (f.localName === "tokenId") init[f.localName] = "tok-gob";
    if (f.localName === "targetIds" || f.localName === "toActorIds") init[f.localName] = ["act-gob"];
    if (f.localName === "actor") init[f.localName] = { actorId: "act-gob" };
    if (f.localName === "outcomes") init[f.localName] = [{ targetId: "act-gob", result: "hit", total: 3 }];
  }
  return create(desc, init) as Envelope["payload"]["value"];
}

// VTT-476 VTT-475
test("no Story line is a payload's name, an actor or token id, or someone joining", () => {
  for (const f of EnvelopeSchema.oneofs.find((o) => o.name === "payload")!.fields) {
    const payload = { case: f.localName, value: sampleOf(f.message!) } as Envelope["payload"];
    const line = describeEvent(env(1, payload), STORY);
    expect(line).not.toBe(f.localName);
    for (const id of ["act-gob", "tok-gob", "act-ama", "tok-ama"]) expect(line).not.toContain(id);
    expect(line).not.toMatch(/joined/);
  }
});

// --- player panel -----------------------------------------------------------

const me: Me = { participantId: "p-me", name: "Me", role: "player" };
const dmMe: Me = { participantId: "p-me", name: "Dee", role: "dm" };
const agentMe: Me = { participantId: "p-me", name: "Bot", role: "agent" };

/** world() with a second party member p-me plays, Bram. */
function twoParty(): State {
  const st = world();
  st.Actors["a2"] = { ...st.Actors["a1"]!, actorId: "a2", name: "Bram" };
  return st;
}
const atWill: Ability = { id: "swing", name: "Swing", range: 2, maxTargets: 1, usage: { kind: "atWill" } };
const costly: Ability = {
  id: "surge", name: "Surge", range: 1, maxTargets: 1,
  usage: { kind: "resource", resource: "vigor", cost: 99 },
};

function panel(
  st: State,
  abilities: Ability[],
  // A PARTIAL override, not a full PlayerUIState: every existing call site
  // here predates doorsArmed (Task 4) and names only the two fields it
  // actually varies, so defaulting the third here is what keeps all of them
  // compiling without each one having to say "doors are not armed".
  uiOverrides: Partial<PlayerUIState> = {},
  who: Me = me,
) {
  const ui: PlayerUIState = { selectedActorId: "", selectedAbilityId: "", doorsArmed: false, ...uiOverrides };
  const sent: ClientCommand[] = [];
  // Rerenders are counted: a handler that mutates ui without asking for a
  // repaint leaves the panel showing the old selection, which is the same
  // symptom as not handling the click at all.
  let repaints = 0;
  const node = renderPlayerPanel(st, who, abilities, ui, async (c) => {
    sent.push(c);
    return ok();
  }, () => { repaints++; }, undefined, undefined, undefined, { places: [NOVEMBER] });
  return {
    node, sent, ui,
    repaints: () => repaints,
    button: (label: string) =>
      Array.from(node.querySelectorAll("button")).find((b) => b.textContent === label)!,
    input: (cls: string) => node.querySelector(`.${cls}`) as HTMLInputElement,
  };
}

test("a participant controlling nothing is told so, not shown empty controls", () => {
  const st = world();
  // BOTH fields, as the fold leaves them. Reassigning the mirror alone no
  // longer means "someone else controls this": controlledActors reads the
  // SET now, so the original controller would still be listed and this test
  // would silently stop testing what it names.
  reassign(st.Actors["a1"]!, "someone-else");
  expect(panel(st, [atWill]).node.textContent).toContain("do not control");
});

// VTT-1120
test("an unaffordable ability is shown but DISABLED, not hidden", () => {
  // A player needs to know the ability exists and why it is unavailable.
  const node = panel(world(), [costly]).node;
  const btn = Array.from(node.querySelectorAll("button")).find((b) => b.textContent === "Surge")!;
  expect(btn.disabled).toBe(true);
  expect(btn.title).toContain("not enough");
});

// VTT-1514
test("a cost is judged by what stands above the resource's minimum", () => {
  const surge = (min: number, current: number) => {
    const st = world();
    st.Actors["a1"]!.resources["vigor"] = { current, max: 10, min };
    const cost: Ability = { id: "surge", name: "Surge", range: 1, maxTargets: 1, usage: { kind: "resource", resource: "vigor", cost: 2 } };
    return Array.from(panel(st, [cost]).node.querySelectorAll("button")).find((b) => b.textContent === "Surge")!;
  };
  for (const [min, current, can] of [[-5, 1, true], [-1, 1, true], [0, 1, false], [2, 3, false], [2, 4, true]] as const) {
    const btn = surge(min, current);
    expect([min, current, btn.disabled, btn.title.endsWith("not enough")]).toEqual([min, current, !can, !can]);
  }
});

test("arming an ability lists the targets in range", () => {
  const { node } = panel(world(), [atWill], { selectedActorId: "a1", selectedAbilityId: "swing" });
  expect(node.textContent).toContain("Targets (range 2)");
});

test("with no ability armed the panel invites a move instead", () => {
  expect(panel(world(), [atWill]).node.textContent).toContain("Click the board to move");
});

// VTT-520
test("sending narration requires text, and clears the box once it is accepted", async () => {
  const { node, sent } = panel(world(), []);
  const text = node.querySelector(".text") as HTMLInputElement;
  const send = Array.from(node.querySelectorAll("button")).find((b) => b.textContent === "Send")!;

  send.click(); // empty
  expect(sent).toHaveLength(0);

  text.value = "I step forward.";
  send.click();
  expect(sent).toHaveLength(1);
  await settle();
  expect(text.value).toBe("");
});

/**
 * The table where `who` speaks, repainted as app.ts's paint does: a player's
 * panel, with one `ui` across paints, or a DM's or an agent's console, into a
 * root on the document so the focus means something. `answer` is what the
 * server answers each line: a result, "held" until the test calls release(),
 * or an Error the send rejects with.
 */
function sayTable(who: Me, answer: CommandResult | "held" | Error = ok()) {
  const ui: PlayerUIState = { selectedActorId: "", selectedAbilityId: "", doorsArmed: false };
  const sent: ClientCommand[] = [];
  const waiting = held();
  // Counted apart from the test's own paints: these the panel asked for.
  let repaints = 0;
  const root = document.createElement("div");
  document.body.replaceChildren(root);
  const answerLine = async (c: ClientCommand): Promise<CommandResult> => {
    sent.push(c);
    if (answer === "held") return waiting.send(c);
    if (answer instanceof Error) throw answer;
    return answer;
  };
  const asked = (): void => {
    repaints++;
    paint();
  };
  const paint = (): void =>
    renderSpectator(root, world(), [], "connected", who.role === "player"
      ? { panel: renderPlayerPanel(world(), who, [], ui, answerLine, asked) }
      : { console: sayConsole(world(), answerLine, asked) });
  paint();
  const box = (kind: "as" | "text") => root.querySelector<HTMLInputElement>(`[data-field="say-${kind}"]`)!;
  const type = (kind: "as" | "text", text: string): void => {
    box(kind).value = text;
    box(kind).dispatchEvent(new Event("input"));
  };
  const send = (): void =>
    document.querySelector<HTMLButtonElement>('[data-action="add-narration"]')!.click();
  const enter = (): void => {
    box("text").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
  };
  return {
    root, sent, paint, box, type, send, enter,
    repaints: () => repaints,
    release: waiting.release,
  };
}

// VTT-522 VTT-491
test("what a DM typed in Say survives a repaint, with the as box focused", async () => {
  const t = sayTable(dmMe);
  expect([t.box("as").value, t.box("text").value]).toEqual(["", ""]);
  t.type("as", "Lera");
  t.type("text", "I draw my");
  const was = t.box("as");
  was.focus();

  t.paint();

  expect(t.box("as") === was).toBe(false);
  expect([t.box("as").value, t.box("text").value]).toEqual(["Lera", "I draw my"]);
  expect(document.activeElement === t.box("as")).toBe(true);
  t.send();
  expect(t.sent.map((c) => c.command.value)).toEqual([
    expect.objectContaining({ text: "I draw my", as: "Lera" }),
  ]);
  await settle();
});

// VTT-522 VTT-491
test("what a player typed in Say survives a repaint, with the text box focused", () => {
  const t = sayTable(me);
  expect(t.root.querySelector('[data-field="say-as"]') === null).toBe(true);
  expect(t.box("text").dataset["field"]).toBe("say-text");
  t.type("text", "I draw my");
  const was = t.box("text");
  was.focus();

  t.paint();

  expect(t.box("text") === was).toBe(false);
  expect(t.box("text").value).toBe("I draw my");
  expect(document.activeElement === t.box("text")).toBe(true);
  t.send();
  expect(t.sent.map((c) => c.command.value)).toEqual([
    expect.objectContaining({ text: "I draw my", actorId: "a1" }),
  ]);
});

// VTT-533 VTT-521 VTT-522
test("an accepted Send empties say-text and leaves say-as for the paints after it", async () => {
  const t = sayTable(dmMe);
  t.type("as", "Lera");
  t.type("text", "Hold.");
  t.send();
  await settle();

  t.paint();

  expect(t.sent).toHaveLength(1);
  expect([t.box("as").value, t.box("text").value]).toEqual(["Lera", ""]);
});

// VTT-500
test("a player's Send speaks as the party member the panel acts as, and the panel draws no speaker box", () => {
  const p = panel(twoParty(), [], { selectedActorId: "a2" });
  expect(p.node.querySelector('[data-field="say-as"]') === null).toBe(true);
  p.input("text").value = "I draw my sword";
  p.button("Send").click();
  expect(p.sent.map((c) => c.command.value)).toEqual([
    expect.objectContaining({ text: "I draw my sword", actorId: "a2", as: "", outOfCharacter: false }),
  ]);
});

// VTT-500
test("with no party member chosen, a player's Send speaks as their first", () => {
  const p = panel(twoParty(), [], { selectedActorId: "" });
  p.input("text").value = "Hold.";
  p.button("Send").click();
  expect(p.sent.map((c) => c.command.value)).toEqual([expect.objectContaining({ actorId: "a1" })]);
});

// VTT-500 VTT-522
test("a player's switch of party member keeps the Say text, and Send speaks as the new one", () => {
  const ui: PlayerUIState = { selectedActorId: "a1", selectedAbilityId: "", doorsArmed: false };
  const sent: ClientCommand[] = [];
  const root = document.createElement("div");
  document.body.replaceChildren(root);
  const st = twoParty();
  const paint = (): void =>
    renderSpectator(root, st, [], "connected", {
      panel: renderPlayerPanel(st, me, [], ui, async (c) => {
        sent.push(c);
        return ok();
      }, paint),
    });
  paint();
  const box = () => root.querySelector<HTMLInputElement>('[data-field="say-text"]')!;
  box().value = "I wait";
  box().dispatchEvent(new Event("input"));
  ui.selectedActorId = "a2";
  paint();
  expect(box().value).toBe("I wait");
  root.querySelector<HTMLButtonElement>('[data-action="add-narration"]')!.click();
  expect(sent.map((c) => c.command.value)).toEqual([
    expect.objectContaining({ text: "I wait", actorId: "a2" }),
  ]);
});

// --- what the server's answer does to the Say boxes ------------------------

// VTT-518 VTT-522
test("a line the server refuses stays in say-text at the next paint, in character or out", async () => {
  for (const line of ["I draw my sword", "/ooc where is the pizza"]) {
    const t = sayTable(me, refused("not authorized"));
    t.type("text", line);
    t.send();
    await settle();

    t.paint();

    expect([line, t.box("text").value]).toEqual([line, line]);
    expect([line, t.sent.length, t.repaints()]).toEqual([line, 1, 0]);
  }
});

// VTT-520 VTT-522
test("a line the server accepts empties say-text, with one repaint asked for after the answer", async () => {
  for (const line of ["I draw my sword", "/ooc where is the pizza"]) {
    const t = sayTable(me);
    t.type("text", line);
    t.send();
    expect([line, t.repaints(), t.box("text").value]).toEqual([line, 0, line]);
    await settle();

    expect([line, t.sent.length, t.repaints(), t.box("text").value]).toEqual([line, 1, 1, ""]);
    t.paint();
    expect([line, t.box("text").value]).toEqual([line, ""]);
  }
});

// VTT-521 VTT-533 VTT-522
test("a DM's or an agent's say-as keeps its name after an accepted line, and the next line speaks as it", async () => {
  for (const who of [dmMe, agentMe]) {
    const t = sayTable(who);
    t.type("as", "Grimble");
    t.type("text", "Hello");
    t.send();
    await settle();

    t.paint();
    expect([who.role, t.box("as").value, t.box("text").value]).toEqual([who.role, "Grimble", ""]);
    t.type("text", "Bye");
    t.send();
    await settle();
    expect(t.sent.map((c) => c.command.value)).toEqual([
      expect.objectContaining({ text: "Hello", as: "Grimble" }),
      expect.objectContaining({ text: "Bye", as: "Grimble" }),
    ]);
  }
});

// VTT-517 VTT-521 VTT-522
test("a DM's or an agent's refused line leaves say-as and say-text as typed", async () => {
  for (const who of [dmMe, agentMe]) {
    const t = sayTable(who, refused("not authorized"));
    t.type("as", "Grimble");
    t.type("text", "Hello");
    t.send();
    await settle();

    t.paint();
    expect([who.role, t.box("as").value, t.box("text").value]).toEqual([who.role, "Grimble", "Hello"]);
  }
});

// VTT-523
test("Send or Enter while a line is unanswered sends nothing, until the answer frees them", async () => {
  const pairs = [["send", "send"], ["send", "enter"], ["enter", "enter"]] as const;
  for (const [first, second] of pairs) {
    const t = sayTable(me, "held");
    try {
      t.type("text", "I draw my sword");
      t[first]();
      t[second]();
      expect([first, second, t.sent.length]).toEqual([first, second, 1]);

      t.release(refused("not authorized"));
      await settle();
      t.type("text", "I wait");
      t[second]();
      expect([first, second, t.sent.length]).toEqual([first, second, 2]);
      expect(t.sent[1]!.command.value).toEqual(expect.objectContaining({ text: "I wait" }));
    } finally {
      t.release(refused("not authorized"));
      await settle();
    }
  }
});

// VTT-523
test("a blank line takes no lock: the line typed after it sends", async () => {
  const t = sayTable(me, "held");
  try {
    t.type("text", "   ");
    t.send();
    t.enter();
    expect(t.sent).toHaveLength(0);
    t.type("text", "I draw my sword");
    t.send();
    expect(t.sent.map((c) => c.command.value)).toEqual([
      expect.objectContaining({ text: "I draw my sword" }),
    ]);
  } finally {
    t.release(refused("not authorized"));
    await settle();
  }
});

// VTT-523 VTT-526
test("a line whose send rejects frees Send, keeps say-text, and reports the error", async () => {
  const thrown = new Error("paint threw");
  const reported = spyOn(console, "error").mockImplementation(() => {});
  try {
    const t = sayTable(me, thrown);
    t.type("text", "I draw my sword");
    t.send();
    await settle();
    t.send();
    await settle();

    t.paint();
    expect(t.sent).toHaveLength(2);
    expect(t.repaints()).toBe(0);
    expect(t.box("text").value).toBe("I draw my sword");
    expect(reported.mock.calls).toEqual([[thrown], [thrown]]);
  } finally {
    reported.mockRestore();
  }
});

// VTT-524 VTT-536
test("a press of Send or Enter that sends a line draws nothing new until its answer", async () => {
  for (const who of [me, dmMe]) {
    for (const press of ["send", "enter"] as const) {
      const t = sayTable(who, "held");
      try {
        if (who.role !== "player") t.type("as", "Grimble");
        t.type("text", "I draw my sword");
        const boxes = () =>
          Array.from(t.root.querySelectorAll<HTMLInputElement>('[data-field="say-as"], [data-field="say-text"]'));
        // outerHTML carries no input's value, so the values are read as well.
        const drawn = () => {
          t.paint();
          return [who.role, press, t.root.outerHTML, boxes().map((b) => b.value)];
        };
        const before = drawn();
        const live = boxes();
        const typed = live.map((b) => b.value);
        expect(typed).toEqual(who.role === "player" ? ["I draw my sword"] : ["Grimble", "I draw my sword"]);

        t[press]();

        expect([who.role, press, t.sent.length, t.repaints()]).toEqual([who.role, press, 1, 0]);
        const same = boxes().length === live.length && boxes().every((b, i) => b === live[i]);
        expect([who.role, press, same, live.map((b) => b.value)]).toEqual([who.role, press, true, typed]);
        expect(drawn()).toEqual(before);
      } finally {
        t.release(refused("not authorized"));
        await settle();
      }
    }
  }
});

// VTT-501
test("a player's /ooc sends no speaker", () => {
  const p = panel(world(), []);
  p.input("text").value = "/ooc hi";
  p.button("Send").click();
  expect(p.sent.map((c) => c.command.value)).toEqual([
    expect.objectContaining({ text: "hi", outOfCharacter: true, as: "" }),
  ]);
});

// VTT-501
test("a player's /ooc line goes out of character with the rest of the line", () => {
  const p = panel(world(), []);
  p.input("text").value = "/ooc where is the pizza";
  p.button("Send").click();
  expect(p.sent.map((c) => c.command.value)).toEqual([
    expect.objectContaining({ text: "where is the pizza", outOfCharacter: true, actorId: "" }),
  ]);
});

// VTT-501
test("only /ooc as the line's first word steps out of character", async () => {
  const p = panel(world(), []);
  p.input("text").value = "/ooc";
  p.button("Send").click();
  expect(p.sent).toHaveLength(0);
  expect(p.input("text").value).toBe("/ooc");
  for (const line of ["/oocx hi", "/OOC hi"]) {
    p.input("text").value = line;
    p.input("text").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    await settle();
  }
  expect(p.sent.map((c) => c.command.value)).toEqual([
    expect.objectContaining({ text: "/oocx hi", outOfCharacter: false, actorId: "a1" }),
    expect.objectContaining({ text: "/OOC hi", outOfCharacter: false, actorId: "a1" }),
  ]);
});

// VTT-530
test("a DM's /ooc line goes out of character and still carries the speaker box", async () => {
  const t = sayTable(dmMe);
  t.type("as", "Goblin");
  t.type("text", "/ooc brb");
  t.send();
  expect(t.sent.map((c) => c.command.value)).toEqual([
    expect.objectContaining({ text: "brb", outOfCharacter: true, as: "Goblin", actorId: "" }),
  ]);
  await settle();
});

const ooc = (seq: number, text: string, as: string): Envelope =>
  env(seq, { case: "narrationAdded", value: create(NarrationAddedSchema, { text, as, outOfCharacter: true }) });

// VTT-502
test("a line out of character reads as its speaker and its text in double parentheses, in the Story", () => {
  const root = render(world(), [ooc(1, "where is the pizza", "Ada")]);
  const line = root.querySelector(".feed .ooc");
  expect(line?.textContent).toBe("Ada: (( where is the pizza ))");
  expect(line?.querySelector(".speaker")?.textContent).toBe("Ada: ");
  expect(root.querySelector(".feed .speech") === null).toBe(true);
});

// VTT-502
test("a line out of character reads the same in the Events panel", () => {
  const root = render(world(), [ooc(1, "brb", "Ada")], DM);
  expect(root.querySelector(".ticker .tick")?.textContent).toBe("Ada: (( brb ))");
});

// ============================================================================
// Mutation-driven suite. view/spectator.ts opened at 71.62%, and the survivors
// were not evenly spread: the board's GEOMETRY and describe()'s crash-safety
// were untested outright, while the labels and classes were merely unasserted.

/** Render with a click handler, and put the board somewhere non-zero. */
function board(st: State, onCell: (c: { x: number; y: number }) => void, at = { left: 100, top: 40 }) {
  const root = document.createElement("div");
  renderSpectator(root, st, [], "connected", { onCell });
  const el = root.querySelector(".grid") as HTMLElement;
  // happy-dom reports a zero rect for everything, which would make the
  // subtraction below a no-op and hide the very bug this pins.
  el.getBoundingClientRect = () =>
    ({ left: at.left, top: at.top, right: 0, bottom: 0, width: 0, height: 0, x: at.left, y: at.top, toJSON() {} }) as DOMRect;
  return { root, el };
}

function clickAt(el: HTMLElement, clientX: number, clientY: number) {
  el.dispatchEvent(new MouseEvent("click", { clientX, clientY, bubbles: true }));
}

test("a board click maps to the cell under the pointer, offset by the board's box", () => {
  // THE one with gameplay consequences. `ev.clientX - r.left` -> `+ r.left`
  // survives every existing test because happy-dom's rect is all zeros, and in
  // a real browser it sends a player's token to the wrong square — silently,
  // plausibly, and only for boards not at the page origin.
  //
  // Expected cell is derived through the SAME boardCamera + worldFromScreen +
  // cellFromPoint composition renderGrid uses (fix round 1), not hand-picked:
  // world()'s 6x4 fit is scale 80/33 with a non-zero offsetY, so a raw-pixel
  // (camera-free) resolution of this same click would land on a DIFFERENT
  // cell -- see the dedicated camera test above for that guard explicitly.
  const cells: { x: number; y: number }[] = [];
  const { el } = board(world(), (c) => cells.push(c));

  const cam = boardCamera(6, 4);
  const geom: Geometry = { cell: CELL, width: 6, height: 4 };
  const world_ = worldFromScreen(290 - 100, 200 - 40, cam);
  const want = cellFromPoint(world_.x, world_.y, geom);
  expect(want).toBeDefined();

  clickAt(el, 290, 200);
  expect(cells).toStrictEqual([want!]);
});

test("the same pixel maps to a DIFFERENT cell when the board moves", () => {
  // Pins that the offset is actually subtracted rather than ignored.
  const a: { x: number; y: number }[] = [];
  const b: { x: number; y: number }[] = [];
  clickAt(board(world(), (c) => a.push(c), { left: 0, top: 0 }).el, 290, 200);
  clickAt(board(world(), (c) => b.push(c), { left: 100, top: 40 }).el, 290, 200);
  expect([a.length, b.length]).toEqual([1, 1]);
  expect(a[0]).not.toEqual(b[0]!);
});

// VTT-934
test("a click beside the grid calls no onCell, on each of its four sides", () => {
  const cells: { x: number; y: number }[] = [];
  const { el } = board(world(), (c) => cells.push(c));
  // The 6x4 scene's grid through the board's own camera, the box at (100, 40).
  const cam = boardCamera(6, 4);
  const step = CELL * cam.scale;
  const [left, top] = [100 + cam.offsetX, 40 + cam.offsetY];
  const [right, bottom] = [left + 6 * step, top + 4 * step];
  const half = step / 2;
  clickAt(el, left - 1, top + half);
  clickAt(el, left + half, top - 1);
  clickAt(el, right + 1, bottom - half);
  clickAt(el, right - half, bottom + 1);
  expect(cells).toHaveLength(0);
  // The other direction: the far corner square, just inside both edges.
  clickAt(el, right - half, bottom - half);
  expect(cells).toStrictEqual([{ x: 5, y: 3 }]);
});

test("the board draws no CSS lattice — the canvas owns the grid", () => {
  // THE CSS LATTICE IS GONE, and its removal is the point of this test.
  //
  // It tiled the WHOLE PANE from the pane's own origin, while the canvas grid
  // (planGrid) starts at the camera's offset and spans only the SCENE. Two
  // consequences, both visible in a screenshot and invisible to any assertion
  // this repo can write, since happy-dom has no canvas:
  //
  //   - OUT OF PHASE at most scene sizes. A tiling that starts at 0 and one
  //     that starts at offsetX agree only when offsetX is a whole multiple of
  //     the step. Measured: the 10x9 demo map happens to align (offsetX is
  //     exactly one step) — and a 32x32 scene, the size session zero actually
  //     played on, does NOT. Aligning on the map you happen to be looking at
  //     is the worst kind of correct.
  //   - LINES WHERE THERE ARE NO SQUARES. A letterboxed margin is outside the
  //     scene entirely; ruling it suggests a grid the map does not have and
  //     the server would refuse to move a token onto.
  //
  // Its old job — a lattice before art loads — is covered: planGrid needs no
  // images, so the canvas draws the grid whether or not a single tile resolves.
  const root = render(world());
  const grid = root.querySelector(".grid") as HTMLElement;
  const cam = boardCamera(6, 4);
  expect(cam.scale).not.toBe(1); // a scale of 1 would hide a phase error

  expect(grid.style.backgroundSize).toBe("");
  expect(grid.dataset["sceneId"]).toBe("s1");
});

/** A scene big enough to reproduce backlog T1/#19 (32x32 -> 1408px tall). */
function bigSceneState(w: number, h: number): State {
  const st = newState();
  st.Scenes["big"] = { ID: "big", Name: "Vast Hall", GridWidth: w, GridHeight: h };
  return st;
}

test("the board does not size itself to the scene", () => {
  // Backlog T1/#19: the board was gridWidth*CELL px tall (1408 for 32x32), so
  // the controls sat ~1450px down the page, below every laptop fold.
  //
  // Task 9 brief's illustrative version of this test queried `.board` (the
  // outer <section>), which never carried the inline pixel styles and so
  // passes unconditionally, before AND after any fix -- confirmed by probing
  // unmodified spectator.ts: board.style.height was already "" while
  // grid.style.height was "1408px". `.grid` is the element renderGrid
  // actually resizes (the local variable holding it is confusingly named
  // `board`), so that is what this test queries to reproduce the regression.
  const root = document.createElement("div");
  renderSpectator(root, bigSceneState(32, 32), [], "open", {});
  const grid = root.querySelector(".grid") as HTMLElement;
  expect(grid.style.height).toBe("");        // not "1408px"
  expect(grid.style.width).toBe("");
});

// --- one transform governs the WHOLE board, not just the canvas ------------
//
// Fix round 1 finding: the canvas terrain drew through boardCamera(), but
// token discs positioned at raw `x * CELL` and the click handler resolved
// raw pixels through cellFromPoint with no camera at all. On a scene whose
// fitted scale happens to be 1 with a zero offset that bug is invisible,
// which is exactly how it shipped unnoticed -- so both tests below use the
// 32x32 fixture, whose fit is scale 15/44 (not 1) and offsetX 80 (not 0),
// and both assert that the "camera-free" answer would have been WRONG, so
// neither test can pass vacuously regardless of whether the camera is wired.

test("a token's screen position and size scale with the camera, not just its grid coordinates", () => {
  const st = bigSceneState(32, 32);
  st.Actors["a1"] = {
    actorId: "a1", name: "Scout", moduleId: "", attributes: {},
    resources: {}, categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "", kind: ActorKind.UNSPECIFIED, references: {},
  };
  st.Tokens["t1"] = { ID: "t1", SceneID: "big", ActorID: "a1", X: 5, Y: 3 };

  const root = document.createElement("div");
  renderSpectator(root, st, [], "connected");
  const tok = root.querySelector(".token") as HTMLElement;

  const cam = boardCamera(32, 32);
  expect(cam.scale).not.toBe(1);      // guards against a vacuous pass at scale 1
  expect(cam.offsetX).not.toBe(0);    // guards against a vacuous pass at offset 0

  // toBeCloseTo, not toBe: happy-dom's CSSOM re-serializes a length value on
  // read, which normalizes away float noise (measured: an assignment of
  // "155.00000000000003px" reads back as "155px") -- a property of the DOM
  // layer this test does not care about, not of the camera transform it does.
  const px = (s: string) => parseFloat(s.replace("px", ""));
  expect(px(tok.style.left)).toBeCloseTo(5 * CELL * cam.scale + cam.offsetX, 6);
  expect(px(tok.style.top)).toBeCloseTo(3 * CELL * cam.scale + cam.offsetY, 6);
  expect(px(tok.style.width)).toBeCloseTo(CELL * cam.scale, 6);
  expect(px(tok.style.height)).toBeCloseTo(CELL * cam.scale, 6);

  // The bug this test was written to catch: raw grid-coordinate pixels with
  // no camera applied at all. 5*CELL=220 is nowhere near the ~155 the camera
  // transform actually produces, so toBeCloseTo above already fails hard
  // against it -- this assertion just says so directly.
  expect(px(tok.style.left)).not.toBeCloseTo(5 * CELL, 0);
});

test("a token's INNER content shrinks with the camera too, not just its outer box", () => {
  // Task 10 cosmetic fix: the outer .token box was already scaled (the test
  // above), but its children -- the initial letter's circle, a resource
  // chip's font, a condition dot -- carried FIXED pixel sizes from style.css
  // (30px, 8px, 5px) regardless of cam.scale. At this fixture's scale
  // (15/44 =~ 0.34) the token box shrinks to about 15px while the initial's
  // circle stayed 30px, overflowing its own box -- the exact symptom the
  // brief names ("the letter overflows at small scale").
  const st = bigSceneState(32, 32);
  st.Actors["a1"] = {
    actorId: "a1", name: "Scout", moduleId: "", attributes: { vigor: 1 },
    resources: { vigor: { current: 3, max: 10 } }, categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "", kind: ActorKind.UNSPECIFIED, references: {},
  };
  st.Tokens["t1"] = { ID: "t1", SceneID: "big", ActorID: "a1", X: 5, Y: 3 };
  st.Conditions["a1"] = [{ ID: "dazed", Source: "dm", AppliedSeq: 1 }];

  const root = document.createElement("div");
  renderSpectator(root, st, [], "connected", { dm: true });
  const tok = root.querySelector(".token") as HTMLElement;
  const initial = tok.querySelector(".initial") as HTMLElement;
  const chip = tok.querySelector(".chip") as HTMLElement;
  const dot = tok.querySelector(".dot") as HTMLElement;

  const cam = boardCamera(32, 32);
  expect(cam.scale).toBeLessThan(0.5); // guards against a vacuous pass near scale 1
  const px = (s: string) => parseFloat(s.replace("px", ""));

  // The circle SHRINKS below its 30px CSS default -- proportionally, not to
  // some other fixed size.
  expect(px(initial.style.width)).toBeCloseTo(30 * cam.scale, 6);
  expect(px(initial.style.height)).toBeCloseTo(30 * cam.scale, 6);
  expect(px(initial.style.width)).toBeLessThan(30);
  // And the letter's own font, or it still overflows the now-smaller circle.
  expect(px(initial.style.fontSize)).toBeGreaterThan(0);
  expect(px(initial.style.fontSize)).toBeLessThan(16);

  expect(px(chip.style.fontSize)).toBeCloseTo(8 * cam.scale, 6);
  expect(px(chip.style.fontSize)).toBeLessThan(8);

  expect(px(dot.style.width)).toBeCloseTo(5 * cam.scale, 6);
  expect(px(dot.style.height)).toBeCloseTo(5 * cam.scale, 6);
  expect(px(dot.style.width)).toBeLessThan(5);
});

test("at a large-enough camera scale a token's inner content does not shrink below its CSS default", () => {
  // The other direction, so the fix cannot be "always shrink regardless of
  // scale" -- world()'s 6x4 scene fits at scale ~2.42 (see the background-size
  // test above), so a token here should be LARGER than the 30px/8px/5px
  // defaults, not clamped to them.
  const root = render(world());
  const tok = root.querySelector(".token") as HTMLElement;
  const initial = tok.querySelector(".initial") as HTMLElement;
  const cam = boardCamera(6, 4);
  const px = (s: string) => parseFloat(s.replace("px", ""));
  expect(px(initial.style.width)).toBeCloseTo(30 * cam.scale, 6);
  expect(px(initial.style.width)).toBeGreaterThan(30);
});

test("a click resolves through the camera, not raw pixels, at a non-unit scale and non-zero offset", () => {
  const cells: { x: number; y: number }[] = [];
  const { el } = board(bigSceneState(32, 32), (c) => cells.push(c), { left: 100, top: 40 });

  const cam = boardCamera(32, 32);
  const geom: Geometry = { cell: CELL, width: 32, height: 32 };

  // A point picked well away from any cell boundary so float rounding cannot
  // make the two candidate answers coincide by chance.
  const clientX = 400; // 300px into the board's own box (rect.left = 100)
  const clientY = 170; // 130px into the board's own box (rect.top = 40)

  const world = worldFromScreen(clientX - 100, clientY - 40, cam);
  const wantThroughCamera = cellFromPoint(world.x, world.y, geom);
  const wantRawPixels = cellFromPoint(clientX - 100, clientY - 40, geom);
  // If these two ever coincided the test below would pass whether or not the
  // camera is actually wired in -- that is precisely the failure mode this
  // fix round is closing, so assert they differ before relying on either.
  expect(wantThroughCamera).not.toEqual(wantRawPixels);
  expect(wantThroughCamera).toBeDefined();

  clickAt(el, clientX, clientY);
  expect(cells).toStrictEqual([wantThroughCamera!]);
});

// --- canvas.ts's paint(): the thin drawImage loop --------------------------

/** Records every drawImage call as "drawImage:<image key>" and every fillRect
 *  call as "fillRect:<fillStyle at call time>:<x>,<y>,<w>,<h>" (C3's
 *  missing-tile marker draws with fillRect, never drawImage) — everything
 *  else paint()/strokeGrid() may call (save/restore/translate/rotate/
 *  beginPath/moveTo/lineTo/stroke) is a no-op it does NOT record, so a test
 *  asserting on `calls` sees only what was actually drawn, in order. */
function fakeCtx(calls: string[]): CanvasRenderingContext2D {
  return {
    fillStyle: "",
    strokeStyle: "",
    lineWidth: 0,
    save() {},
    restore() {},
    translate() {},
    rotate() {},
    // Added 2026-09-05 with the device-pixel-ratio scale renderGrid applies once
    // per frame. Recorded rather than a no-op so a test can assert the ratio
    // reached the context at all — canvas.test.ts's own recorder makes the same
    // point at length: a call this double swallows is a decision nothing sees.
    scale(x: number, y: number) {
      record(calls, `scale:${x},${y}`);
    },
    beginPath() {},
    moveTo() {},
    lineTo() {},
    stroke() {},
    drawImage(image: unknown) {
      record(calls, `drawImage:${image as string}`);
    },
    fillRect(x: number, y: number, w: number, h: number) {
      record(calls, `fillRect:${(this as { fillStyle: string }).fillStyle}:${x},${y},${w},${h}`);
    },
  } as unknown as CanvasRenderingContext2D;
}

/** Every key resolves to ITSELF, so fakeCtx's drawImage can report which key
 *  a DrawOp resolved to without a real CanvasImageSource ever existing. */
function stubImages(): ImageMap {
  return new Proxy(
    {},
    { get: (_target, prop: string) => prop },
  ) as unknown as ImageMap;
}

test("paint issues one drawImage per op, in order", () => {
  const calls: string[] = [];
  const ctx = fakeCtx(calls);                 // records drawImage/save/restore
  paint(ctx, [
    { image: "tile:a", sx: 0,  sy: 0,  sw: 44, sh: 44, rot: 0 },
    { image: "tile:b", sx: 44, sy: 0,  sw: 44, sh: 44, rot: 0 },
  ], stubImages());
  expect(calls).toEqual(["drawImage:tile:a", "drawImage:tile:b"]);
});

test("paint draws a visible missing-tile marker for an op whose image is not in the map, rather than skipping it silently", () => {
  // RE-DERIVED (review finding C3, 2026-08-16) from this test's own prior
  // form, "paint skips an op whose image is not in the map, rather than
  // throwing", which asserted `expect(calls).toEqual([])`. That assertion
  // was WRONG, not merely incomplete: spec §7 requires "An art name that
  // resolves nowhere draws a visible missing-tile marker, not a blank
  // square... it must be obvious rather than silently absent", and this
  // test pinned exactly the blank-square behaviour the spec forbids —
  // actively locking in review finding C2's defect (every square of both
  // shipped adventures, having no art override, drew nothing) rather than
  // catching it. Kept as one test, re-derived rather than deleted, so that
  // mistake stays visible in history instead of quietly vanishing.
  const calls: string[] = [];
  const ctx = fakeCtx(calls);
  expect(() =>
    paint(ctx, [{ image: "tile:missing", sx: 0, sy: 0, sw: 44, sh: 44, rot: 0 }], {}),
  ).not.toThrow();
  // Something was drawn — via fillRect, never drawImage, since nothing
  // resolved this key.
  expect(calls.length).toBeGreaterThan(0);
  expect(calls.some((c) => c.startsWith("drawImage:"))).toBe(false);
  expect(calls.every((c) => c.startsWith("fillRect:"))).toBe(true);
  // In the spec's own "obvious, not a shade that could pass for real art"
  // convention: the marker's own magenta appears among what was drawn.
  // THE LITERAL, NOT THE CONSTANT. This read
  // `c.includes(missingTileColors[0])`, which cannot fail on the thing it
  // names: blank the constant and `String.includes("")` is true of every
  // string, so the assertion passes hardest exactly when the marker has become
  // invisible. Both halves came from the same import, so both moved together.
  // Found 2026-08-25 by the mutation gate, which listed that constant's
  // StringLiteral mutant as a survivor in a file at 100% line coverage.
  expect(calls.some((c) => c.includes("#ff00ff"))).toBe(true);
  expect(missingTileColors[0]).toBe("#ff00ff");
});

test("a resolved image still draws via drawImage, never the missing-tile marker", () => {
  // The other direction from the test above, so "always draw the marker
  // regardless of whether the key resolved" cannot pass unnoticed.
  const calls: string[] = [];
  const ctx = fakeCtx(calls);
  paint(ctx, [{ image: "tile:a", sx: 0, sy: 0, sw: 44, sh: 44, rot: 0 }], stubImages());
  expect(calls).toEqual(["drawImage:tile:a"]);
});

// --- renderSpectator's canvas SEAM (review finding C4, 2026-08-16) ---------
//
// Everything above tests paint()/strokeGrid() DIRECTLY, by calling them with
// a hand-built ctx. That proves those two functions behave correctly in
// isolation, but proves NOTHING about spectator.ts's renderGrid, which is
// the only code that actually WIRES them together against a real canvas —
// `const ctx = canvas.getContext("2d"); if (ctx) { paint(...); strokeGrid(...) }`.
// Under happy-dom, canvas.getContext("2d") always returns null, so that
// whole `if` body — the actual production wiring — runs ZERO times anywhere
// in this suite. A reviewer mutated it seven ways (delete the strokeGrid
// call; delete both draws; ignore extras.images; draw every op at 0,0 size
// 0; rotate about the corner; draw the grid BEFORE terrain — the exact
// defect that once shipped) and every one of the 532 tests that existed
// before this section stayed green.
//
// getContext on ViewExtras (spectator.ts) is the seam this section needs:
// an OPTIONAL override for how renderGrid obtains its 2D context, used only
// by this test. Never set by app.ts — a real browser's canvas.getContext
// always returns a context on its own, so production code has no reason to
// override it.

/** Every key resolves to itself (like stubImages above), so a scene with
 *  real terrain produces resolvable DrawOps without any real pack art. */
function tiledScene(): State {
  const st = newState();
  st.Scenes["s1"] = {
    ID: "s1", Name: "Room", GridWidth: 2, GridHeight: 2,
    Tiles: {
      "0,0": { Kind: "floor", Material: "earth", Art: "" },
      "1,0": { Kind: "floor", Material: "earth", Art: "" },
      "0,1": { Kind: "floor", Material: "earth", Art: "" },
      "1,1": { Kind: "floor", Material: "earth", Art: "" },
    },
    Objects: [], OpenDoors: {},
  };
  return st;
}

/** Records drawImage as "drawImage" and stroke() as "stroke", in call
 *  order, with nothing else recorded — the two facts the ordering test
 *  needs and nothing more, so a mutation this section is not aimed at
 *  cannot accidentally flip the assertion for an unrelated reason. */
function recordingCtx(calls: string[]): CanvasRenderingContext2D {
  return {
    fillStyle: "", strokeStyle: "", lineWidth: 0,
    save() {}, restore() {}, translate() {}, rotate() {},
    beginPath() {}, moveTo() {}, lineTo() {},
    drawImage() { record(calls, "drawImage"); },
    fillRect() { record(calls, "fillRect"); },
    stroke() { record(calls, "stroke"); },
    // The per-frame device-pixel-ratio scale (2026-09-05). Recorded, not a
    // no-op: this double's whole job is the ORDER of what reaches the context,
    // and a scale applied after the first drawImage would be a board drawn at
    // two different sizes in one frame.
    scale(x: number, y: number) { record(calls, `scale:${x},${y}`); },
  } as unknown as CanvasRenderingContext2D;
}

test("renderSpectator paints terrain, strokes the grid, and strokes it AFTER the terrain", () => {
  const calls: string[] = [];
  const ctx = recordingCtx(calls);
  const root = document.createElement("div");
  renderSpectator(root, tiledScene(), [], "connected", {
    images: stubImages(),
    getContext: () => ctx,
  });

  const lastDrawImage = calls.lastIndexOf("drawImage");
  const strokeIndex = calls.indexOf("stroke");
  // Terrain was actually painted (via drawImage — stubImages resolves every
  // key, so nothing here should hit the missing-tile marker's fillRect).
  expect(lastDrawImage).toBeGreaterThanOrEqual(0);
  // The grid was actually stroked.
  expect(strokeIndex).toBeGreaterThanOrEqual(0);
  // AND the stroke comes after the LAST terrain draw — the ordering defect
  // that once shipped (grid drawn first, then painted over by every tile).
  expect(strokeIndex).toBeGreaterThan(lastDrawImage);
  // AND THE DEVICE-PIXEL SCALE COMES FIRST OF ALL (2026-09-05). It is a
  // CUMULATIVE transform on the context, so anything drawn before it is drawn at
  // a different size than everything after it — one board, two scales, with the
  // seam falling wherever the call happens to sit.
  expect(calls[0]).toBe("scale:1,1");
});

test("with no seam supplied the board asks the canvas itself for a 2d context", () => {
  // The seam every other test in this section passes is an OVERRIDE, so those
  // tests leave its DEFAULT — `(c) => c.getContext("2d")`, the expression every
  // production call site actually runs, since app.ts never supplies one —
  // exercised by nothing at all. Two ways to break it are invisible here
  // otherwise, because happy-dom's canvas answers null to "2d" anyway and the
  // `if (ctx)` body is skipped either way: replacing the default with one that
  // returns nothing (a real browser then draws NO terrain, no fog and no
  // lattice — a permanently blank board), and asking the canvas for a context
  // type that is not "2d" (same blank board, since a browser answers null to a
  // name it does not know).
  //
  // So stand in for the browser at the one place happy-dom is not one: swap
  // HTMLCanvasElement.prototype.getContext for a recorder, render with NO
  // getContext among the extras, and read back BOTH what the board asked the
  // canvas for and whether what it got was drawn through. Restored in a
  // finally, since bun runs every test file in one process and this is a
  // global prototype (see support/dom.ts on that hazard).
  const asked: string[] = [];
  const drawn: string[] = [];
  const ctx = recordingCtx(drawn);
  const proto = HTMLCanvasElement.prototype as unknown as Record<string, unknown>;
  const real = proto["getContext"];
  proto["getContext"] = function (kind: string) { asked.push(kind); return ctx; };
  try {
    renderSpectator(document.createElement("div"), tiledScene(), [], "connected", {
      images: stubImages(),
    });
  } finally {
    proto["getContext"] = real;
  }
  // The board creates exactly one canvas, and asks it for the one context type
  // a 2D map is drawn through.
  expect(asked).toEqual(["2d"]);
  // And it drew through what it was handed, rather than obtaining a context and
  // dropping it.
  expect(drawn).toContain("drawImage");
  expect(drawn).toContain("stroke");
});

test("a board with no click handler is not dressed as clickable", () => {
  const grid = render(world()).querySelector(".grid") as HTMLElement;
  expect(grid.style.cursor).toBe("");
});

test("a board WITH a handler invites the click", () => {
  expect(board(world(), () => {}).el.style.cursor).toBe("crosshair");
});

// --- describe() must not throw on a malformed event -------------------------

test("an event missing the fields describe() reads degrades instead of throwing", () => {
  // The optional chaining in describe() is load-bearing: fold() tolerates
  // these events, so the feed meets them, and a throw here blanks the whole
  // page rather than dropping one row.
  const cases: Envelope[] = [
    env(1, { case: "actorAdded", value: create(ActorAddedSchema, {}) }),
    env(2, { case: "tokenPlaced", value: create(TokenPlacedSchema, { tokenId: "t", sceneId: "s", actorId: "a" }) }),
    env(3, { case: "tokenMoved", value: create(TokenMovedSchema, { tokenId: "t" }) }),
  ];
  for (const e of cases) {
    expect(() => describeEvent(e, STORY)).not.toThrow();
    expect(describeEvent(e, STORY).length).toBeGreaterThan(0);
  }
});

// VTT-475
test("an actor with neither name nor id still reads as something", () => {
  const e = env(1, { case: "actorAdded", value: create(ActorAddedSchema, { actor: { actorId: "", name: "" } }) });
  expect(describeEvent(e, STORY)).toBe("a creature comes into sight");
  const none = env(2, { case: "actorAdded", value: create(ActorAddedSchema, {}) });
  expect(describeEvent(none, STORY)).toBe("a creature comes into sight");
});

test("a position-less placement reads as the origin, not as undefined", () => {
  const e = env(1, { case: "tokenPlaced", value: create(TokenPlacedSchema, { tokenId: "t9", sceneId: "s", actorId: "a" }) });
  expect(describeEvent(e, STORY)).toBe("a creature is at 0,0");
});

test("an envelope with no payload at all reads as a generic event", () => {
  // An empty label is a blank row the reader cannot interpret.
  const bare = create(EnvelopeSchema, { eventId: "bare", sequence: 1n });
  expect(describeEvent(bare, STORY)).toBe("something happened");
});

// --- discs: the fallbacks and the optional sections -------------------------

// VTT-475
test("a disc is titled by name, falling back to `a creature`, never an id", () => {
  const st = world();
  st.Actors["a1"]!.name = "";
  const t = render(st).querySelector(".token") as HTMLElement;
  expect(t.title).toBe(UNNAMED);
  expect(t.dataset["tokenId"]).toBe("t1");
});

test("a named actor's disc is titled by the NAME, not the id", () => {
  expect((render(world()).querySelector(".token") as HTMLElement).title).toBe("Lera");
});

test("a token with no resources or conditions renders neither chips nor dots", () => {
  // `d.resources.length > 0` -> `>= 0` renders an empty chip strip on every
  // plain token, which is visual noise on a crowded board.
  const st = world();
  st.Actors["a1"]!.resources = {};
  st.Conditions = {};
  const t = render(st).querySelector(".token")!;
  expect(t.querySelector(".chips")).toBeNull();
  expect(t.querySelector(".dots")).toBeNull();
});

test("a token WITH them renders both containers", () => {
  const t = render(world(), [], { dm: true }).querySelector(".token")!;
  expect(t.querySelector(".chips")).not.toBeNull();
  expect(t.querySelector(".dots")).not.toBeNull();
});

// --- the story feed ---------------------------------------------------------

const whisper = (seq: number, w: { text: string; toActorIds?: string[]; fromActorId?: string }) =>
  env(seq, { case: "whisperAdded", value: create(WhisperAddedSchema, w) });

test("the Story draws the DM's whisper naming whom it is to, with the class whisper", () => {
  // VTT-597
  const root = render(twoParty(), [
    whisper(1, { text: "an arrow from the dark", toActorIds: ["a1"] }),
    whisper(2, { text: "you both hear it", toActorIds: ["a2", "a1"] }),
  ]);
  const lines = Array.from(root.querySelectorAll(".feed .whisper")).map((n) => n.textContent);
  expect(lines).toEqual([
    "The DM whispers to Lera: an arrow from the dark",
    "The DM whispers to Bram, Lera: you both hear it",
  ]);
  expect(root.querySelectorAll(".feed .mechanical")).toHaveLength(0);
});

test("the Story and the Events panel draw a party member's whisper to the DM by its name", () => {
  // VTT-597
  const root = render(world(), [whisper(1, { text: "I saw it", fromActorId: "a1" })], DM);
  expect(root.querySelector(".feed .whisper")?.textContent).toBe("Lera whispers to the DM: I saw it");
  expect(Array.from(root.querySelectorAll(".tick")).map((n) => n.textContent))
    .toContain("Lera whispers to the DM: I saw it");
});

test("the story panel is headed and says so when empty", () => {
  const root = render(world(), []);
  expect(Array.from(root.querySelectorAll("h2")).some((n) => n.textContent === "Story")).toBe(true);
  expect(root.querySelector(".empty")?.textContent).toBe("Nothing has happened yet.");
});

test("a beat carries the mechanical events it narrates", () => {
  // The for-loop over entry.events was free to be emptied: the narration
  // would render with the mechanics it describes silently missing.
  const log = [
    env(1, { case: "sessionStarted", value: create(SessionStartedSchema, { name: "S" }) }),
    env(2, { case: "narrationAdded", value: create(NarrationAddedSchema, { text: "The door groans.", as: "DM" }) }),
  ];
  const root = render(world(), log);
  // An unanchored narration is its own beat, separate from the mechanical
  // event before it (see buildFeed) — so assert across the feed, not within
  // the first article.
  expect(Array.from(root.querySelectorAll(".beat")).length).toBeGreaterThan(0);
  expect(root.querySelector(".speech")).not.toBeNull();
  expect(root.querySelector(".speaker")?.textContent).toBe("DM: ");
  expect(root.querySelector(".speech")?.textContent).toBe("DM: The door groans.");
  expect(Array.from(root.querySelectorAll(".mechanical")).length).toBeGreaterThan(0);
});

test("table talk with no speaker renders as narration, without a speaker span", () => {
  const log = [env(1, { case: "narrationAdded", value: create(NarrationAddedSchema, { text: "ooc: brb" }) })];
  const root = render(world(), log);
  expect(root.querySelector(".narration")).not.toBeNull();
  expect(root.querySelector(".speaker")).toBeNull();
});

// --- notes ------------------------------------------------------------------

test("notes are listed in sorted key order, headed, and say so when empty", () => {
  // `Object.keys(st.Notes).sort()` -> unsorted follows insertion, so the
  // list reorders itself as the DM edits.
  const st = world();
  st.Notes = {
    zeta: { Title: "Z", Text: "z", UpdatedSeq: 1, Visibility: NoteVisibility.PUBLIC },
    alpha: { Title: "A", Text: "a", UpdatedSeq: 2, Visibility: NoteVisibility.PUBLIC },
    mid: { Title: "M", Text: "m", UpdatedSeq: 3, Visibility: NoteVisibility.PUBLIC },
  };
  const titles = Array.from(render(st).querySelectorAll(".note h3")).map((n) => n.textContent);
  expect(titles).toEqual(["A", "M", "Z"]);

  const none = world();
  none.Notes = {};
  const root = render(none);
  expect(Array.from(root.querySelectorAll("h2")).some((n) => n.textContent === "Notes")).toBe(true);
  expect(Array.from(root.querySelectorAll(".empty")).some((n) => n.textContent === "No notes.")).toBe(true);
});

// --- ticker and status ------------------------------------------------------

test("each ticker row carries its description, under the Events heading", () => {
  const log = [env(7, { case: "sessionStarted", value: create(SessionStartedSchema, { name: "S" }) })];
  const root = render(world(), log, DM);
  expect(Array.from(root.querySelectorAll("h2")).some((n) => n.textContent === "Events")).toBe(true);
  expect(root.querySelector(".tick")?.textContent).toBe("session started — S");
});

test("the status bar shows the connection state and the session", () => {
  const root = render(world());
  expect(root.querySelector(".status")).not.toBeNull();
  expect(root.querySelector(".conn")?.textContent).toBe("connected");
  expect(root.querySelector(".session")?.textContent).toBe("session: Night One");
});

test("with only a CLOSED session the status does not claim one is open", () => {
  // `find((s) => s.EndSeq === 0)` -> `find(() => true)` names a finished
  // session as the live one.
  const st = world();
  st.Sessions = [{ ID: "s", Name: "Night One", StartSeq: 1, EndSeq: 9 }];
  // Assert the EXACT text, not just the absence of the name: an emptied
  // template also fails to contain "Night One", so `not.toContain` was
  // satisfied by a blank status bar.
  // The closed-session branch reports a COUNT, so the reader can tell "no
  // session open" from "no sessions at all".
  expect(render(st).querySelector(".session")?.textContent).toBe("sessions: 1");
});

// --- which scene is shown ---------------------------------------------------

test("the board shows the LAST scene by sorted id, so a new scene takes over", () => {
  // `Object.keys(st.Scenes).sort().at(-1)` — without the sort this follows
  // insertion order, and the party appears to walk backwards into the room
  // they just left.
  const st = world();
  st.Scenes["s2"] = { ID: "s2", Name: "The Vault", GridWidth: 3, GridHeight: 3 };
  st.Scenes["s0"] = { ID: "s0", Name: "The Steps", GridWidth: 2, GridHeight: 2 };
  expect(render(st).querySelector(".grid")?.getAttribute("data-scene-id")).toBe("s2");
});

test("a state with no scenes at all says so rather than rendering a blank board", () => {
  const st = world();
  st.Scenes = {};
  st.Tokens = {};
  expect(Array.from(render(st).querySelectorAll(".empty")).some((n) => n.textContent === "No scene yet.")).toBe(true);
});

// --- the extras slots -------------------------------------------------------

test("panel, console and toast appear only when supplied", () => {
  const plain = document.createElement("div");
  renderSpectator(plain, world(), [], "connected");
  expect(plain.querySelector(".toast")).toBeNull();

  const full = document.createElement("div");
  const panel = document.createElement("div"); panel.className = "my-panel";
  const console_ = document.createElement("div"); console_.className = "my-console";
  renderSpectator(full, world(), [], "connected", { panel, console: console_, toast: "nope" });
  expect(full.querySelector(".my-panel")).not.toBeNull();
  expect(full.querySelector(".my-console")).not.toBeNull();
  expect(full.querySelector(".toast")?.textContent).toBe("nope");
});

// --- the board's own armed indication (Task 4) ------------------------------
//
// The console or panel that armed doors is not the only thing on screen: §8
// of the spec records a DM who arms doors, walks away and comes back --
// their clicks have stopped moving tokens, and nothing but the board itself
// is in front of them at that moment.

test("doors armed marks the board's canvas container and adds a legible label", () => {
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "connected", { doorsArmed: true });
  const grid = root.querySelector(".grid") as HTMLElement;
  expect(grid.classList.contains("armed")).toBe(true);
  const label = root.querySelector(".armed-label");
  expect(label).not.toBeNull();
  expect(label!.textContent!.length).toBeGreaterThan(0);
});

test("doors NOT armed leaves the board plain -- no class, no label", () => {
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "connected", { doorsArmed: false });
  const grid = root.querySelector(".grid") as HTMLElement;
  expect(grid.classList.contains("armed")).toBe(false);
  expect(root.querySelector(".armed-label")).toBeNull();
});

test("doorsArmed omitted entirely reads the same as false, not as undefined leaking through", () => {
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "connected", {});
  expect((root.querySelector(".grid") as HTMLElement).classList.contains("armed")).toBe(false);
  expect(root.querySelector(".armed-label")).toBeNull();
});

test("the ticker section carries its class, and headings carry none", () => {
  const root = render(world(), [env(1, { case: "sessionStarted", value: create(SessionStartedSchema, { name: "S" }) })], DM);
  expect(root.querySelector(".ticker")).not.toBeNull();
  // `if (cls) n.className = cls` -> always-assign writes undefined, which
  // stringifies to a literal "undefined" class on every unstyled element.
  for (const h of Array.from(root.querySelectorAll("h2"))) expect(h.className).toBe("");
});

// VTT-445 VTT-1458
test("a window not asked for the Events panel draws none, and its Story still draws the game's lines", () => {
  // More entries than the Events panel shows, so a bounded Story goes red.
  const log = Array.from({ length: 45 }, (_, i) =>
    env(i + 1, { case: "attackRolled", value: create(AttackRolledSchema, { total: i }) }),
  );
  const root = render(world(), log);
  expect(root.querySelectorAll("section.ticker").length).toBe(0);
  expect(Array.from(root.querySelectorAll("h2"), (h) => h.textContent)).not.toContain("Events");
  const names = namer(world(), log, false, undefined);
  expect(Array.from(root.querySelectorAll(".feed .mechanical"), (n) => n.textContent))
    .toEqual(log.map((e) => describeEvent(e, names)));
});

// VTT-1458 VTT-810 VTT-818
test("at a companion's first sight the Story draws no line for its run, its control or its arrival", () => {
  // The log's own entries carry no event id; what it forwards from the world does.
  const own = (seq: number, payload: Envelope["payload"]): Envelope =>
    create(EnvelopeSchema, { sequence: BigInt(seq), payload });
  const bram = (sheet: { attributes?: Record<string, number>; resources?: Record<string, { current: number; max: number }> }) =>
    create(ActorAddedSchema, { actor: { actorId: "a2", name: "Bram", kind: ActorKind.PARTY_MEMBER, ...sheet } });
  const granted = create(ActorControlGrantedSchema, { actorId: "a2", participantId: "p-friend", kind: ActorKind.PARTY_MEMBER });
  const log = [
    env(1, { case: "sceneCreated", value: create(SceneCreatedSchema, { sceneId: "s1", name: "The Hall", gridWidth: 6, gridHeight: 4 }) }),
    own(2, { case: "actorAdded", value: bram({}) }),
    own(3, { case: "actorControlGranted", value: granted }),
    own(4, { case: "actorRemoved", value: create(ActorRemovedSchema, { actorId: "a2" }) }),
    own(5, { case: "actorAdded", value: bram({ attributes: { might: 2 }, resources: { vigor: { current: 3, max: 10 } } }) }),
    own(6, { case: "actorControlGranted", value: granted }),
    own(7, { case: "conditionApplied", value: create(ConditionAppliedSchema, { actorId: "a2", conditionId: "dazed", source: "dm" }) }),
    own(8, { case: "tokenPlaced", value: create(TokenPlacedSchema, { tokenId: "t2", sceneId: "s1", actorId: "a2", position: { x: 4, y: 1 } }) }),
    env(9, { case: "doorOpened", value: create(DoorOpenedSchema, { sceneId: "s1", at: { x: 3, y: 1 } }) }),
  ];
  const root = render(fold(log), log);
  const story = Array.from(root.querySelectorAll(".feed .mechanical"), (n) => n.textContent);
  expect(story).toEqual(["Bram is in the party", "a door opened"]);
  expect(root.querySelector('[data-token-id="t2"]')).not.toBeNull();
});

// VTT-1154 VTT-810 VTT-1458
test("a party member corrected at its first sight draws no line of its sheet or its control, and the Events panel draws each", () => {
  // The log's own entries carry no event id; what it forwards from the world does.
  const own = (seq: number, payload: Envelope["payload"]): Envelope =>
    create(EnvelopeSchema, { sequence: BigInt(seq), payload });
  const log = [
    env(2, { case: "sceneCreated", value: create(SceneCreatedSchema, { sceneId: "s1", name: "The Hall", gridWidth: 6, gridHeight: 4 }) }),
    own(3, { case: "actorAdded", value: create(ActorAddedSchema, { actor: { actorId: "a2", name: "Bram", kind: ActorKind.PARTY_MEMBER } }) }),
    own(4, { case: "actorControlGranted", value: create(ActorControlGrantedSchema, {
      actorId: "a2", participantId: "p-friend", kind: ActorKind.PARTY_MEMBER }) }),
    own(5, { case: "resourceAdded", value: create(ResourceAddedSchema, { actorId: "a2", resource: "vigor", value: { current: 3, max: 10 } }) }),
    own(6, { case: "referenceAdded", value: create(ReferenceAddedSchema, {
      actorId: "a2", referenceId: "r-slash", reference: { entryId: "slash", place: "powers" } }) }),
    own(7, { case: "tokenPlaced", value: create(TokenPlacedSchema, { tokenId: "t2", sceneId: "s1", actorId: "a2", position: { x: 4, y: 1 } }) }),
  ];
  const root = render(fold(log), log, { ticker: true, dm: true });
  expect(Array.from(root.querySelectorAll(".feed .beat p"), (n) => n.textContent))
    .toEqual(["Bram is in the party"]);
  expect(Array.from(root.querySelectorAll(".ticker .tick"), (n) => n.textContent)).toEqual([
    "Bram is at 4,1", "Bram now holds slash in powers", "Bram now has vigor at 3", "control of Bram given",
    "Bram is in the party", 'scene "The Hall"',
  ]);
  expect(root.querySelector('[data-token-id="t2"]')).not.toBeNull();
});

// VTT-871 VTT-872 VTT-820 VTT-447
test("the Story draws a door as an event with no square, and none the log corrected, and the Events panel draws each with its square", () => {
  const own = (seq: number, payload: Envelope["payload"]): Envelope =>
    create(EnvelopeSchema, { sequence: BigInt(seq), payload });
  const at = { x: 3, y: 1 };
  const log = [
    env(1, { case: "sceneCreated", value: create(SceneCreatedSchema, { sceneId: "s1", name: "The Hall", gridWidth: 6, gridHeight: 4 }) }),
    env(2, { case: "doorOpened", value: create(DoorOpenedSchema, { sceneId: "s1", at }) }),
    own(3, { case: "doorClosed", value: create(DoorClosedSchema, { sceneId: "s1", at }) }),
    own(4, { case: "doorOpened", value: create(DoorOpenedSchema, { sceneId: "s1", at }) }),
    env(5, { case: "doorClosed", value: create(DoorClosedSchema, { sceneId: "s1", at }) }),
  ];
  const root = render(fold(log), log, { ticker: true, dm: true });
  expect(Array.from(root.querySelectorAll(".feed .beat p"), (n) => n.textContent)).toEqual(["a door opened", "a door closed"]);
  expect(Array.from(root.querySelectorAll(".ticker .tick"), (n) => n.textContent)).toEqual([
    "a door closed at 3,1", "a door opened at 3,1", "a door closed at 3,1", "a door opened at 3,1", 'scene "The Hall"',
  ]);
});

// VTT-871 VTT-872
test("a door event naming an actor names it as the window names an actor, in the Story without its square and on the Events panel with it", () => {
  const at = { x: 3, y: 1 };
  const far = { x: 4, y: 2 };
  const actor = (seq: number, actorId: string, name: string, kind: ActorKind) =>
    env(seq, { case: "actorAdded", value: create(ActorAddedSchema, { actor: { actorId, name, kind } }) });
  const log = [
    env(1, { case: "sceneCreated", value: create(SceneCreatedSchema, { sceneId: "s1", name: "The Hall", gridWidth: 6, gridHeight: 4 }) }),
    actor(2, "act-lera", "Lera", ActorKind.PARTY_MEMBER),
    actor(3, "act-gob", "Grukk", ActorKind.NON_PARTY),
    actor(4, "act-lurk", "Lurker", ActorKind.NON_PARTY),
    env(5, { case: "tokenPlaced", value: create(TokenPlacedSchema, {
      tokenId: "t-gob", sceneId: "s1", actorId: "act-gob", position: { x: 5, y: 1 }, name: "an angry goblin", gmName: "Goblin Cutter",
    }) }),
    env(6, { case: "doorOpened", value: create(DoorOpenedSchema, { sceneId: "s1", at, actorId: "act-lera" }) }),
    env(7, { case: "doorClosed", value: create(DoorClosedSchema, { sceneId: "s1", at, actorId: "act-gob" }) }),
    env(8, { case: "doorOpened", value: create(DoorOpenedSchema, { sceneId: "s1", at: far, actorId: "act-lurk" }) }),
  ];
  const doors = (root: HTMLElement, where: string) =>
    Array.from(root.querySelectorAll(where), (n) => n.textContent).filter((t) => t?.includes("door"));
  const player = render(fold(log), log);
  expect(doors(player, ".feed .beat p")).toEqual(["Lera opened a door", "an angry goblin closed a door", "a creature opened a door"]);
  const dm = render(fold(log), log, { ticker: true, dm: true });
  expect(doors(dm, ".feed .beat p")).toEqual(["Lera opened a door", "Goblin Cutter closed a door", "Lurker opened a door"]);
  expect(doors(dm, ".ticker .tick")).toEqual([
    "Lurker opened a door at 4,2", "Goblin Cutter closed a door at 3,1", "Lera opened a door at 3,1",
  ]);
});

test("a scene keyed by the empty string is still rendered", () => {
  // Pins that `.at(-1)` picks the last sorted key even when that key is the
  // empty string — `.at(-1) ?? ""` must not treat a real "" key as "no scene".
  //
  // It does NOT kill the `?? ""` fallback itself: the fallback fires only
  // when there are NO scenes at all (`.at(-1)` undefined), and this fixture
  // has one scene, reached directly by `.at(-1)` returning "" -- never via
  // the `??`. "a prototype-injected empty-string scene defeats the
  // renderSpectator `?? ""` equivalence claim" (below) is what kills the
  // fallback -- named here rather than "the next test", which stops being
  // true the moment anything is inserted between them.
  const st = world();
  st.Scenes = { "": { ID: "", Name: "Nowhere", GridWidth: 2, GridHeight: 2 } };
  st.Tokens = {};
  const root = render(st);
  expect(root.querySelector(".grid")).not.toBeNull();
  expect(Array.from(root.querySelectorAll(".empty")).some((n) => n.textContent === "No scene yet.")).toBe(false);
});

test("a prototype-injected empty-string scene defeats the renderSpectator `?? \"\"` equivalence claim -- the entry is WITHDRAWN, not filed", () => {
  // ts-mutation-equivalents.txt carried an entry for
  // `Object.keys(st.Scenes).sort().at(-1) ?? ""` (renderSpectator's own
  // scene pick, immediately above where it calls renderGrid) arguing that
  // whatever string the fallback yields is "looked up in st.Scenes and
  // missed either way". That argument is the SAME SHAPE that turned out
  // false for the scene pick view/player.ts once held (same fallback
  // expression, fix round 2): it misses the PROTOTYPE CHAIN. A key outside
  // `Object.keys(st.Scenes)` still resolves through whatever `st.Scenes`
  // inherits from, and "zero own keys" says nothing about what is
  // inherited.
  //
  // st.Scenes here has ZERO OWN keys (`.at(-1)` is undefined, so the `??`
  // fires either way) but a PROTOTYPE that answers "" with a real scene --
  // never a state fold() can build (fold.ts always hands Scenes an
  // `Object.create(null)` via state.ts's emptyMap), the same
  // hand-built-past-the-fold category doors.test.ts already uses for this
  // module family. The real fallback ("") finds the scene via the
  // prototype and renders its heading; the mutant's fallback ("Stryker was
  // here!") is not on that prototype either, finds nothing, and renders
  // "No scene yet." instead -- a real, reproduced divergence.
  const st = newState();
  const fakeScene = { ID: "", Name: "Ghost Hall", GridWidth: 4, GridHeight: 4 };
  Object.setPrototypeOf(st.Scenes, { "": fakeScene });
  const root = render(st);
  // Scoped to `.board` specifically, not the page's first h2: under the
  // mutant, renderGrid's early "no scene" return means the board renders NO
  // h2 at all, and the page's first h2 becomes the feed's "Story" heading
  // instead -- a real divergence, but a confusing one to read off an
  // unscoped query.
  expect(root.querySelector(".board h2")?.textContent).toBe("Ghost Hall");
  expect(Array.from(root.querySelectorAll(".empty")).some((n) => n.textContent === "No scene yet.")).toBe(false);
});

test("omitted extras leave no trace, not the word 'undefined'", () => {
  // `if (extras.panel)` -> always-push appends undefined to the node list,
  // which renders as text next to the board.
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "connected");
  expect(root.textContent).not.toContain("undefined");
  expect(root.querySelector(".my-panel")).toBeNull();
});

// --- the panel's selection state --------------------------------------------

test("the selected actor's chip is marked, and the others are not", () => {
  const st = world();
  st.Actors["a2"] = {
    actorId: "a2", name: "Bran", moduleId: "", attributes: {}, resources: {}, categories: {}, perValue: {}, controllerId: "p-me", controllerIds: ["p-me"], teamId: "", kind: ActorKind.UNSPECIFIED, references: abilityRefs("jab", "poke", "m", "swing", "surge"),
  };
  const p = panel(st, [atWill], { selectedActorId: "a2", selectedAbilityId: "" });
  expect(p.button("Bran").className).toBe("chip sel");
  expect(p.button("Lera").className).toBe("chip");
});

test("clicking an actor selects it, drops any armed ability, and repaints", () => {
  const st = world();
  st.Actors["a2"] = {
    actorId: "a2", name: "Bran", moduleId: "", attributes: {}, resources: {}, categories: {}, perValue: {}, controllerId: "p-me", controllerIds: ["p-me"], teamId: "", kind: ActorKind.UNSPECIFIED, references: abilityRefs("jab", "poke", "m", "swing", "surge"),
  };
  const p = panel(st, [atWill], { selectedActorId: "a1", selectedAbilityId: "swing" });
  p.button("Bran").click();
  expect(p.ui.selectedActorId).toBe("a2");
  // Switching actor must disarm: the armed ability belonged to the old one.
  expect(p.ui.selectedAbilityId).toBe("");
  expect(p.repaints()).toBe(1);
});

test("an actor with no name falls back to its id on the chip", () => {
  const st = world();
  st.Actors["a1"]!.name = "";
  expect(panel(st, [atWill]).button("a1")).toBeDefined();
});

test("clicking an ability arms it; clicking the armed one disarms", () => {
  // `selectedAbilityId === ab.id ? "" : ab.id` is a TOGGLE, and both arms
  // were free to be replaced by a constant.
  const armed = panel(world(), [atWill], { selectedActorId: "a1", selectedAbilityId: "" });
  armed.button("Swing").click();
  expect(armed.ui.selectedAbilityId).toBe("swing");
  expect(armed.repaints()).toBe(1);

  const disarm = panel(world(), [atWill], { selectedActorId: "a1", selectedAbilityId: "swing" });
  disarm.button("Swing").click();
  expect(disarm.ui.selectedAbilityId).toBe("");
});

test("the armed ability's chip is marked", () => {
  const p = panel(world(), [atWill], { selectedActorId: "a1", selectedAbilityId: "swing" });
  expect(p.button("Swing").className).toBe("chip sel");
});

// VTT-1516
test("an ability that spends no resource is enabled, and untitled when the ruleset names no such ability", () => {
  const p = panel(world(), [atWill]);
  expect(p.button("Swing").disabled).toBe(false);
  expect(p.button("Swing").title).toBe("");
});

test("an affordable resource ability names its cost without the shortfall note", () => {
  const cheap: Ability = {
    id: "jab", name: "Jab", range: 1, maxTargets: 1,
    usage: { kind: "resource", resource: "vigor", cost: 1 },
  };
  const p = panel(world(), [cheap]);
  expect(p.button("Jab").disabled).toBe(false);
  expect(p.button("Jab").title).toBe("vigor 3/10, costs 1");
});

// VTT-815
test("a resource chip, its Events panel line and an ability's cost name the resource by its display name", () => {
  const props: Property[] = [{ key: "vigor", type: "resource", name: "Vigor Points", description: "How much fight is left." }];
  const chip = render(world(), [], { properties: props, dm: true }).querySelector(".chip") as HTMLElement;
  expect(chip.title).toBe("Vigor Points");
  const changed = env(1, { case: "resourceChanged", value: create(ResourceChangedSchema, { actorId: "a1", resource: "vigor", newValue: 3 }) });
  expect(describeEvent(changed, namer(world(), [], false, [], props))).toContain("Vigor Points → 3");
  const cheap: Ability = {
    id: "jab", name: "Jab", range: 1, maxTargets: 1,
    usage: { kind: "resource", resource: "vigor", cost: 1 },
  };
  const ui: PlayerUIState = { selectedActorId: "", selectedAbilityId: "", doorsArmed: false };
  const node = renderPlayerPanel(world(), me, [cheap], ui, async () => ok(), () => {}, undefined, undefined, props,
    { places: [NOVEMBER] });
  const jab = Array.from(node.querySelectorAll("button")).find((b) => b.textContent === "Jab")!;
  expect(jab.title).toBe("Vigor Points 3/10, costs 1");
});

// VTT-815
test("the Events panel names a declared resource by its display name", () => {
  const props: Property[] = [{ key: "vigor", type: "resource", name: "Vigor Points", description: "How much fight is left." }];
  const changed = env(1, { case: "resourceChanged", value: create(ResourceChangedSchema, { actorId: "a1", resource: "vigor", newValue: 3 }) });
  const ticker = render(world(), [changed], { ticker: true, dm: true, properties: props });
  expect(Array.from(ticker.querySelectorAll(".ticker .tick"), (n) => n.textContent)).toEqual(["Lera Vigor Points → 3"]);
});

test("a resource ability naming no resource names no resource in its cost", () => {
  const malformed: Ability = { id: "m", name: "Malformed", range: 1, maxTargets: 1, usage: { kind: "resource", cost: 2 } };
  expect(panel(world(), [malformed]).button("Malformed").title).toBe(", costs 2 — not enough");
});

// --- no token on the board --------------------------------------------------

test("an actor with no token is said so, and every ability is disabled", () => {
  // `disabled = !can || tokenId === ""` — the second arm. An affordable
  // ability with nowhere to act from must not look usable.
  const st = world();
  st.Tokens = {};
  const p = panel(st, [atWill]);
  expect(p.node.textContent).toContain("no token on the board");
  expect(p.button("Swing").disabled).toBe(true);
});

test("with a token present the panel invites a board click instead", () => {
  const p = panel(world(), []);
  expect(p.node.querySelector(".hint")?.textContent).toBe("Click the board to move.");
  expect(p.node.textContent).not.toContain("no token on the board");
});

// VTT-1228
test("with nothing armed and an ability button drawn, the hint names the two steps", () => {
  const p = panel(world(), [atWill]);
  expect(p.node.querySelector(".hint")?.textContent).toBe(
    "Click the board to move. Choose an ability, then its target.",
  );
  const st = world();
  st.Tokens = {};
  expect(panel(st, [atWill]).node.textContent).not.toContain("Choose an ability");
});

// VTT-1234
test("with a pair armed that has a reach, the panel says to click a marked token or a button", () => {
  const armed = { selectedActorId: "a1", selectedAbilityId: "swing" };
  const p = panel(world(), [atWill], armed);
  expect(p.node.querySelector(".hint")?.textContent).toBe("Click a marked token, or a button below.");
  const hint = p.node.querySelector(".hint")!;
  const first = p.node.querySelector('[data-action="use-ability"]')!;
  expect(hint.compareDocumentPosition(first) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
  expect(p.node.textContent).not.toContain("Click the board to move");
  const doors = panel(world(), [atWill], { ...armed, doorsArmed: true });
  expect(doors.node.querySelector(".hint")).toBeNull();
  expect(doors.node.querySelectorAll('[data-action="use-ability"]').length).toBeGreaterThan(0);
  expect(panel(world(), [atWill]).node.textContent).not.toContain("Click a marked token");
  const off = world();
  off.Tokens = {};
  const none = panel(off, [atWill], armed);
  expect(none.node.textContent).not.toContain("Click a marked token");
  expect(none.node.querySelectorAll('[data-action="use-ability"]').length).toBe(0);
});

test("with no token there is no move hint either", () => {
  const st = world();
  st.Tokens = {};
  expect(panel(st, [atWill]).node.querySelector(".hint")).toBeNull();
});

// --- targets ----------------------------------------------------------------

// VTT-436
test("a target button sends the ability at that token's actor, then disarms", () => {
  const st = world();
  st.Actors["a2"] = {
    actorId: "a2", name: "Bran", moduleId: "", attributes: {}, resources: {}, categories: {}, perValue: {}, controllerId: "p-them", controllerIds: ["p-them"], teamId: "", kind: ActorKind.UNSPECIFIED, references: {},
  };
  st.Tokens["t2"] = { ID: "t2", SceneID: "s1", ActorID: "a2", X: 3, Y: 1, Name: "a tall stranger" };
  const p = panel(st, [atWill], { selectedActorId: "a1", selectedAbilityId: "swing" });
  p.button("a tall stranger").click();
  expect(p.sent).toHaveLength(1);
  expect(p.sent[0]!.command.case).toBe("useAbility");
  expect(p.sent[0]!.command.value).toEqual(
    expect.objectContaining({ actorId: "a1", abilityId: "swing", targetIds: ["a2"] }),
  );
  expect(p.ui.selectedAbilityId).toBe("");
  expect(p.repaints()).toBe(1);
});

// VTT-475
test("a target with no actor name is labelled `a creature`, never by its id", () => {
  const st = world();
  st.Tokens["t2"] = { ID: "t2", SceneID: "s1", ActorID: "ghost", X: 3, Y: 1 };
  const p = panel(st, [atWill], { selectedActorId: "a1", selectedAbilityId: "swing" });
  expect(p.button(UNNAMED)).toBeDefined();
  expect(Array.from(p.node.querySelectorAll("button"), (b) => b.textContent)).not.toContain("t2");
});

test("the targets heading names the ability's range", () => {
  const st = world();
  const reach: Ability = { id: "poke", name: "Poke", range: 3, maxTargets: 1, usage: { kind: "atWill" } };
  const p = panel(st, [reach], { selectedActorId: "a1", selectedAbilityId: "poke" });
  expect(Array.from(p.node.querySelectorAll("h3")).some((n) => n.textContent === "Targets (range 3)")).toBe(true);
});

test("an armed ability always lists at least the actor's own square", () => {
  // This is why the panel has no empty-state for the target list. The acting
  // token is at Chebyshev distance 0 from itself and shares its own SceneID,
  // so it survives both of targetableTokens' filters for any range >= 0 —
  // range 0, the tightest a ruleset can declare, still lists it.
  //
  // The former "nothing in range" branch was removed once the open question
  // it was waiting on got an answer: the ruleset compiler REJECTS a negative
  // range (internal/rules/compile.go, "targeting.range must not be
  // negative"), so no ability that reaches this client can carry one. There
  // is no reachable input that empties this list, and a rendered empty-state
  // for an impossible case reads as a handled one.
  const p = panel(world(), [{ id: "poke", name: "Poke", range: 0, maxTargets: 1, usage: { kind: "atWill" } }],
                  { selectedActorId: "a1", selectedAbilityId: "poke" });
  expect(p.node.querySelector(".empty")).toBeNull();
  expect(p.button("Lera")).toBeDefined();
});

// --- saying something -------------------------------------------------------

// VTT-520
test("Send narrates the trimmed text, and an accepted line clears the box and repaints", async () => {
  const p = panel(world(), []);
  p.input("text").value = "  The door groans.  ";
  p.button("Send").click();
  expect(p.sent).toHaveLength(1);
  expect(p.sent[0]!.command.case).toBe("addNarration");
  expect(p.sent[0]!.command.value).toEqual(expect.objectContaining({ text: "The door groans." }));
  await settle();
  expect(p.input("text").value).toBe("");
  expect(p.repaints()).toBe(1);
});

// VTT-600
test("an in-character speaker is carried, and a blank one is omitted", async () => {
  for (const who of [dmMe, agentMe]) {
    const named = sayTable(who);
    named.type("as", "  Lera  ");
    named.type("text", "Hold.");
    named.send();
    await settle();
    expect(named.sent[0]!.command.value).toEqual(expect.objectContaining({ as: "Lera" }));
  }

  const anon = sayTable(dmMe);
  anon.type("as", "   ");
  anon.type("text", "ooc: brb");
  anon.send();
  await settle();
  expect((anon.sent[0]!.command.value as Record<string, unknown>)["as"] ?? "").toBe("");
});

test("Enter in the text box sends; another key does not", () => {
  // The keydown handler was free to be emptied, and its key check to be
  // forced true — under which every keystroke fires a narration.
  const p = panel(world(), []);
  p.input("text").value = "Go.";
  p.input("text").dispatchEvent(new KeyboardEvent("keydown", { key: "a", bubbles: true }));
  expect(p.sent).toHaveLength(0);
  p.input("text").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
  expect(p.sent).toHaveLength(1);
});

test("empty or whitespace-only text sends nothing", () => {
  for (const v of ["", "   "]) {
    const p = panel(world(), []);
    p.input("text").value = v;
    p.button("Send").click();
    expect(p.sent).toHaveLength(0);
    expect(p.repaints()).toBe(0);
  }
});

test("with no abilities at all the panel omits the abilities section", () => {
  const p = panel(world(), []);
  expect(Array.from(p.node.querySelectorAll("h3")).some((n) => n.textContent === "Abilities")).toBe(false);
  expect(p.node.querySelector(".player")).toBeNull();
});

test("the panel's structure carries the classes the stylesheet targets", () => {
  const p = panel(world(), [atWill]);
  expect(p.node.className).toBe("player");
  expect(p.node.querySelectorAll(".row").length).toBeGreaterThan(0);
  expect(p.input("text").className).toBe("text");
  // Headings are built without a class; an always-assign writes the string
  // "undefined" into className.
  for (const h of Array.from(p.node.querySelectorAll("h2,h3"))) expect(h.className).toBe("");
});

// VTT-836
test("the panel's headings say what each section is", () => {
  const p = panel(world(), [atWill]);
  expect(Array.from(p.node.querySelectorAll("h2")).map((n) => n.textContent)).toEqual(["Lera"]);
  const h3 = Array.from(p.node.querySelectorAll("h3")).map((n) => n.textContent);
  expect(h3).toContain("Abilities");
  expect(h3).toContain("Say something");
});

test("the empty-state messages are the ones a player can act on", () => {
  const none = world();
  reassign(none.Actors["a1"]!, "someone-else");
  expect(panel(none, [atWill]).node.querySelector(".empty")?.textContent)
    .toBe("You do not control an actor yet.");

  const noToken = world();
  noToken.Tokens = {};
  expect(panel(noToken, [atWill]).node.querySelector(".empty")?.textContent)
    .toBe("That actor has no token on the board yet.");
});

test("an unarmed ability's chip is NOT marked selected", () => {
  // `selectedAbilityId === ab.id ? "chip sel" : "chip"` -> always-selected
  // marks every ability as armed at once.
  const second: Ability = { id: "jab", name: "Jab", range: 1, maxTargets: 1, usage: { kind: "atWill" } };
  const p = panel(world(), [atWill, second], { selectedActorId: "a1", selectedAbilityId: "swing" });
  expect(p.button("Swing").className).toBe("chip sel");
  expect(p.button("Jab").className).toBe("chip");
});

test("a selection naming an actor that no longer exists renders nothing further", () => {
  // `if (!actor) return wrap` — the actor can vanish between a click and the
  // repaint that follows it. Continuing past this point reads resources off
  // undefined and throws, taking the panel down.
  const st = world();
  const ui: PlayerUIState = { selectedActorId: "gone", selectedAbilityId: "", doorsArmed: false };
  let node: HTMLElement | null = null;
  expect(() => {
    node = renderPlayerPanel(st, me, [atWill], ui, async () => ok(), () => {}, undefined, undefined, undefined,
      { places: [NOVEMBER] });
  }).not.toThrow();
  expect(Array.from(node!.querySelectorAll("h3")).some((n) => n.textContent === "Abilities")).toBe(false);
});

test("an armed ability with no token on the board offers no targets", () => {
  // `armed && tokenId !== ""` — the second arm. Offering target buttons for an
  // actor with nowhere to act from sends a command the server will refuse.
  const st = world();
  st.Tokens = {};
  const p = panel(st, [atWill], { selectedActorId: "a1", selectedAbilityId: "swing" });
  expect(Array.from(p.node.querySelectorAll("h3")).some((n) => n.textContent?.startsWith("Targets"))).toBe(false);
});

test("the panel's rows, form and chips carry their classes", () => {
  const st = world();
  st.Tokens["t2"] = { ID: "t2", SceneID: "s1", ActorID: "a1", X: 3, Y: 1 };
  const p = panel(st, [atWill], { selectedActorId: "a1", selectedAbilityId: "swing" });
  // Actor picker, abilities row, targets row.
  expect(p.node.querySelectorAll(".row").length).toBeGreaterThanOrEqual(3);
  expect(p.node.querySelector(".say")).not.toBeNull();
  // Every button in the panel is a chip, including Send and the target ones.
  for (const b of Array.from(p.node.querySelectorAll("button"))) {
    expect(b.className.startsWith("chip")).toBe(true);
  }
  expect(p.button("Send").className).toBe("chip");
});

test("both say-something boxes carry a placeholder", () => {
  // Presence, not wording — the same rule as the DM console: an unlabelled
  // pair of boxes gives no clue which one is the speaker.
  const t = sayTable(dmMe);
  expect(panel(world(), []).input("text").placeholder.length).toBeGreaterThan(0);
  expect(t.box("as").placeholder.length).toBeGreaterThan(0);
  expect(t.box("text").placeholder.length).toBeGreaterThan(0);
  expect(t.box("as").placeholder).not.toBe(t.box("text").placeholder);
});

// VTT-532
test("a DM's or an agent's panel draws no Say, and a player's draws its line box and Send", () => {
  for (const who of [dmMe, agentMe]) {
    const p = panel(world(), [], {}, who);
    const headings = Array.from(p.node.querySelectorAll("h3")).map((h) => h.textContent);
    expect([
      who.role,
      p.button("Lera") !== undefined,
      p.node.querySelector('[data-field="say-as"]') !== null,
      p.node.querySelector('[data-field="say-text"]') !== null,
      p.node.querySelector('[data-action="add-narration"]') !== null,
      headings.includes("Say something"),
    ]).toEqual([who.role, true, false, false, false, false]);
  }
  const player = panel(world(), []);
  expect([
    player.node.querySelector('[data-field="say-text"]')?.tagName,
    player.node.querySelector('[data-action="add-narration"]')?.textContent,
  ]).toEqual(["INPUT", "Send"]);
});

// VTT-528
test("a player's line box names /ooc in its placeholder", () => {
  expect(panel(world(), []).input("text").placeholder).toContain("/ooc");
});

// --- presence and manual reconnect (T5) ------------------------------------

test("the status header lists who is at the table", () => {
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "connected", {
    participants: [
      { participantId: "p-1", displayName: "Ada" },
      { participantId: "p-2", displayName: "Bo" },
    ],
  });
  expect(root.querySelector(".present")).not.toBeNull();
  const names = Array.from(root.querySelectorAll(".participant")).map((n) => n.textContent);
  expect(names).toEqual(["Ada", "Bo"]);
});

test("a table of one still shows the list rather than hiding it", () => {
  // Hiding at one would make "nobody else is here" indistinguishable from
  // "presence is broken", which is the reading a player will reach for the
  // moment they are alone unexpectedly.
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "connected", {
    participants: [{ participantId: "p-1", displayName: "Ada" }],
  });
  expect(Array.from(root.querySelectorAll(".participant")).map((n) => n.textContent)).toEqual(["Ada"]);
});

test("a closed connection offers a reconnect control", () => {
  // Reconnection is MANUAL by spec §3.4: the server cannot know when someone's
  // network came back, so the client offers the action and the person decides.
  const root = document.createElement("div");
  let clicked = 0;
  renderSpectator(root, world(), [], "closed", { onReconnect: () => clicked++ });
  const btn = root.querySelector(".reconnect") as HTMLButtonElement | null;
  expect(btn).not.toBeNull();
  // The LABEL too: a blank button is clickable and passes a presence-only
  // assertion, while telling the player nothing.
  expect(btn!.textContent).toBe("Reconnect");
  btn!.click();
  expect(clicked).toBe(1);
});

test("an open connection offers no reconnect control", () => {
  // Otherwise the button is always there, and clicking it drops a healthy
  // session for no reason.
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "open", { onReconnect: () => {} });
  expect(root.querySelector(".reconnect")).toBeNull();
});

test("a closed connection with no handler shows no dead button", () => {
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "closed");
  expect(root.querySelector(".reconnect")).toBeNull();
});

test("with no participants supplied the list renders empty, not fabricated", () => {
  // Pins the `?? []` default. Without an assertion here, replacing it with a
  // non-empty array renders a participant nobody sent.
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "connected");
  expect(root.querySelector(".present")).not.toBeNull();
  expect(root.querySelectorAll(".participant")).toHaveLength(0);
});

// --- the perch: whose eyes a spectator is looking through -------------------
//
// The shoulders are the party members the gateway's last WatchableChanged
// names (SPEC-022, VTT-403), never the folded log's roster: a spectator
// watching nobody holds no log at all.

/** A world with two party members, an NPC, and an actor whose kind is unstated. */
function party(): State {
  const st = world();
  st.Actors["a1"]!.name = "Asme";
  st.Actors["a1"]!.kind = ActorKind.PARTY_MEMBER;
  st.Actors["a2"] = {
    actorId: "a2", name: "Armak", moduleId: "", attributes: {}, resources: {},
    categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "", kind: ActorKind.PARTY_MEMBER, references: {},
  };
  st.Actors["g1"] = {
    actorId: "g1", name: "Goblin Archer", moduleId: "", attributes: {}, resources: {},
    categories: {}, perValue: {}, controllerId: "p-dm", controllerIds: ["p-dm"], teamId: "", kind: ActorKind.NON_PARTY, references: {},
  };
  return st;
}

/** A WatchableChanged's actors, in the order given. */
function members(...pairs: [string, string][]): { actorId: string; name: string }[] {
  return pairs.map(([actorId, name]) => ({ actorId, name }));
}

const asmeAndArmak = members(["a1", "Asme"], ["a2", "Armak"]);

function shoulders(root: HTMLElement): string[] {
  return Array.from(root.querySelectorAll(".perch .shoulder")).map((n) => n.textContent ?? "");
}

function perched(
  st: State,
  current: string,
  actors: { actorId: string; name: string }[],
  onPerch: (id: string) => void = () => {},
): HTMLElement {
  const root = document.createElement("div");
  renderSpectator(root, st, [], "connected", { perch: { actors, current, onPerch } });
  return root;
}

test("the perch control says what choosing a name from it does", () => {
  // The heading is the only thing on the control that says these names are
  // points of view rather than a party roster.
  expect(perched(party(), "", asmeAndArmak).querySelector(".perch h2")?.textContent).toBe("Whose eyes");
});

// VTT-403
test("the perch lists exactly the party members it is handed", () => {
  // The fold holds Asme, Armak and the Goblin Archer; the set names Armak and
  // a Quill the fold has never heard of. Only the set is offered.
  const root = perched(party(), "", members(["a2", "Armak"], ["x9", "Quill"]));
  expect(shoulders(root)).toEqual(["Armak", "Quill"]);
  expect(Array.from(root.querySelectorAll(".perch .empty")).map((n) => n.textContent)).toEqual([]);
});

// VTT-403, VTT-404
test("a spectator watching nobody is offered every party member the set names, and nobody", () => {
  const root = perched(newState(), "", members(["a1", "Lera"], ["a2", "Bram"]));
  expect(shoulders(root)).toEqual(["Bram", "Lera"]);
  expect(root.querySelector(".perch .unperch")?.textContent).toBe("No shoulder");
});

test("the shoulders are listed by name, not in the order the set gives them", () => {
  // Three members in an order that is neither the answer nor its reverse: two
  // cannot tell a real comparator from one that answers the same for every pair.
  const root = perched(newState(), "", members(["x1", "Cara"], ["x2", "Asme"], ["x3", "Bo"]));
  expect(shoulders(root)).toEqual(["Asme", "Bo", "Cara"]);
});

// VTT-405
test("choosing a shoulder perches on that actor", () => {
  const chosen: string[] = [];
  const root = perched(party(), "", asmeAndArmak, (id) => chosen.push(id));
  const armak = Array.from(root.querySelectorAll(".perch .shoulder"))
    .find((n) => n.textContent === "Armak") as HTMLButtonElement;
  armak.click();
  // The ACTOR ID, not the name and not the index: the wire names actors.
  expect(chosen).toEqual(["a2"]);
});

// VTT-405
test("'no shoulder' SENDS the empty id rather than doing nothing", () => {
  // The empty id is how a spectator stops watching anyone (SPEC-015); a
  // control that skipped it would leave them unable to stop seeing.
  const chosen: string[] = [];
  const root = perched(party(), "a1", asmeAndArmak, (id) => chosen.push(id));
  const off = root.querySelector(".perch .unperch") as HTMLButtonElement | null;
  expect(off).not.toBeNull();
  expect(off!.textContent).toBe("No shoulder");
  off!.click();
  expect(chosen).toEqual([""]);
});

test("the control says whose shoulder the spectator is sitting on", () => {
  const root = perched(party(), "a2", asmeAndArmak);
  expect(root.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: Armak");
  const marked = Array.from(root.querySelectorAll(".perch .shoulder.on")).map((n) => n.textContent);
  expect(marked).toEqual(["Armak"]);
});

test("perched on nobody reads as nobody, not as a blank", () => {
  const root = perched(party(), "", asmeAndArmak);
  expect(root.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: nobody");
  expect(root.querySelector(".perch .unperch")?.className).toContain("on");
  expect(root.querySelectorAll(".perch .shoulder.on")).toHaveLength(0);
});

// VTT-404
test("a party member with no name is still choosable, by id", () => {
  const root = perched(party(), "a2", members(["a1", "Asme"], ["a2", ""]));
  expect(shoulders(root)).toContain("a2");
  expect(root.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: a2");
});

test("two party members sharing a name are ordered by id, whichever of them the set gives first", () => {
  // Both orders of the tied pair: sorting two elements compares the second
  // with the first once, so a comparator that answers "after" for every tie
  // leaves an ascending pair where it sat and looks right on that order alone.
  // The order is read off the marked button, since the two labels are equal.
  const orders: [string, string][][] = [
    [["a-lea", "Asme"], ["b-vex", "Asme"]],
    [["b-vex", "Asme"], ["a-lea", "Asme"]],
  ];
  for (const order of orders) {
    const root = perched(newState(), "a-lea", members(...order));
    expect(shoulders(root)).toEqual(["Asme", "Asme"]);
    expect(Array.from(root.querySelectorAll(".perch .shoulder")).map((n) => n.className))
      .toEqual(["shoulder on", "shoulder"]);
  }
});

test("a shoulder the set does not name reads as its id, not as nobody", () => {
  // Saying "nobody" would tell the watcher their blank board is a choice they
  // made, when it is a shoulder the gateway no longer offers.
  const root = perched(party(), "ghost", asmeAndArmak);
  expect(root.querySelector(".perch .perched-on")?.textContent).toBe("Perched on: ghost");
  expect(root.querySelector(".perch .unperch")?.className).not.toContain("on");
});

test("a table with no party yet says so rather than rendering an empty panel", () => {
  const root = perched(party(), "", []);
  expect(root.querySelector(".perch")).not.toBeNull();
  expect(shoulders(root)).toEqual([]);
  expect(root.querySelector(".perch .empty")?.textContent).toBe("No party members yet.");
});

test("no perch supplied, no control at all", () => {
  // The negative case: a window chooses a shoulder only when app.ts supplies
  // the perch (SPEC-022), so no perch supplied means no control.
  const root = document.createElement("div");
  renderSpectator(root, party(), [], "connected");
  expect(root.querySelector(".perch")).toBeNull();
  expect(root.textContent).not.toContain("Perched on");
});

// --- the pane follows the WINDOW (2026-09-05) --------------------------------
//
// PANE_W = 640 / PANE_H = 480 were constants, and that was the actual gap —
// not cell_px. The architecture already anticipated this: planScene, planGrid
// and planFog all take viewW/viewH as arguments, and only the call site fed
// them literals.
//
// THE CONSTANT REPLACED A REAL DEFECT AND MUST NOT COME BACK (backlog T1/#19):
// the board was gridWidth*CELL px tall — 1408 for a 32x32 scene — so the page
// grew with the map and the controls sat ~1450px down it, below every laptop
// fold. The fix here is the third option neither of the first two took: the
// size follows the CONTAINER, not the scene and not a constant.
//
// DETERMINISM. happy-dom reports clientWidth/clientHeight as 0 for every
// element (measured), so every test in this file — including all the geometry
// assertions above, which derive their expectations through boardCamera —
// keeps seeing the documented fallback and the exact same numbers as before.
// That is not luck: paneSize falls back whenever a measurement is not a usable
// positive size, and the tests below drive both halves of that explicitly.

test("with nothing measurable the pane is the documented fallback, so the board is deterministic", () => {
  // The whole suite's geometry rests on this. If a measurement of 0 were taken
  // literally, fitCamera would divide by zero and every expectation in this
  // file would become NaN.
  expect(paneSize(null)).toEqual({ w: DEFAULT_PANE_W, h: DEFAULT_PANE_H });
  const bare = document.createElement("div");
  expect(paneSize(bare)).toEqual({ w: DEFAULT_PANE_W, h: DEFAULT_PANE_H });
});

test("a measured container is what the pane becomes, in both axes independently", () => {
  // Both axes from ONE measurement, and asserted apart: a paneSize that read
  // clientWidth for both would pass a square fixture and letterbox every real
  // window, which is not a shape any assertion in this file would notice.
  const sized = document.createElement("div");
  Object.defineProperty(sized, "clientWidth", { value: 1000, configurable: true });
  Object.defineProperty(sized, "clientHeight", { value: 300, configurable: true });
  expect(paneSize(sized)).toEqual({ w: 1000, h: 300 });
});

test("a container measurable in only one axis falls back in BOTH, never to a zero", () => {
  // A half-measured element is a laid-out-but-hidden one, and a pane 1000 wide
  // and 0 tall is a division by zero inside fitCamera. All or nothing.
  const halfW = document.createElement("div");
  Object.defineProperty(halfW, "clientWidth", { value: 1000, configurable: true });
  Object.defineProperty(halfW, "clientHeight", { value: 0, configurable: true });
  expect(paneSize(halfW)).toEqual({ w: DEFAULT_PANE_W, h: DEFAULT_PANE_H });

  const halfH = document.createElement("div");
  Object.defineProperty(halfH, "clientWidth", { value: 0, configurable: true });
  Object.defineProperty(halfH, "clientHeight", { value: 300, configurable: true });
  expect(paneSize(halfH)).toEqual({ w: DEFAULT_PANE_W, h: DEFAULT_PANE_H });
});

test("boardCamera fits the scene into whatever viewport it is given, not into a constant", () => {
  // The camera is what makes "always start seeing the whole map" true (spec §7),
  // so a viewport it cannot be told about is a board that fits the wrong box. Two
  // different viewports over one scene must produce two different fits, or the
  // parameter is decoration.
  const wide = boardCamera(6, 4, 1200, 300);
  const small = boardCamera(6, 4, 640, 480);
  expect(wide.scale).not.toBe(small.scale);
  // 6x4 at CELL 44 is 264x176. Into 1200x300 the HEIGHT binds: 300/176.
  expect(wide.scale).toBeCloseTo(300 / 176, 6);
  // And the default arguments are the documented fallback, which is what every
  // other test in this file relies on.
  expect(boardCamera(6, 4)).toEqual(small);
});

test("the canvas backing store follows devicePixelRatio, and the CSS size does not", () => {
  // A canvas sized only in CSS pixels is SOFT on every retina display: the
  // backing store has to be dpr times larger and the context scaled to match, or
  // every line the grid draws is resampled. Neither half alone is correct — a
  // backing store without the scale draws the whole board at a quarter size in
  // the corner — so both are asserted together.
  const original = globalThis.devicePixelRatio;
  Object.defineProperty(globalThis, "devicePixelRatio", { value: 2, configurable: true });
  const scales: number[] = [];
  try {
    const root = document.createElement("div");
    renderSpectator(root, world(), [], "connected", {
      getContext: (c) => {
        const calls: string[] = [];
        const ctx = fakeCtx(calls) as unknown as { scale: (x: number, y: number) => void };
        ctx.scale = (x: number) => scales.push(x);
        void c;
        return ctx as unknown as CanvasRenderingContext2D;
      },
    });
    const canvas = root.querySelector("canvas") as HTMLCanvasElement;
    // The BACKING STORE is in device pixels.
    expect(canvas.width).toBe(DEFAULT_PANE_W * 2);
    expect(canvas.height).toBe(DEFAULT_PANE_H * 2);
    // The CSS size stays in CSS pixels, or the element itself doubles on screen.
    expect(canvas.style.width).toBe(`${DEFAULT_PANE_W}px`);
    expect(canvas.style.height).toBe(`${DEFAULT_PANE_H}px`);
    // And the context is scaled, exactly once, so every planner's CSS-pixel
    // coordinates land where they mean to.
    expect(scales).toEqual([2]);
  } finally {
    Object.defineProperty(globalThis, "devicePixelRatio", { value: original, configurable: true });
  }
});

test("at devicePixelRatio 1 the backing store equals the CSS size", () => {
  // The ordinary display, and the case every other test in this file runs in.
  // Without it, a dpr that was hard-coded to 2 would pass the test above.
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "connected", { getContext: () => null });
  const canvas = root.querySelector("canvas") as HTMLCanvasElement;
  expect(canvas.width).toBe(DEFAULT_PANE_W);
  expect(canvas.height).toBe(DEFAULT_PANE_H);
});

test("the board draws through the size it was measured at, not through the fallback", () => {
  // THE END TO END OF THE WHOLE CHANGE. renderSpectator measures the board of the
  // PREVIOUS frame — which the browser has already re-laid-out by the time a
  // resize repaints — so a second render into the same root uses that size for
  // the camera, the canvas and every planner. Asserted on the canvas, because
  // that is where a wrong pane is visible without a real layout engine.
  const root = document.createElement("div");
  renderSpectator(root, world(), [], "connected", { getContext: () => null });
  const first = root.querySelector(".grid") as HTMLElement;
  Object.defineProperty(first, "clientWidth", { value: 800, configurable: true });
  Object.defineProperty(first, "clientHeight", { value: 200, configurable: true });

  renderSpectator(root, world(), [], "connected", { getContext: () => null });
  const canvas = root.querySelector("canvas") as HTMLCanvasElement;
  expect(canvas.style.width).toBe("800px");
  expect(canvas.style.height).toBe("200px");
});

// --- a player's whisper to the DM -------------------------------------------

/** The panel of a player holding Lera and Bram, acting as Bram, with notify wired. */
function whisperPanel(answer: CommandResult | "held" = ok()) {
  const ui: PlayerUIState = { selectedActorId: "a2", selectedAbilityId: "", doorsArmed: false };
  const sent: ClientCommand[] = [];
  const notices: string[] = [];
  const waiting = held();
  const node = renderPlayerPanel(twoParty(), me, [], ui, async (c) => {
    sent.push(c);
    return answer === "held" ? waiting.send(c) : answer;
  }, () => {}, undefined, (m) => notices.push(m));
  const text = node.querySelector<HTMLInputElement>('[data-field="say-text"]')!;
  const say = (line: string) => {
    text.value = line;
    text.dispatchEvent(new Event("input"));
    node.querySelector<HTMLButtonElement>('[data-action="add-narration"]')!.click();
  };
  return { sent, notices, text, say, ui, release: waiting.release };
}

// VTT-595 VTT-520
test("a player's /dm whispers to the DM from the party member the panel acts as, and keeps the line until accepted", async () => {
  const p = whisperPanel("held");
  p.say("/dm I pocket the ring");
  expect([p.text.value, p.ui.sayText]).toEqual(["/dm I pocket the ring", "/dm I pocket the ring"]);
  p.say("/dm again");
  expect(p.sent.map((c) => [c.command.case, c.command.value])).toEqual([
    ["addWhisper", expect.objectContaining({ text: "I pocket the ring", fromActorId: "a2", toActorIds: [] })],
  ]);
  p.release(ok());
  await settle();
  expect([p.text.value, p.ui.sayText]).toEqual(["", ""]);
});

// VTT-666
test("a blank line or a bare /ooc in the player panel sends nothing and tells nothing", () => {
  const p = whisperPanel();
  for (const line of ["", "   ", "/ooc", "  /ooc  "]) p.say(line);
  expect([p.sent.length, p.notices]).toEqual([0, []]);
});

test("a panel handed no notify raises no error for a /w line or a bare /dm, and sends nothing", () => {
  const ui: PlayerUIState = { selectedActorId: "a2", selectedAbilityId: "", doorsArmed: false };
  const sent: ClientCommand[] = [];
  const node = renderPlayerPanel(twoParty(), me, [], ui, async (c) => {
    sent.push(c);
    return ok();
  }, () => {});
  const text = node.querySelector<HTMLInputElement>('[data-field="say-text"]')!;
  const errors: unknown[] = [];
  const caught = (e: Event) => errors.push((e as ErrorEvent).error);
  window.addEventListener("error", caught);
  try {
    for (const line of ["/w Lera hi", "/dm"]) {
      text.value = line;
      text.dispatchEvent(new Event("input"));
      node.querySelector<HTMLButtonElement>('[data-action="add-narration"]')!.click();
    }
  } finally {
    window.removeEventListener("error", caught);
  }
  expect([sent.length, errors]).toEqual([0, []]);
});

// VTT-596
test("a player's /w line, or a /dm line with nothing after it, sends nothing, tells them why and keeps the line", () => {
  for (const line of ["/w Lera psst", "/W lera psst", "/dm", "/DM   "]) {
    const p = whisperPanel();
    p.say(line);
    expect([line, p.sent.length, p.notices.length, p.text.value]).toEqual([line, 0, 1, line]);
  }
});

// VTT-599 VTT-595 VTT-596
test("a player's /gm and /togm whisper to the DM, and a /whisper line is refused", () => {
  for (const line of ["/gm the ring", "/TOGM the ring"]) {
    const p = whisperPanel();
    p.say(line);
    expect([line, p.sent.map((c) => c.command.case), p.notices.length]).toEqual([line, ["addWhisper"], 0]);
  }
  const w = whisperPanel();
  w.say("/whisper Lera psst");
  expect([w.sent.length, w.notices.length, w.text.value]).toEqual([0, 1, "/whisper Lera psst"]);
});

const NAMED_CONDITIONS = [
  { id: "marked", name: "Marked", description: "" },
  { id: "dazed", name: "Dazed", description: "Slow to act." },
];

// VTT-862
test("a dot is titled by its condition's name and description from the window's list, else by its id", () => {
  expect((render(world(), [], { conditions: NAMED_CONDITIONS }).querySelector(".dot") as HTMLElement).title)
    .toBe("Dazed\nSlow to act.");
  expect((render(world(), [], { conditions: [] }).querySelector(".dot") as HTMLElement).title).toBe("dazed");
});

// VTT-863
test("the Story and the Events panel name a condition gained and lost by the window's list, else by its id", () => {
  const log = [
    env(1, { case: "conditionApplied", value: create(ConditionAppliedSchema, { actorId: "a1", conditionId: "dazed", source: "dm" }) }),
    env(2, { case: "conditionRemoved", value: create(ConditionRemovedSchema, { actorId: "a1", conditionId: "dazed" }) }),
    env(3, { case: "conditionApplied", value: create(ConditionAppliedSchema, { actorId: "a1", conditionId: "prone", source: "dm" }) }),
  ];
  const root = render(world(), log, { ticker: true, conditions: NAMED_CONDITIONS });
  const want = ["Lera gained Dazed", "Lera lost Dazed", "Lera gained prone"];
  expect(Array.from(root.querySelectorAll(".ticker .tick"), (n) => n.textContent)).toEqual([...want].reverse());
  const story = root.querySelector(".feed")?.textContent ?? "";
  for (const line of want) expect(story).toContain(line);
  expect(story).not.toContain("gained dazed");
});

// VTT-1495
test("the Events panel says what a use asked of a resource, what it came to and for which other", () => {
  const props: Property[] = [
    { key: "vigor", type: "resource", name: "Vigor Points", description: "D" },
    { key: "ward", type: "resource", name: "Ward", description: "D" },
  ];
  const line = (value: Partial<{ resource: string; delta: number; newValue: number; changed: number; bufferOf: string; spilledFrom: string }>) =>
    describeEvent(env(1, { case: "resourceChanged", value: create(ResourceChangedSchema, { actorId: "a1", resource: "vigor", ...value }) }),
      namer(world(), [], false, [], props));
  expect(line({ delta: -3, newValue: 4, changed: -3 })).toBe("Lera Vigor Points → 4 (-3)");
  expect(line({ delta: 5, newValue: 7, changed: 2 })).toBe("Lera Vigor Points → 7 (+2 of +5 asked)");
  expect(line({ delta: 0, newValue: 7, changed: 0 })).toBe("Lera Vigor Points → 7 (0)");
  expect(line({ resource: "ward", delta: -9, changed: -4, bufferOf: "vigor" }))
    .toBe("Lera Ward → 0 (-4 of -9 asked, taken for Vigor Points)");
  expect(line({ resource: "ward", delta: -2, newValue: 1, changed: -2, spilledFrom: "vigor" }))
    .toBe("Lera Ward → 1 (-2, spilled from Vigor Points)");
  expect(line({ delta: -3, newValue: 4 })).toBe("Lera Vigor Points → 4");
});

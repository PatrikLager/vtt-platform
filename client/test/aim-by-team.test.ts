import "./support/dom";
import { test, expect, afterEach } from "bun:test";
import { aimableTokens, aimedAt, renderPlayerPanel, sendAimed, type PlayerUIState } from "../src/view/player";
import { mayAim, onOwnTeam } from "../src/player";
import { newState, type Actor, type Reference, type State } from "../src/state";
import type { Ability, Me, PlaceDef, Relation } from "../src/metadata";
import type { ClientCommand } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import { ok } from "./support/answers";

const ability = (id: string, name: string, aimAt?: Relation[]): Ability => ({
  id, name, range: 1, maxTargets: 1, usage: { kind: "atWill" }, ...(aimAt ? { aimAt } : {}),
});
const HARM = ability("harm", "Harm", ["neutral", "enemy"]);
const HELP = ability("help", "Help", ["own_team", "allied"]);
const INWARD = ability("inward", "Inward", ["own_team"]);
const BRAWL = ability("brawl", "Brawl", ["own_team", "allied", "neutral", "enemy"]);
const PLAIN = ability("plain", "Plain");
const LIST = [HARM, HELP, INWARD, BRAWL, PLAIN];

const PLACES: PlaceDef[] = [
  { key: "november", name: "November", description: "", forms: [], abilities: true, copies: false, states: [] },
];
const LAYOUT = { places: PLACES, catalogue: [] };
const HELD: Record<string, Reference> = Object.fromEntries(
  LIST.map((a) => [`n-${a.id}`, { entryId: a.id, place: "november", state: "" }]),
);

const PLAYER: Me = { participantId: "p-1", name: "Pat", role: "player" };
const DM: Me = { participantId: "p-dm", name: "Dee", role: "dm" };
const AGENT: Me = { participantId: "p-agent", name: "Agent", role: "agent" };

const actor = (id: string, name: string, kind: ActorKind, teamId: string, controller = ""): Actor => ({
  actorId: id, name, moduleId: "", attributes: {}, resources: {},
  categories: {}, perValue: {}, controllerId: controller, controllerIds: controller === "" ? [] : [controller], teamId, kind, references: HELD,
});

// Ayla acts from (1,1), every other token within her reach of 1. The window
// holds Bram and the Hound on her team, and holds no team of Cato's, a party
// member, or the Goblin's.
function board(me: Me = PLAYER): State {
  const st = newState();
  st.Scenes["s-1"] = { ID: "s-1", Name: "Hall", GridWidth: 4, GridHeight: 4 };
  for (const a of [
    actor("a-1", "Ayla", ActorKind.PARTY_MEMBER, "crew", me.participantId),
    actor("a-2", "Bram", ActorKind.PARTY_MEMBER, "crew", me.participantId),
    actor("a-3", "Cato", ActorKind.PARTY_MEMBER, "", me.participantId),
    actor("m-1", "Goblin", ActorKind.NON_PARTY, ""),
    actor("n-1", "Hound", ActorKind.NON_PARTY, "crew"),
  ]) st.Actors[a.actorId] = a;
  const at: Record<string, [string, number, number]> = {
    "t-1": ["a-1", 1, 1], "t-2": ["a-2", 0, 1], "t-3": ["a-3", 2, 1], "t-m1": ["m-1", 2, 0], "t-n1": ["n-1", 0, 0],
  };
  for (const [id, [actorId, x, y]] of Object.entries(at)) {
    st.Tokens[id] = { ID: id, SceneID: "s-1", ActorID: actorId, X: x, Y: y };
  }
  return st;
}
const EVERY = ["t-1", "t-2", "t-3", "t-m1", "t-n1"];
const OWN = ["t-1", "t-2", "t-n1"];
const OUTSIDE = ["t-3", "t-m1"];
const WATCHABLE = ["a-1", "a-2", "a-3"];
const watched = (me: Me) => (me.role === "player" ? WATCHABLE : undefined);

const ui = (abilityId: string, actorId = "a-1"): PlayerUIState => ({
  selectedActorId: actorId, selectedAbilityId: abilityId, doorsArmed: false,
});

/** offered answers the tokens the panel draws a target button for, the board marks, and a click aims at. */
function offered(st: State, me: Me, abilityId: string) {
  document.body.innerHTML = "";
  const switcher = me.role === "player"
    ? { actors: WATCHABLE.map((actorId) => ({ actorId, name: st.Actors[actorId]!.name })), onSwitch: () => {} }
    : undefined;
  const el = renderPlayerPanel(st, me, LIST, ui(abilityId), async () => ok(), () => {}, switcher,
    undefined, undefined, LAYOUT);
  const buttons = Array.from(el.querySelectorAll<HTMLButtonElement>("[data-target-token]"))
    .map((b) => b.dataset["targetToken"]!);
  const marks = [...aimableTokens(st, me, ui(abilityId), watched(me), LIST, LAYOUT)].sort();
  const clicks = Object.values(st.Tokens)
    .filter((t) => aimedAt(st, me, ui(abilityId), watched(me), { x: t.X, y: t.Y }, LIST, LAYOUT)?.target.ID === t.ID)
    .map((t) => t.ID).sort();
  return { buttons, marks, clicks };
}
const all = (ids: string[]) => ({ buttons: ids, marks: ids, clicks: ids });

/** asked answers the questions a use of abilityId at tokenId puts, and what it sent, in me's window. */
function asked(st: State, me: Me, abilityId: string, tokenId: string, actorId = "a-1") {
  const u = ui(abilityId, actorId);
  const t = st.Tokens[tokenId]!;
  const aimed = aimedAt(st, me, u, watched(me), { x: t.X, y: t.Y }, LIST, LAYOUT);
  if (!aimed) throw new Error(`no aim at ${tokenId}`);
  const questions: string[] = [];
  const sent: ClientCommand[] = [];
  sendAimed(st, me, u, aimed, (m) => { questions.push(m); return true; }, async (c) => { sent.push(c); return ok(); }, () => {});
  return { questions, sent: sent.length };
}

afterEach(() => {
  document.body.innerHTML = "";
});

// VTT-1309
test("the window holds as of the own team the acting actor, and an actor of the acting actor's named team", () => {
  const st = board();
  const own = (acting: string, target: string) => onOwnTeam(st, acting, target);
  expect([own("a-1", "a-1"), own("a-1", "a-2"), own("a-1", "n-1"), own("a-2", "a-1")]).toEqual([true, true, true, true]);
  expect([own("a-1", "a-3"), own("a-1", "m-1"), own("a-3", "a-1")]).toEqual([false, false, false]);
  expect([own("a-3", "a-3"), own("a-3", "m-1")]).toEqual([true, false]);
  expect([own("a-1", "nobody"), own("nobody", "a-1"), own("nobody", "nobody")]).toEqual([false, false, true]);
});

// VTT-1309
test("a use at the own team needs own_team, a use outside it any other relation, and an ability with no list passes both", () => {
  const cases: [Relation[] | undefined, boolean, boolean][] = [
    [undefined, true, true],
    [["own_team"], true, false],
    [["own_team", "allied"], true, true],
    [["allied"], false, true],
    [["neutral"], false, true],
    [["enemy"], false, true],
    [["own_team", "allied", "neutral", "enemy"], true, true],
  ];
  for (const [aimAt, own, outside] of cases) {
    expect([aimAt, mayAim(aimAt, true), mayAim(aimAt, false)]).toEqual([aimAt, own, outside]);
  }
});

// VTT-1309 VTT-1473 VTT-1314
test("a player is offered, by button, by mark and by click alike, only the tokens the check by own team would pass", () => {
  const st = board();
  expect(offered(st, PLAYER, "harm")).toEqual(all(OUTSIDE));
  expect(offered(st, PLAYER, "inward")).toEqual(all(OWN));
  expect(offered(st, PLAYER, "help")).toEqual(all(EVERY));
  expect(offered(st, PLAYER, "brawl")).toEqual(all(EVERY));
  expect(offered(st, PLAYER, "plain")).toEqual(all(EVERY));
});

// VTT-1309
test("a player whose armed ability passes no token in reach is drawn the heading and no target button", () => {
  const st = board();
  for (const id of OUTSIDE) delete st.Tokens[id];
  expect(offered(st, PLAYER, "harm")).toEqual(all([]));
  const el = renderPlayerPanel(st, PLAYER, LIST, ui("harm"), async () => ok(), () => {}, undefined, undefined, undefined, LAYOUT);
  expect(Array.from(el.querySelectorAll("h3")).map((h) => h.textContent)).toContain("Targets (range 1)");
});

// VTT-1309
test("a DM's and an agent's window offers every token in reach whatever the armed ability's list", () => {
  for (const me of [DM, AGENT]) {
    const st = board(me);
    for (const a of LIST) expect([me.role, a.id, offered(st, me, a.id)]).toEqual([me.role, a.id, all(EVERY)]);
  }
});

// VTT-1310
test("a player is asked before a use at another actor of the own team, party member or not, with an ability that may be aimed at an enemy", () => {
  const st = board();
  expect(asked(st, PLAYER, "brawl", "t-2")).toEqual({ questions: ["Use Brawl on Bram?"], sent: 1 });
  expect(asked(st, PLAYER, "brawl", "t-n1")).toEqual({ questions: ["Use Brawl on a creature?"], sent: 1 });
  expect(asked(st, PLAYER, "brawl", "t-1", "a-2")).toEqual({ questions: ["Use Brawl on Ayla?"], sent: 1 });
});

// VTT-1311
test("a player is asked nothing about the acting actor, an actor outside the own team, or an ability that lacks enemy or has no list", () => {
  const st = board();
  const none = { questions: [], sent: 1 };
  expect(asked(st, PLAYER, "brawl", "t-1")).toEqual(none);
  expect(asked(st, PLAYER, "brawl", "t-3")).toEqual(none);
  expect(asked(st, PLAYER, "brawl", "t-m1")).toEqual(none);
  expect(asked(st, PLAYER, "harm", "t-3")).toEqual(none);
  for (const id of ["help", "inward", "plain"]) {
    expect([id, asked(st, PLAYER, id, "t-2")]).toEqual([id, none]);
    expect([id, asked(st, PLAYER, id, "t-n1")]).toEqual([id, none]);
  }
  expect(asked(st, PLAYER, "brawl", "t-1", "a-3")).toEqual(none);
  expect(asked(st, PLAYER, "brawl", "t-m1", "a-3")).toEqual(none);
  for (const me of [DM, AGENT]) {
    const st = board(me);
    expect([me.role, asked(st, me, "brawl", "t-2")]).toEqual([me.role, none]);
    expect([me.role, asked(st, me, "brawl", "t-n1")]).toEqual([me.role, none]);
  }
});

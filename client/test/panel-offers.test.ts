import "./support/dom";
import { test, expect, afterEach } from "bun:test";
import { moveCommandFor, renderPlayerPanel, type PlayerUIState } from "../src/view/player";
import { offersFor } from "../src/player";
import { newState, type Actor, type State } from "../src/state";
import type { Ability, Me } from "../src/metadata";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import { ok } from "./support/answers";
import { NOVEMBER, abilityRefs } from "./support/held";

const FISTS: Ability = { id: "fists", name: "Fists", range: 1, maxTargets: 1, usage: { kind: "atWill" } };
const SPLASH: Ability = { id: "splash-of-water", name: "Splash of Water", range: 1, maxTargets: 1, usage: { kind: "atWill" } };
const SOBER: Ability = { id: "sober-up", name: "Sober Up", range: 0, maxTargets: 1, usage: { kind: "atWill" } };
const LIST = [FISTS, SOBER, SPLASH];

// Its abilityIds name what it does not hold, so an offer read from them is wrong.
function sheet(controller: string, holds: string[]): Actor {
  return {
    actorId: "act-mara", name: "Mara", moduleId: "", attributes: {}, resources: {},
    controllerId: controller, controllerIds: [controller], kind: ActorKind.PARTY_MEMBER,
    abilityIds: LIST.map((a) => a.id).filter((id) => !holds.includes(id)), references: abilityRefs(...holds),
  };
}

const LAYOUT = { places: [NOVEMBER] };

function table(a: Actor): State {
  const st = newState();
  st.Scenes["cellar"] = { ID: "cellar", Name: "Cellar", GridWidth: 6, GridHeight: 6 };
  st.Actors[a.actorId] = a;
  st.Tokens["tok-mara"] = { ID: "tok-mara", SceneID: "cellar", ActorID: a.actorId, X: 1, Y: 1 };
  return st;
}

function chips(el: HTMLElement): string[] {
  return Array.from(el.querySelectorAll("button")).map((b) => (b.textContent ?? "").trim());
}

afterEach(() => { document.body.innerHTML = ""; });

// VTT-1120
test("an actor is offered the window's abilities its sheet holds by reference, in the list's order", () => {
  const a = sheet("p-mara", ["splash-of-water", "fists", "kick"]);
  expect(offersFor(LIST, a, LAYOUT.places, undefined).map((x) => x.ability.id)).toEqual(["fists", "splash-of-water"]);
  expect(offersFor(LIST, sheet("p-mara", []), LAYOUT.places, undefined)).toEqual([]);
});

// VTT-1120
test("the panel offers only what the actor's sheet holds by reference, in a player's, a DM's and an agent's window", () => {
  const roles: Me[] = [
    { participantId: "p-mara", name: "Patrik", role: "player" },
    { participantId: "p-dm", name: "Dee", role: "dm" },
    { participantId: "p-agent", name: "Agent", role: "agent" },
  ];
  for (const me of roles) {
    const ui: PlayerUIState = { selectedActorId: "act-mara", selectedAbilityId: "", doorsArmed: false };
    const el = renderPlayerPanel(table(sheet(me.participantId, ["splash-of-water"])), me, LIST, ui, async () => ok(), () => {},
      undefined, undefined, undefined, LAYOUT);
    const t = chips(el);
    expect(t.filter((x) => x === "Splash of Water").length).toBe(1);
    expect(t.some((x) => x === "Fists" || x === "Sober Up")).toBe(false);
  }
});

// VTT-1120 VTT-1162
test("a selection the sheet does not hold arms nothing", () => {
  const ui: PlayerUIState = { selectedActorId: "act-mara", selectedAbilityId: "fists", doorsArmed: false };
  const me: Me = { participantId: "p-mara", name: "Patrik", role: "player" };
  const st = table(sheet("p-mara", ["splash-of-water"]));
  expect(moveCommandFor(st, me, ui, { x: 3, y: 3 }, LIST, LAYOUT)?.command.case).toBe("moveToken");
  const el = renderPlayerPanel(st, me, LIST, ui, async () => ok(), () => {},
    undefined, undefined, undefined, LAYOUT);
  expect(el.querySelector('[data-action="use-ability"]')).toBeNull();
  expect(Array.from(el.querySelectorAll("h3")).some((h) => (h.textContent ?? "").startsWith("Targets"))).toBe(false);
});

// VTT-1120
test("an actor whose sheet holds none is offered no ability and no Abilities heading", () => {
  const ui: PlayerUIState = { selectedActorId: "act-mara", selectedAbilityId: "", doorsArmed: false };
  const me: Me = { participantId: "p-mara", name: "Patrik", role: "player" };
  const el = renderPlayerPanel(table(sheet("p-mara", [])), me, LIST, ui, async () => ok(), () => {},
    undefined, undefined, undefined, LAYOUT);
  expect(Array.from(el.querySelectorAll("h3")).some((h) => h.textContent === "Abilities")).toBe(false);
});

// Keep a board click with nothing selected a move, even for a sheet holding "".
test("a board click with nothing selected moves, whatever the sheet holds", () => {
  const me: Me = { participantId: "p-mara", name: "Patrik", role: "player" };
  const ui: PlayerUIState = { selectedActorId: "act-mara", selectedAbilityId: "", doorsArmed: false };
  const unnamed: Ability = { ...FISTS, id: "" };
  expect(moveCommandFor(table(sheet("p-mara", [""])), me, ui, { x: 3, y: 3 }, [unnamed], LAYOUT)?.command.case)
    .toBe("moveToken");
});

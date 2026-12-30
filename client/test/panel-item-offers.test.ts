import "./support/dom";
import { test, expect, afterEach } from "bun:test";
import { toJson } from "@bufbuild/protobuf";
import { moveCommandFor, playerClickFor, renderPlayerPanel, type PlayerUIState } from "../src/view/player";
import * as player from "../src/player";
import { armedOffer, sheetFor } from "../src/player";
import { useAbility } from "../src/commands";
import { newState, type Actor, type Reference, type State } from "../src/state";
import type { Ability, CatalogueEntry, Me, PlaceDef, SheetPage } from "../src/metadata";
import { ClientCommandSchema, type ClientCommand, type UseAbility } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import { ok } from "./support/answers";

const GOLF: Ability = {
  id: "golf", name: "Golf", range: 1, maxTargets: 1, usage: { kind: "atWill" }, item: { place: "mike", form: "zulu" },
};
const HOTEL: Ability = { id: "hotel", name: "Hotel", range: 1, maxTargets: 1, usage: { kind: "atWill" } };
const JULIET: Ability = {
  id: "juliet", name: "Juliet", rangeFrom: "romeo", maxTargets: 1, usage: { kind: "atWill" },
  item: { place: "mike", form: "zulu" },
};
const INDIA: Ability = {
  id: "india", name: "India", range: 1, maxTargets: 1, usage: { kind: "resource", resource: "tango", cost: 1 },
  item: { place: "kilo", form: "yankee" },
};
// Out of id order, so the list's order is not the ids'.
const LIST = [JULIET, HOTEL, GOLF, INDIA];

const CATALOGUE: CatalogueEntry[] = [
  { id: "echo", name: "Echo", description: "", categories: {}, perValue: {}, form: "zulu", values: { quebec: 2, romeo: 6 } },
  { id: "foxtrot", name: "Foxtrot", description: "", categories: {}, perValue: {}, form: "zulu", values: { quebec: 2, romeo: 8 } },
  { id: "delta", name: "Delta", description: "", categories: {}, perValue: {}, form: "yankee", values: { quebec: 1, romeo: 4 } },
];

const PLACES: PlaceDef[] = [
  { key: "mike", name: "Mike", description: "", forms: ["zulu", "yankee"], abilities: false, copies: true, states: [] },
  { key: "november", name: "November", description: "", forms: [], abilities: true, copies: false, states: [] },
  { key: "kilo", name: "Kilo", description: "", forms: ["yankee"], abilities: false, copies: false, states: ["lima"] },
];

// Written so insertion, locale and code unit order of the mike ids all differ.
const HELD: Record<string, Reference> = {
  "w-mid": { entryId: "foxtrot", place: "mike", state: "" },
  "n-juliet": { entryId: "juliet", place: "november", state: "" },
  "W-up": { entryId: "echo", place: "mike", state: "" },
  "w-alpha": { entryId: "delta", place: "mike", state: "" },
  "n-hotel": { entryId: "hotel", place: "november", state: "" },
  "n-golf": { entryId: "golf", place: "november", state: "" },
  "k-delta": { entryId: "delta", place: "kilo", state: "" },
};

const PLAYER: Me = { participantId: "p-1", name: "Pat", role: "player" };
const DM: Me = { participantId: "p-dm", name: "Dee", role: "dm" };
const AGENT: Me = { participantId: "p-agent", name: "Agent", role: "agent" };

function sheet(references: Record<string, Reference> = HELD, controller = PLAYER.participantId, id = "a-1"): Actor {
  return {
    actorId: id, name: "Ayla", moduleId: "", attributes: {}, resources: { tango: { current: 2, max: 2 } },
    categories: {}, perValue: {}, controllerId: controller, controllerIds: [controller], teamId: "", kind: ActorKind.PARTY_MEMBER,
    references,
  };
}

const without = (...ids: string[]) =>
  Object.fromEntries(Object.entries(HELD).filter(([id]) => !ids.includes(id)));

function table(actors: Actor[], xs: number[] = []): State {
  const st = newState();
  st.Scenes["s-1"] = { ID: "s-1", Name: "Hall", GridWidth: 12, GridHeight: 3 };
  for (const a of actors) st.Actors[a.actorId] = a;
  st.Tokens["t-1"] = { ID: "t-1", SceneID: "s-1", ActorID: actors[0]!.actorId, X: 0, Y: 0 };
  for (const x of xs) {
    st.Actors[`m-${x}`] = { ...sheet({}, "", `m-${x}`), name: `Mob ${x}`, controllerIds: [], kind: ActorKind.NON_PARTY };
    st.Tokens[`t-m${x}`] = { ID: `t-m${x}`, SceneID: "s-1", ActorID: `m-${x}`, X: x, Y: 0, Name: `Mob ${x}` };
  }
  return st;
}

const ui = (abilityId = "", referenceId?: string, actorId = "a-1"): PlayerUIState => ({
  selectedActorId: actorId, selectedAbilityId: abilityId, doorsArmed: false,
  ...(referenceId === undefined ? {} : { selectedReferenceId: referenceId }),
});

interface Drawn { el: HTMLElement; sent: ClientCommand[] }

function draw(st: State, me: Me, u: PlayerUIState, layout: { sheet?: SheetPage[]; catalogue?: CatalogueEntry[] } = {},
  abilities: Ability[] = LIST): Drawn {
  const sent: ClientCommand[] = [];
  const el = renderPlayerPanel(st, me, abilities, u, async (c) => { sent.push(c); return ok(); }, () => {}, undefined,
    undefined, undefined, { places: PLACES, catalogue: CATALOGUE, ...layout });
  document.body.appendChild(el);
  return { el, sent };
}

const offerButtons = (el: HTMLElement) => Array.from(el.querySelectorAll<HTMLButtonElement>(".sheet button"));
const labels = (el: HTMLElement) => offerButtons(el).map((b) => b.textContent ?? "");
const press = (el: HTMLElement, label: string) => offerButtons(el).find((b) => b.textContent === label)!.click();
const targets = (el: HTMLElement) =>
  Array.from(el.querySelectorAll<HTMLButtonElement>('[data-action="use-ability"]')).map((b) => b.textContent ?? "");
const heading = (el: HTMLElement) =>
  Array.from(el.querySelectorAll("h3")).map((h) => h.textContent ?? "").find((t) => t.startsWith("Targets"));

function onlyUse(sent: ClientCommand[]): UseAbility {
  expect(sent.map((c) => c.command.case)).toEqual(["useAbility"]);
  const c = sent[0]!.command;
  if (c.case !== "useAbility") throw new Error(`sent ${String(c.case)}`);
  return c.value;
}

const EVERY_OFFER = ["Juliet — Echo", "Juliet — Foxtrot", "Hotel", "Golf — Echo", "Golf — Foxtrot"];

afterEach(() => { document.body.innerHTML = ""; });

// VTT-1120 VTT-1121
test("an ability held by reference is offered once, or once per reference to an entry of its item's form", () => {
  const offers = player.offersFor(LIST, sheet(), PLACES, CATALOGUE);
  expect(offers.map((o) => [o.ability.id, o.referenceId])).toEqual([
    ["juliet", "W-up"], ["juliet", "w-mid"], ["hotel", ""], ["golf", "W-up"], ["golf", "w-mid"],
  ]);
  expect(offers.map((o) => o.entry?.id)).toEqual(["echo", "foxtrot", undefined, "echo", "foxtrot"]);
});

// VTT-1120
test("an ability held only in a place not holding abilities is not offered", () => {
  const elsewhere: Record<string, Reference> = {
    ...without("n-hotel"),
    "m-hotel": { entryId: "hotel", place: "mike", state: "" },
    "o-hotel": { entryId: "hotel", place: "oscar", state: "" },
  };
  const ids = (refs: Record<string, Reference>, places: PlaceDef[] | undefined) =>
    player.offersFor(LIST, sheet(refs), places, CATALOGUE).map((o) => o.ability.id);
  expect(ids(elsewhere, PLACES)).toEqual(["juliet", "juliet", "golf", "golf"]);
  expect(ids(HELD, undefined)).toEqual([]);
  expect(ids(HELD, PLACES.map((p) => ({ ...p, abilities: false })))).toEqual([]);
});

// VTT-1120
test("a reference to another form, to no catalogue entry, or in another place carries no item offer", () => {
  const odd: Record<string, Reference> = {
    "n-golf": HELD["n-golf"]!,
    "w-alpha": HELD["w-alpha"]!,
    "w-gone": { entryId: "sierra", place: "mike", state: "" },
    "k-echo": { entryId: "echo", place: "kilo", state: "" },
  };
  expect(player.offersFor(LIST, sheet(odd), PLACES, CATALOGUE)).toEqual([]);
  expect(player.offersFor(LIST, sheet(HELD), PLACES, undefined).map((o) => o.ability.id)).toEqual(["hotel"]);
  const both = { ...odd, "W-up": HELD["W-up"]! };
  expect(player.offersFor(LIST, sheet(both), PLACES, CATALOGUE).map((o) => o.referenceId)).toEqual(["W-up"]);
});

// VTT-1120 VTT-1121 VTT-1122
test("the panel draws each offer once, in the list's order then by reference id, in every acting window", () => {
  for (const me of [PLAYER, DM, AGENT]) {
    document.body.innerHTML = "";
    const { el } = draw(table([sheet(HELD, me.participantId)]), me, ui());
    expect(labels(el)).toEqual(EVERY_OFFER);
  }
});

// VTT-1120
test("an actor holding no ability by reference is drawn no ability's button", () => {
  const { el } = draw(table([sheet(without("n-juliet", "n-hotel", "n-golf"))]), PLAYER, ui());
  expect(labels(el)).toEqual([]);
  expect(Array.from(el.querySelectorAll(".sheet h3")).some((h) => h.textContent === "Abilities")).toBe(false);
});

const SHEET: SheetPage[] = [
  { name: "One", sections: [
    { name: "Tango", kind: "abilities", abilities: [{ kind: "resource", resource: "tango" }] },
    { name: "Free", kind: "abilities", abilities: [{ kind: "atWill" }] },
  ] },
  { name: "Two", sections: [
    { name: "Both", kind: "abilities", abilities: [{ kind: "resource", resource: "tango" }, { kind: "atWill" }] },
  ] },
];

// VTT-1121
test("with a sheet declared, each offer stands in the section naming its usage, by list then reference id", () => {
  const refs = { ...HELD, "n-india": { entryId: "india", place: "november", state: "" } };
  const pages = sheetFor(sheet(refs), [], LIST, undefined, undefined, SHEET, CATALOGUE, PLACES);
  const drawn = pages.map((p) => p.sections.map((s) =>
    [s.name, s.kind === "abilities" ? s.offers.map((o) => `${o.ability.id}/${o.referenceId}`) : []]));
  expect(drawn).toEqual([
    [["Tango", ["india/k-delta"]], ["Free", ["juliet/W-up", "juliet/w-mid", "hotel/", "golf/W-up", "golf/w-mid"]]],
    [["Both", ["juliet/W-up", "juliet/w-mid", "hotel/", "golf/W-up", "golf/w-mid", "india/k-delta"]]],
  ]);
  const { el } = draw(table([sheet(refs)]), PLAYER, ui(), { sheet: SHEET });
  expect(labels(el)).toEqual(["India — Delta", ...EVERY_OFFER]);
});

// VTT-1122
test("a button reads its ability's name, else id, and through a reference an em dash and its entry's name, else id", () => {
  const nameless = [{ ...GOLF, name: "" }, { ...HOTEL, name: "" }];
  const catalogue = [{ ...CATALOGUE[0]!, name: "" }, CATALOGUE[1]!];
  const { el } = draw(table([sheet()]), PLAYER, ui(), { catalogue }, nameless);
  expect(labels(el)).toEqual(["golf — echo", "golf — Foxtrot", "hotel"]);
});

// VTT-1218
test("with no sheet declared, no section is drawn for a place the window knows to hold abilities", () => {
  const refs = { ...HELD, "o-hotel": { entryId: "hotel", place: "oscar", state: "" } };
  const names = (places: PlaceDef[] | undefined, sheetPages: SheetPage[] | undefined) =>
    sheetFor(sheet(refs), [], LIST, undefined, undefined, sheetPages, CATALOGUE, places)[0]!.sections.map((s) => s.name);
  for (const declared of [undefined, []]) {
    expect(names(PLACES, declared)).toEqual(["Values", "Abilities", "Mike", "Kilo", "oscar"]);
    expect(names(undefined, declared)).toEqual(["Values", "kilo", "mike", "november", "oscar"]);
  }
  const { el } = draw(table([sheet(refs)]), PLAYER, ui());
  expect(Array.from(el.querySelectorAll(".sheet h3")).map((h) => h.textContent))
    .toEqual(["Values", "Abilities", "Mike", "Kilo", "oscar"]);
});

// VTT-1312
test("a press arms its ability and reference, a second press disarms, another reference's press arms that pair", () => {
  const u = ui();
  const st = table([sheet()]);
  press(draw(st, PLAYER, u).el, "Golf — Foxtrot");
  expect([u.selectedAbilityId, u.selectedReferenceId]).toEqual(["golf", "w-mid"]);
  let el = draw(st, PLAYER, u).el;
  const selected = () => offerButtons(el).filter((b) => b.className.includes("sel")).map((b) => b.textContent);
  expect(selected()).toEqual(["Golf — Foxtrot"]);
  press(el, "Golf — Echo");
  expect([u.selectedAbilityId, u.selectedReferenceId]).toEqual(["golf", "W-up"]);
  el = draw(st, PLAYER, u).el;
  expect(selected()).toEqual(["Golf — Echo"]);
  press(el, "Golf — Echo");
  expect(u.selectedAbilityId).toBe("");
  el = draw(st, PLAYER, u).el;
  expect(selected()).toEqual([]);
  expect(heading(el)).toBeUndefined();
  press(el, "Hotel");
  expect([u.selectedAbilityId, u.selectedReferenceId]).toEqual(["hotel", ""]);
});

// VTT-1312
test("a target's press sends the armed ability through its reference, and disarms", () => {
  const u = ui("golf", "w-mid");
  const { el, sent } = draw(table([sheet()], [1]), PLAYER, u);
  Array.from(el.querySelectorAll<HTMLButtonElement>('[data-action="use-ability"]')).find((b) => b.textContent === "Mob 1")!
    .click();
  const use = onlyUse(sent);
  expect([use.actorId, use.abilityId, use.referenceId, use.targetIds]).toEqual(["a-1", "golf", "w-mid", ["m-1"]]);
  expect(u.selectedAbilityId).toBe("");
  expect(heading(draw(table([sheet()], [1]), PLAYER, u).el)).toBeUndefined();
});

// The chips list controlledActors only where app.ts hands no switcher.
// VTT-1312
test("with no actor selected, a DM's and an agent's first chip's actor uses the armed pair", () => {
  for (const me of [DM, AGENT]) {
    document.body.innerHTML = "";
    const st = table([sheet(HELD, me.participantId, "a-2")], [1]);
    st.Actors["a-1"] = sheet(HELD, me.participantId, "a-1");
    st.Tokens["t-0"] = { ID: "t-0", SceneID: "s-1", ActorID: "a-1", X: 1, Y: 1 };
    const { el, sent } = draw(st, me, ui("juliet", "W-up", ""));
    Array.from(el.querySelectorAll<HTMLButtonElement>('[data-action="use-ability"]')).find((b) => b.textContent === "Mob 1")!
      .click();
    const use = onlyUse(sent);
    expect([me.role, use.actorId, use.abilityId, use.referenceId]).toEqual([me.role, "a-1", "juliet", "W-up"]);
  }
});

// VTT-1312
test("an ability naming no item is sent with no reference", () => {
  const { el, sent } = draw(table([sheet()], [1]), PLAYER, ui("hotel"));
  Array.from(el.querySelectorAll<HTMLButtonElement>('[data-action="use-ability"]')).find((b) => b.textContent === "Mob 1")!
    .click();
  expect(onlyUse(sent).referenceId).toBe("");
  const wire = toJson(ClientCommandSchema, sent[0]!) as { useAbility: Record<string, unknown> };
  expect(Object.keys(wire.useAbility).sort()).toEqual(["abilityId", "actorId", "targetIds"]);
  const through = toJson(ClientCommandSchema, useAbility("a-1", "golf", ["m-1"], "w-mid")) as typeof wire;
  expect(through.useAbility["referenceId"]).toBe("w-mid");
});

// VTT-1162
test("a pair the sheet does not hold arms nothing: no target is drawn and a board click moves", () => {
  const me = PLAYER;
  const layout = { places: PLACES, catalogue: CATALOGUE };
  const held = table([sheet()]);
  expect(moveCommandFor(held, me, ui("golf", "w-mid"), { x: 3, y: 1 }, LIST, layout)).toBeNull();
  expect(playerClickFor(held, me, ui("golf", "w-mid"), ["a-1"], { x: 3, y: 1 }, LIST, layout)).toBeNull();
  for (const [st, u] of [
    [table([sheet(without("w-mid"))]), ui("golf", "w-mid")],
    [table([sheet(without("n-golf"))]), ui("golf", "w-mid")],
    [held, ui("golf", "w-alpha")],
    [held, ui("golf")],
    [held, ui("india", "k-delta")],
  ] as const) {
    expect(moveCommandFor(st, me, u, { x: 3, y: 1 }, LIST, layout)?.command.case).toBe("moveToken");
    expect(playerClickFor(st, me, u, ["a-1"], { x: 3, y: 1 }, LIST, layout)?.command.case).toBe("moveToken");
    document.body.innerHTML = "";
    expect(heading(draw(st, me, u).el)).toBeUndefined();
  }
});

// VTT-1313
test("an ability reaching from its item aims as far as the armed reference's entry holds", () => {
  const st = table([sheet()], [1, 6, 7, 8, 9]);
  const through = (referenceId: string) => {
    document.body.innerHTML = "";
    const { el } = draw(st, PLAYER, ui("juliet", referenceId));
    return [heading(el), targets(el)];
  };
  expect(through("W-up")).toEqual(["Targets (range 6)", ["Ayla", "Mob 1", "Mob 6"]]);
  expect(through("w-mid")).toEqual(["Targets (range 8)", ["Ayla", "Mob 1", "Mob 6", "Mob 7", "Mob 8"]]);
  document.body.innerHTML = "";
  const own = draw(st, PLAYER, ui("golf", "w-mid")).el;
  expect([heading(own), targets(own)]).toEqual(["Targets (range 1)", ["Ayla", "Mob 1"]]);
});

// VTT-1313
test("an ability whose reach its entry does not hold is offered and armed with no target", () => {
  const prototyped: Ability = { ...JULIET, rangeFrom: "constructor" };
  for (const [abilities, catalogue] of [
    [LIST, [{ ...CATALOGUE[0]!, values: { quebec: 2 } }, CATALOGUE[1]!]],
    [[prototyped, HOTEL, GOLF], CATALOGUE],
  ] as const) {
    document.body.innerHTML = "";
    const { el } = draw(table([sheet()], [1]), PLAYER, ui("juliet", "W-up"), { catalogue: [...catalogue] }, [...abilities]);
    expect(offerButtons(el).find((b) => b.textContent === "Juliet — Echo")?.className).toBe("chip sel");
    expect(heading(el)).toBeUndefined();
    expect(targets(el)).toEqual([]);
  }
  const offer = player.offersFor([prototyped], sheet(), PLACES, CATALOGUE)[0]!;
  expect(player.reachOf(offer)).toBeUndefined();
  expect(player.reachOf({ ...offer, ability: JULIET })).toBe(6);
  expect(player.reachOf({ ability: JULIET, referenceId: "" })).toBeUndefined();
  expect(player.reachOf({ ability: HOTEL, referenceId: "" })).toBe(1);
});

// VTT-1312 VTT-1162
test("armedOffer answers the offer whose ability and reference the selection names, and none else", () => {
  const offers = player.offersFor(LIST, sheet(), PLACES, CATALOGUE);
  const pair = (selectedAbilityId: string, selectedReferenceId?: string) => {
    const o = armedOffer(offers, selectedReferenceId === undefined ? { selectedAbilityId } : { selectedAbilityId, selectedReferenceId });
    return o === undefined ? undefined : `${o.ability.id}/${o.referenceId}`;
  };
  expect(pair("golf", "w-mid")).toBe("golf/w-mid");
  expect(pair("golf", "W-up")).toBe("golf/W-up");
  expect(pair("juliet", "w-mid")).toBe("juliet/w-mid");
  expect(pair("hotel")).toBe("hotel/");
  expect(pair("hotel", "")).toBe("hotel/");
  for (const [id, ref] of [["golf", undefined], ["golf", ""], ["golf", "w-alpha"], ["hotel", "w-mid"], ["india", "k-delta"],
    ["", undefined], ["", ""]] as const) {
    expect([id, ref, pair(id, ref)]).toEqual([id, ref, undefined]);
  }
  expect(armedOffer([], { selectedAbilityId: "hotel" })).toBeUndefined();
});

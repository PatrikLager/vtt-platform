import "./support/dom";
import { beforeEach, expect, test } from "bun:test";
import { create, fromJson, toJson } from "@bufbuild/protobuf";
import { ClientCommandSchema, type ClientCommand, type CommandResult } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind, EnvelopeSchema, Question_Kind, UseAskedSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold } from "../src/fold";
import type { Ability, CatalogueEntry, FormDef, Me, PlaceDef, SheetPage } from "../src/metadata";
import { affordable, sheetFor } from "../src/player";
import { newState, type Reference, type State } from "../src/state";
import { renderDMConsole } from "../src/view/dm";
import { renderPlayerPanel } from "../src/view/player";
import { renderQuestion, type Asking } from "../src/view/question";
import { renderSpectator } from "../src/view/spectator";
import { ok, refused, settle } from "./support/answers";

const entry = (id: string, name: string, form: string): CatalogueEntry =>
  ({ id, name, description: "", form, values: {}, categories: {}, perValue: {} });
const CATALOGUE = [entry("echo", "Echo Flask", "zulu"), entry("delta", "Delta Mail", "yankee"), entry("xray", "Xray Flask", "whiskey")];
const FORMS: FormDef[] = [
  { key: "zulu", name: "Zulu", description: "", properties: [], tally: { name: "Drops", description: "" } },
  { key: "yankee", name: "Yankee", description: "", properties: [] },
];
const PLACES: PlaceDef[] = [
  { key: "mike", name: "Mike Rack", description: "", forms: ["zulu", "yankee"], abilities: false, copies: true, states: [], othersMayChoose: true },
  { key: "kilo", name: "Kilo Hook", description: "", forms: ["zulu"], abilities: false, copies: true, states: [], othersMayChoose: false },
  { key: "november", name: "November", description: "", forms: [], abilities: true, copies: false, states: [] },
];
const DRINK: Ability = {
  id: "drink", name: "Drink", maxTargets: 1, range: 1, usage: { kind: "tally", cost: 2 }, item: { place: "mike", form: "zulu" },
};
const SNIFF: Ability = { ...DRINK, id: "sniff", name: "Sniff", usage: { kind: "atWill" } };
const PAY: Ability = { ...DRINK, id: "pay", name: "Pay", usage: { kind: "resource", resource: "tango", cost: 1 } };
const HELD: Record<string, Reference> = {
  full: { entryId: "echo", place: "mike", state: "", tally: 2 },
  low: { entryId: "echo", place: "mike", state: "", tally: 1 },
  mail: { entryId: "delta", place: "mike", state: "" },
  n1: { entryId: "drink", place: "november", state: "" },
};
const PLAYER: Me = { participantId: "p-1", name: "Pat", role: "player" };
const DM: Me = { participantId: "p-dm", name: "Dee", role: "dm" };

function table(references: Record<string, Reference>, id = "a-1"): State {
  const st = newState();
  st.Scenes["s-1"] = { ID: "s-1", Name: "Hall", GridWidth: 4, GridHeight: 4 };
  for (const [actorId, refs] of [[id, references], ["a-2", HELD]] as const) {
    st.Actors[actorId] = {
      actorId, name: actorId === id ? "Ayla" : "Bram", moduleId: "", attributes: {}, resources: { tango: { current: 1, max: 3 } },
      categories: {}, perValue: {}, controllerId: "p-1", controllerIds: ["p-1"], teamId: "", kind: ActorKind.PARTY_MEMBER,
      references: refs,
    };
  }
  st.Tokens["t-1"] = { ID: "t-1", SceneID: "s-1", ActorID: id, X: 0, Y: 0 };
  return st;
}

let sent: Record<string, unknown>[] = [];
let told: string[] = [];
let answer: CommandResult = ok();
const send = async (c: ClientCommand) => {
  const { requestId: _, ...rest } = toJson(ClientCommandSchema, c) as Record<string, unknown>;
  sent.push(rest);
  return answer;
};
beforeEach(() => {
  sent = [];
  told = [];
  answer = ok();
  document.body.innerHTML = "";
});

// VTT-1509
test("the sheet shows an item's tally under its form's name, 0 among them, and nothing for an item that keeps none", () => {
  const refs = { ...HELD, low: { ...HELD["low"]!, tally: 0, state: "lit" } };
  const sheet: SheetPage[] = [{ name: "Front", sections: [{ name: "Gear", kind: "places", places: ["mike", "kilo"] }] }];
  const drawn = (layout: object) => {
    const el = renderPlayerPanel(table(refs), PLAYER, [], { selectedActorId: "a-1", selectedAbilityId: "", doorsArmed: false },
      send, () => {}, undefined, undefined, undefined, { places: PLACES, catalogue: CATALOGUE, ...layout });
    return Array.from(el.querySelectorAll(".reference"), (n) => n.textContent);
  };
  expect(drawn({ sheet, forms: FORMS }))
    .toEqual(["Echo Flask (Mike Rack, Drops 2)", "Echo Flask (Mike Rack, lit, Drops 0)", "Delta Mail (Mike Rack)"]);
  expect(drawn({ forms: FORMS })).toEqual(["Echo Flask (Drops 2)", "Echo Flask (lit, Drops 0)", "Delta Mail"]);
  expect(drawn({})).toEqual(["Echo Flask (tally 2)", "Echo Flask (lit, tally 0)", "Delta Mail"]);
});

// VTT-1509 VTT-1515 VTT-1517
test("a button spending a tally states it and its cost, and is disabled for the item that holds too little", () => {
  const ability = (ab: Ability, ref: string) => ({ ...HELD, n1: { ...HELD["n1"]!, entryId: ab.id }, [ref]: HELD[ref]! });
  const drawn = (ab: Ability) => {
    const el = renderPlayerPanel(table(ability(ab, "full")), PLAYER, [ab], { selectedActorId: "a-1", selectedAbilityId: "", doorsArmed: false },
      send, () => {}, undefined, undefined, undefined, { places: PLACES, catalogue: CATALOGUE, forms: FORMS, freeUsageName: "Free" });
    return Array.from(el.querySelectorAll<HTMLButtonElement>(".sheet button"), (b) => [b.title, b.disabled]);
  };
  expect(drawn(DRINK)).toEqual([["Drops 2, costs 2", false], ["Drops 1, costs 2 — not enough", true]]);
  expect(drawn(SNIFF)).toEqual([["Free\nDrops 2", false], ["Free\nDrops 1", false]]);
  expect(drawn(PAY)).toEqual([["tango 1/3, costs 1\nDrops 2", false], ["tango 1/3, costs 1\nDrops 1", false]]);
  const actor = table(HELD).Actors["a-1"]!;
  expect([affordable(DRINK, actor), affordable(DRINK, actor, "mail"), affordable(DRINK, actor, "full")]).toEqual([false, false, true]);
});

// VTT-1121
test("a sheet's section shows the abilities that spend a tally, and no others", () => {
  const sheet: SheetPage[] = [{ name: "Front", sections: [
    { name: "Spent", kind: "abilities", abilities: [{ kind: "tally" }] }, { name: "Free", kind: "abilities", abilities: [{ kind: "atWill" }] },
  ] }];
  const refs = { full: HELD["full"]!, n1: HELD["n1"]!, n2: { ...HELD["n1"]!, entryId: "sniff" }, n3: { ...HELD["n1"]!, entryId: "pay" } };
  const pages = sheetFor(table(refs).Actors["a-1"]!, [], [DRINK, SNIFF, PAY], [], [], sheet, CATALOGUE, PLACES);
  expect(pages[0]!.sections.map((s) => [s.name, s.kind === "abilities" && s.offers.map((o) => o.ability.id)]))
    .toEqual([["Spent", ["drink"]], ["Free", ["sniff"]]]);
});

function console_(st: State, forms: FormDef[] = FORMS, asked: string[] = []) {
  const node = renderDMConsole({
    st, participants: [], adventures: [], maps: [], abilities: [DRINK], guideFor: async () => null, joinLink: null, roster: null,
    origin: "https://table.example", refreshSharing: () => {}, send, rerender: () => {}, notify: (m) => told.push(m), confirm: (m) => asked.push(m) > 0,
    doorsArmed: false, toggleDoors: () => {}, catalogue: CATALOGUE, places: PLACES, forms,
  });
  document.body.replaceChildren(node);
  const field = (name: string) => node.querySelector<HTMLInputElement | HTMLSelectElement>(`[data-field="${name}"]`);
  return {
    field,
    set: (name: string, value: string) => {
      const [kind, actor, reference] = name.split(":");
      const row = `[data-actor="${actor}"]${reference ? ` [data-reference="${reference}"]` : ""}`;
      const f = field(name) ?? node.querySelector<HTMLSelectElement>(`${row} select.${kind}`)!;
      f.value = value;
      f.dispatchEvent(new Event(f.tagName === "SELECT" ? "change" : "input"));
    },
    press: async (action: string, within: string) => {
      node.querySelector<HTMLElement>(`${within} [data-action="${action}"]`)!.click();
      await settle();
    },
    label: (id: string) => node.querySelector(`[data-reference="${id}"] .reference-label`)?.textContent,
  };
}
const REFUSED = "Give Drops a value that is a whole number from 0 to 2147483647.";

// VTT-1509 VTT-1518
test("the console shows a held item's tally, and a change of its place alone sends the tally it has", async () => {
  const c = console_(table(HELD, "t-place"));
  expect([c.label("full"), c.label("mail")]).toEqual(["full: Echo Flask in Mike Rack, Drops 2", "mail: Delta Mail in Mike Rack"]);
  // Compare values, never elements: a mismatch prints the whole document.
  expect(["full", "mail", "n1"].map((id) => c.field(`change-reference-tally:t-place:${id}`)?.value)).toEqual(["2", undefined, undefined]);
  c.set("change-reference-place:t-place:full", "kilo");
  await c.press("change-reference", '[data-actor="t-place"] [data-reference="full"]');
  c.set("change-reference-place:t-place:mail", "kilo");
  await c.press("change-reference", '[data-actor="t-place"] [data-reference="mail"]');
  expect(sent).toEqual([
    { changeReference: { actorId: "t-place", referenceId: "full", place: "kilo", tally: 2 } },
    { changeReference: { actorId: "t-place", referenceId: "mail", place: "kilo" } },
  ]);
});

// VTT-1518
test("a tally typed in the console is sent, 0 among them, stands over a repaint and a refusal, and nothing else is sent", async () => {
  const st = table(HELD, "t-type");
  const name = "change-reference-tally:t-type:full";
  const row = '[data-actor="t-type"] [data-reference="full"]';
  let c = console_(st);
  for (const bad of ["", "-1", "1.5", "two", "2147483648"]) {
    c.set(name, bad);
    await c.press("change-reference", row);
  }
  expect([sent, told]).toEqual([[], Array(5).fill(REFUSED)]);
  c.set(name, "0");
  answer = refused("no");
  await c.press("change-reference", row);
  c = console_(st);
  expect(c.field(name)?.value).toBe("0");
  answer = ok();
  await c.press("change-reference", row);
  expect(sent.map((s) => (s["changeReference"] as { tally?: number }).tally)).toEqual([0, 0]);
  expect(console_(st).field(name)?.value).toBe("2");
});

// VTT-1518
test("a held tally is sent back whole where the window does not know its form", async () => {
  const bare = console_(table({ full: HELD["full"]! }, "t-bare"), []);
  expect(bare.field("change-reference-tally:t-bare:full")?.value).toBe("2");
  await bare.press("change-reference", '[data-actor="t-bare"]');
  expect(bare.label("full")).toBe("full: Echo Flask in Mike Rack, tally 2");
  expect(sent).toEqual([{ changeReference: { actorId: "t-bare", referenceId: "full", place: "mike", tally: 2 } }]);
});

// VTT-1518
test("an addition asks for the tally where the entry's form keeps one, and sends none for another", async () => {
  const st = table({}, "t-add");
  const c = console_(st);
  const name = "add-reference-tally:t-add";
  const label = () => c.field(name)!.closest("label")!;
  expect(label().hidden).toBe(true);
  c.set("add-reference-id:t-add", "r-1");
  c.set("add-reference-place:t-add", "mike");
  c.set("add-reference-entry:t-add", "echo");
  expect([label().hidden, label().textContent, c.field(name)?.value]).toEqual([false, "Drops", ""]);
  await c.press("add-reference", '[data-actor="t-add"]');
  expect([sent, told]).toEqual([[], [REFUSED]]);
  c.set(name, "7");
  c.set("add-reference-entry:t-add", "delta");
  expect([label().hidden, label().textContent]).toEqual([true, ""]);
  c.set("add-reference-entry:t-add", "echo");
  expect([c.field(name)?.value, console_(st).field(name)?.value]).toEqual(["", ""]);
  c.set(name, "7");
  c.set("add-reference-place:t-add", "november");
  c.set("add-reference-place:t-add", "mike");
  expect(c.field(name)?.value).toBe("");
  c.set("add-reference-entry:t-add", "echo");
  c.set(name, "0");
  await c.press("add-reference", '[data-actor="t-add"]');
  const again = console_(st);
  expect(again.field(name)?.value).toBe("");
  again.set("add-reference-id:t-add", "r-2");
  again.set("add-reference-place:t-add", "mike");
  again.set("add-reference-entry:t-add", "delta");
  await again.press("add-reference", '[data-actor="t-add"]');
  expect(sent).toEqual([
    { addReference: { actorId: "t-add", referenceId: "r-1", reference: { entryId: "echo", place: "mike", tally: 0 } } },
    { addReference: { actorId: "t-add", referenceId: "r-2", reference: { entryId: "delta", place: "mike" } } },
  ]);
});

function questionOf(sheetActorId: string, over: Partial<Asking> = {}, me = PLAYER) {
  const st = table(HELD);
  st.Waiting = create(UseAskedSchema, {
    useId: "use-1", soFar: { actorId: "a-1", abilityId: "drink", targetIds: ["a-2"] },
    question: { ordinal: 2, name: "pick", kind: Question_Kind.ITEM, askedActorId: "a-1", sheetActorId, wording: "Which?", items: [
      { referenceId: "full", entryId: "echo", name: "Echo Flask", place: "mike" },
      { referenceId: "mail", entryId: "delta", name: "Delta Mail", place: "lima" },
    ] },
  });
  const a: Asking = {
    st, me, ui: { selectedActorId: "a-1", selectedAbilityId: "", doorsArmed: false }, abilities: [DRINK],
    catalogue: CATALOGUE, places: PLACES, forms: FORMS, send, rerender: () => {}, notify: () => {}, confirm: () => true, ...over,
  };
  const el = renderQuestion(a)!;
  return { a, buttons: Array.from(el.querySelectorAll<HTMLButtonElement>('[data-action="reply"]')) };
}
const texts = (bs: HTMLButtonElement[]) => bs.map((b) => b.textContent);

test("a question's items are buttons naming the item and its place, with the tally on the asked character's own sheet alone", () => {
  expect(texts(questionOf("a-1").buttons)).toEqual(["Echo Flask (Mike Rack, Drops 2)", "Delta Mail (lima)"]);
  expect(texts(questionOf("a-2").buttons)).toEqual(["Echo Flask (Mike Rack)", "Delta Mail (lima)"]);
  expect(texts(questionOf("a-1", { places: undefined }).buttons)).toEqual(["Echo Flask (mike, Drops 2)", "Delta Mail (lima)"]);
});

test("pressing an item replies with its reference id, and after a refusal it may be pressed again", async () => {
  const q = questionOf("a-2");
  answer = refused("no");
  q.buttons[1]!.click();
  q.buttons[0]!.click();
  await settle();
  q.buttons[0]!.click();
  const replies = sent.map((s) => (s["replyToQuestion"] as { given: unknown }).given);
  expect(replies).toEqual([{ ordinal: 2, referenceId: "mail" }, { ordinal: 2, referenceId: "full" }]);
});

const env = (seq: number, payload: Record<string, unknown>): Envelope =>
  fromJson(EnvelopeSchema, { eventId: `evt-${seq}`, sequence: String(seq), sessionId: "s-1", ...payload } as never);
const actorOf = (actorId: string, name: string, references = {}) =>
  ({ actorAdded: { actor: { actorId, name, kind: "ACTOR_KIND_PARTY_MEMBER", references, resources: { hull: { current: 9 }, skin: { current: 3 } } } } });
const asks = (items: unknown[]) => ({ useAsked: { useId: "u-1", soFar: { actorId: "a1", abilityId: "drink", targetIds: ["a2"], useId: "u-1" },
  question: { ordinal: 1, name: "pick", kind: "KIND_ITEM", wording: "Which?", askedActorId: "a1", ...(items.length ? { sheetActorId: "a2", items } : {}) } } });

function read(log: Envelope[]) {
  const root = document.createElement("div");
  renderSpectator(root, fold(log), log, "open", { dm: true, ticker: true, abilities: [DRINK], catalogue: CATALOGUE, places: PLACES, forms: FORMS,
    properties: [{ key: "hull", type: "resource", name: "Hull", description: "" }, { key: "skin", type: "resource", name: "Skin", description: "" }] });
  return Array.from(root.querySelectorAll(".ticker .tick"), (n) => n.textContent ?? "").reverse();
}

// VTT-1509
test("the Events panel names the item chosen, both sheets, the tally, the buffer and the spill", () => {
  const log = [env(1, { sessionStarted: { name: "Night" } }), env(2, actorOf("a1", "Lera")),
    env(3, actorOf("a2", "Bram", { r: { entryId: "echo", place: "mike", tally: 3 } })),
    env(4, asks([{ referenceId: "r", entryId: "echo", name: "Echo Flask", place: "mike" }])),
    env(5, { useReplied: { useId: "u-1", given: { ordinal: 1, name: "pick", referenceId: "r", chosenNames: ["Echo Flask"] } } }),
    env(6, { abilityUsed: { actorId: "a1", abilityId: "drink", targetIds: ["a2"], useId: "u-1", entryId: "echo", referenceId: "r",
      rolls: [{ expression: "#item.tally", total: 3, operands: [{ scope: "SCOPE_ITEM", kind: "KIND_CURRENT", key: "tally", value: 3 }] }] } }),
    env(7, { referenceChanged: { actorId: "a2", referenceId: "r", place: "mike", tally: 0 } }),
    env(8, { referenceRemoved: { actorId: "a2", referenceId: "r" } }),
    env(9, { referenceAdded: { actorId: "a1", referenceId: "r", reference: { entryId: "echo", place: "kilo", state: "lit", tally: 0 } } }),
    env(10, { resourceChanged: { actorId: "a2", resource: "skin", delta: -5, newValue: 0, changed: -3, bufferOf: "hull" } }),
    env(11, { resourceChanged: { actorId: "a2", resource: "hull", delta: -2, newValue: 7, changed: -2, spilledFrom: "skin" } })];
  const ticks = read(log).slice(3);
  expect(ticks[1]).toBe("the reply: Echo Flask");
  expect(ticks[2]).toContain("through Echo Flask");
  expect(ticks[2]).toContain("#item.tally 3");
  expect(ticks.slice(3)).toEqual(["Bram's Echo Flask is now in Mike Rack, Drops 0", "Bram no longer holds Echo Flask in Mike Rack",
    "Lera now holds Echo Flask in Kilo Hook (lit), Drops 0", "Bram Skin → 0 (-3 of -5 asked, taken for Hull)",
    "Bram Hull → 7 (-2, spilled from Skin)"]);
});

test("the DM's window draws the same buttons, with no tally of another's item", () => {
  expect(texts(questionOf("a-2", {}, DM).buttons)).toEqual(["Echo Flask (Mike Rack)", "Delta Mail (lima)"]);
});

// VTT-1058
test("a removal says the tally goes with an item that keeps one", async () => {
  const st = table(HELD, "t-gone");
  const asked: string[] = [];
  const c = console_(st, FORMS, asked);
  const row = (id: string) => `[data-actor="t-gone"] [data-reference="${id}"]`;
  await c.press("remove-reference", row("full"));
  await c.press("remove-reference", row("mail"));
  expect(asked).toEqual([
    "Remove full: Echo Flask in Mike Rack from Ayla? Its id, state and tally go with it.",
    "Remove mail: Delta Mail in Mike Rack from Ayla? Its id and state go with it.",
  ]);
});

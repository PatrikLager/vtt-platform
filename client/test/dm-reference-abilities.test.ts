import "./support/dom"; // see that module: registers once, keeps real fetch/WebSocket

import { test, expect, beforeEach } from "bun:test";
import { toJson } from "@bufbuild/protobuf";
import { newState, type Reference, type Resource, type State } from "../src/state";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import { ClientCommandSchema, type ClientCommand, type CommandResult } from "../../contract/gen/ts/vtt/v1/commands_pb";
import type { Ability, CatalogueEntry, PlaceDef, Property } from "../src/metadata";
import { renderDMConsole } from "../src/view/dm";
import { addReference, removeReference } from "../src/commands";
import { ok, refused, settle } from "./support/answers";

// The console keeps what was typed and chosen across renders, keyed by the
// actor, and bun runs every test file in one process: each test names its own.

const CATALOGUE: CatalogueEntry[] = [
  { id: "echo", name: "Echo Blade", description: "", categories: {}, perValue: {}, form: "zulu", values: {} },
  { id: "delta", name: "Delta Mail", description: "", categories: {}, perValue: {}, form: "yankee", values: {} },
];
const PLACES: PlaceDef[] = [
  { key: "mike", name: "Mike Rack", description: "", forms: ["zulu", "yankee"], abilities: false, copies: true, states: [] },
  { key: "november", name: "November Deck", description: "", forms: [], abilities: true, copies: false, states: [] },
  { key: "kilo", name: "Kilo Hook", description: "", forms: ["yankee"], abilities: false, copies: false, states: ["lima"] },
];
// golf spends quebec, which the window does not name; juliet spends romeo,
// which it does; hotel spends nothing.
const ABILITIES: Ability[] = [
  { id: "golf", name: "Golf Swing", maxTargets: 1, usage: { kind: "resource", resource: "quebec", cost: 1 } },
  { id: "hotel", name: "", maxTargets: 1, usage: { kind: "atWill" } },
  { id: "juliet", name: "Juliet Lance", maxTargets: 1, usage: { kind: "resource", resource: "romeo", cost: 2 } },
];
const PROPERTIES: Property[] = [{ key: "romeo", type: "resource", name: "Romeo Reserve", description: "" }];

const ENTRY_CHOICES = [["", "choose an entry"], ["echo", "Echo Blade"], ["delta", "Delta Mail"]];
const ABILITY_CHOICES = [["", "choose an ability"], ["golf", "Golf Swing"], ["hotel", "hotel"], ["juliet", "Juliet Lance"]];
const CURRENT = "a current value that is a whole number from -2147483648 to 2147483647.";
const MAX = "a max that is a whole number from -2147483648 to 2147483647, or leave it empty for none.";

interface Sheet {
  name: string;
  references?: Record<string, Reference>;
  resources?: Record<string, Resource>;
}

function stateWith(actors: Record<string, Sheet>): State {
  const st = newState();
  for (const [actorId, a] of Object.entries(actors)) {
    st.Actors[actorId] = {
      actorId, name: a.name, moduleId: "", attributes: {}, resources: a.resources ?? {},
      categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "", kind: ActorKind.PARTY_MEMBER, references: a.references ?? {},
    };
  }
  return st;
}

interface Opts {
  abilities?: readonly Ability[];
  properties?: readonly Property[] | undefined;
  catalogue?: readonly CatalogueEntry[] | undefined;
  places?: readonly PlaceDef[] | undefined;
  answer?: CommandResult;
  yes?: boolean;
}

function console_(st: State, o: Opts = {}) {
  const sent: ClientCommand[] = [];
  const notices: string[] = [];
  const asked: string[] = [];
  const node = renderDMConsole({
    st, participants: [], adventures: [], maps: [],
    abilities: o.abilities ?? ABILITIES,
    properties: "properties" in o ? o.properties : PROPERTIES,
    catalogue: "catalogue" in o ? o.catalogue : CATALOGUE,
    places: "places" in o ? o.places : PLACES,
    guideFor: async () => null, joinLink: null, roster: null, origin: "https://table.example",
    refreshSharing: () => {},
    send: async (c) => {
      sent.push(c);
      return o.answer ?? ok();
    },
    rerender: () => {}, notify: (m) => notices.push(m),
    confirm: (m) => {
      asked.push(m);
      return o.yes ?? true;
    },
    doorsArmed: false, toggleDoors: () => {},
  });
  document.body.appendChild(node);
  const row = (actorId: string) => node.querySelector<HTMLElement>(`.reference-actor[data-actor="${actorId}"]`);
  const field = (actorId: string, f: string) =>
    row(actorId)?.querySelector<HTMLInputElement>(`[data-field="add-reference-${f}:${actorId}"]`) ?? null;
  const set = (control: HTMLInputElement | HTMLSelectElement, value: string) => {
    control.value = value;
    control.dispatchEvent(new Event(control.tagName === "SELECT" ? "change" : "input"));
  };
  const adder = (actorId: string) => ({
    id: field(actorId, "id"),
    entry: row(actorId)?.querySelector<HTMLSelectElement>("select.add-reference-entry") ?? null,
    place: row(actorId)?.querySelector<HTMLSelectElement>("select.add-reference-place") ?? null,
    state: field(actorId, "state"),
    current: field(actorId, "current"),
    max: field(actorId, "max"),
    add: row(actorId)?.querySelector<HTMLButtonElement>('[data-action="add-reference"]') ?? null,
  });
  return {
    node, sent, notices, asked, row, set, adder,
    /** Choose a place, then an entry or an ability there, as a DM does. */
    choose: (actorId: string, place: string, entry: string) => {
      set(adder(actorId).place!, place);
      set(adder(actorId).entry!, entry);
    },
    /** The text of each value field's label while the field is shown, else null. */
    fields: (actorId: string) => [adder(actorId).current, adder(actorId).max].map((f) =>
      (visible(f) ? f!.closest("label")?.textContent ?? "" : null)),
    labels: (actorId: string) => Array.from(row(actorId)?.querySelectorAll(".reference-label") ?? [], (l) => l.textContent),
    remove: (actorId: string, referenceId: string) => row(actorId)!
      .querySelector<HTMLButtonElement>(`.reference-row[data-reference="${referenceId}"] [data-action="remove-reference"]`)!.click(),
  };
}

function visible(e: Element | null): boolean {
  for (let n = e; n !== null; n = n.parentElement) if ((n as HTMLElement).hidden) return false;
  return e !== null;
}

const options = (s: HTMLSelectElement | null) => Array.from(s?.options ?? [], (o) => [o.value, o.textContent]);
const commands = (sent: readonly ClientCommand[]) => sent.map((s) => s.command);

beforeEach(() => {
  document.body.innerHTML = "";
});

// VTT-1140
test("for a place that holds abilities the addition offers the window's abilities, by name else id, in place of its entries", () => {
  const c = console_(stateWith({ "cab-offer": { name: "Lera" } }));
  const a = c.adder("cab-offer");
  expect(options(a.place)).toEqual([["", "choose a place"], ["mike", "Mike Rack"], ["november", "November Deck"], ["kilo", "Kilo Hook"]]);
  expect(options(a.entry)).toEqual(ENTRY_CHOICES);
  for (const [place, choices] of [["november", ABILITY_CHOICES], ["kilo", ENTRY_CHOICES], ["november", ABILITY_CHOICES],
    ["mike", ENTRY_CHOICES], ["", ENTRY_CHOICES]] as const) {
    c.set(a.place!, place);
    expect([place, options(a.entry)]).toEqual([place, choices]);
  }
  expect(c.adder("cab-offer").entry).toBe(a.entry);
});

// VTT-1140
test("a place that holds abilities, and an ability chosen there, are kept across renders", () => {
  const st = stateWith({ "cab-kept": { name: "Lera" } });
  console_(st).choose("cab-kept", "november", "juliet");
  document.body.innerHTML = "";
  const again = console_(st).adder("cab-kept");
  expect([again.place!.value, again.entry!.value, options(again.entry)]).toEqual(["november", "juliet", ABILITY_CHOICES]);
});

// VTT-1140
test("an addition of an ability sends its id as the entry, in the place that holds it, with no resources when it spends none", async () => {
  const c = console_(stateWith({ "cab-add": { name: "Lera" } }));
  const a = c.adder("cab-add");
  c.set(a.id!, " r-h ");
  c.choose("cab-add", "november", "hotel");
  a.add!.click();
  await settle();
  expect(commands(c.sent)).toEqual([addReference("cab-add", "r-h", "hotel", "november", "").command]);
  expect(c.notices).toEqual([]);
});

// VTT-1140
test("an addition is offered while the window holds an entry and a place, or lists an ability and a place that holds abilities", () => {
  const offered = (o: Opts, actor: string) => {
    document.body.innerHTML = "";
    return console_(stateWith({ [actor]: { name: "Lera" } }), o).adder(actor).add !== null;
  };
  expect(offered({ catalogue: [] }, "cab-none-1")).toBe(true);
  expect(offered({ catalogue: [], places: [PLACES[0]!, PLACES[2]!] }, "cab-none-2")).toBe(false);
  expect(offered({ catalogue: [], abilities: [] }, "cab-none-3")).toBe(false);
  expect(offered({ catalogue: [], places: [] }, "cab-none-4")).toBe(false);
  expect(offered({ abilities: [], places: [PLACES[0]!, PLACES[2]!] }, "cab-none-5")).toBe(true);
  document.body.innerHTML = "";
  const bare = console_(stateWith({ "cab-none-6": { name: "Lera" } }), { catalogue: [] });
  bare.set(bare.adder("cab-none-6").place!, "mike");
  expect(options(bare.adder("cab-none-6").entry)).toEqual([["", "choose an entry"]]);
  bare.set(bare.adder("cab-none-6").place!, "november");
  expect(options(bare.adder("cab-none-6").entry)).toEqual(ABILITY_CHOICES);
});

// VTT-1140
test("a sheet's reference to an ability reads as the ability, by name else id, and its removal asks first", async () => {
  const sheet = {
    name: "Lera", references: {
      "r-g": { entryId: "golf", place: "november", state: "" },
      "r-h": { entryId: "hotel", place: "november", state: "" },
      "r-e": { entryId: "echo", place: "mike", state: "" },
    },
  };
  const no = console_(stateWith({ "cab-ref": sheet }), { yes: false });
  expect(no.labels("cab-ref")).toEqual(["r-e: Echo Blade in Mike Rack", "r-g: Golf Swing in November Deck", "r-h: hotel in November Deck"]);
  no.remove("cab-ref", "r-g");
  await settle();
  expect(no.asked).toEqual(["Remove r-g: Golf Swing in November Deck from Lera? Its id and state go with it."]);
  expect(no.sent).toHaveLength(0);
  document.body.innerHTML = "";
  const yes = console_(stateWith({ "cab-ref": sheet }));
  yes.remove("cab-ref", "r-h");
  await settle();
  expect(yes.asked).toEqual(["Remove r-h: hotel in November Deck from Lera? Its id and state go with it."]);
  expect(commands(yes.sent)).toEqual([removeReference("cab-ref", "r-h").command]);
});

// VTT-1139 VTT-1159
test("an ability that spends a resource the sheet lacks shows a current and a max field, named as the window names the resource", () => {
  const c = console_(stateWith({
    "cab-show": { name: "Lera" },
    "cab-held": { name: "Dorn", resources: { quebec: { current: 1, max: 2 } } },
  }));
  const steps: [string, string, string, (string | null)[]][] = [
    ["cab-show", "", "", [null, null]],
    ["cab-show", "november", "golf", ["quebec now", "quebec max"]],
    ["cab-show", "november", "juliet", ["Romeo Reserve now", "Romeo Reserve max"]],
    ["cab-show", "november", "hotel", [null, null]],
    ["cab-show", "november", "", [null, null]],
    ["cab-show", "november", "juliet", ["Romeo Reserve now", "Romeo Reserve max"]],
    ["cab-show", "mike", "echo", [null, null]],
    ["cab-held", "november", "golf", [null, null]],
    ["cab-held", "november", "juliet", ["Romeo Reserve now", "Romeo Reserve max"]],
  ];
  for (const [actor, place, entry, shown] of steps) {
    if (place !== "") c.choose(actor, place, entry);
    expect([actor, place, entry, c.fields(actor)]).toEqual([actor, place, entry, shown]);
  }
  c.set(c.adder("cab-show").place!, "november");
  expect([c.adder("cab-show").entry!.value, c.fields("cab-show")]).toEqual(["", [null, null]]);
  const labelText = (f: HTMLInputElement | null) => f!.closest("label")!.textContent;
  expect([labelText(c.adder("cab-show").current), labelText(c.adder("cab-show").max)]).toEqual(["", ""]);
  c.choose("cab-show", "november", "juliet");
  c.set(c.adder("cab-show").place!, "kilo");
  expect([c.adder("cab-show").entry!.value, c.fields("cab-show")]).toEqual(["", [null, null]]);
  c.set(c.adder("cab-show").place!, "november");
  expect([c.adder("cab-show").entry!.value, c.fields("cab-show")]).toEqual(["juliet", ["Romeo Reserve now", "Romeo Reserve max"]]);
  expect([c.adder("cab-show").current!.placeholder, c.adder("cab-show").max!.placeholder]).toEqual(["", ""]);
});

// VTT-1165
test("an actor's addition row draws the place chooser before the entry or ability chooser, then the state and the labelled value fields", () => {
  const c = console_(stateWith({ "cab-order": { name: "Dorn" } }));
  c.choose("cab-order", "november", "juliet");
  const drawn = (e: Element) => (e.tagName === "SELECT" ? e.className
    : e.tagName === "LABEL" ? `${e.textContent} [${e.querySelector("input")?.getAttribute("data-field")}]`
      : e.getAttribute("data-field") ?? e.textContent);
  expect(Array.from(c.row("cab-order")!.children, drawn)).toEqual(["Dorn", "add-reference-id:cab-order", "add-reference-place",
    "add-reference-entry", "add-reference-state:cab-order", " [add-reference-tally:cab-order]",
    "Romeo Reserve now [add-reference-current:cab-order]",
    "Romeo Reserve max [add-reference-max:cab-order]", "Add"]);
});

// VTT-1159
test("a label beside each value field names its resource, by display name else key, and stays shown while something is typed", () => {
  const st = stateWith({ "cab-label": { name: "Lera" } });
  const c = console_(st);
  const a = c.adder("cab-label");
  c.choose("cab-label", "november", "juliet");
  expect([a.current!.closest("label")?.tagName, a.max!.closest("label")?.tagName]).toEqual(["LABEL", "LABEL"]);
  expect(a.current!.closest("label")).not.toBe(a.max!.closest("label"));
  expect(c.fields("cab-label")).toEqual(["Romeo Reserve now", "Romeo Reserve max"]);
  c.set(a.current!, "4");
  c.set(a.max!, "9");
  expect(c.fields("cab-label")).toEqual(["Romeo Reserve now", "Romeo Reserve max"]);
  document.body.innerHTML = "";
  const again = console_(st);
  expect([again.adder("cab-label").current!.value, again.fields("cab-label")]).toEqual(["4", ["Romeo Reserve now", "Romeo Reserve max"]]);
  again.set(again.adder("cab-label").entry!, "golf");
  expect(again.fields("cab-label")).toEqual(["quebec now", "quebec max"]);
});

// VTT-1139 D16
test("an entry that shares an ability's id shows no value field, and carries no resources, in a place that holds entries", async () => {
  const twin: CatalogueEntry = { id: "juliet", name: "Juliet Charm", description: "", categories: {}, perValue: {}, form: "zulu", values: {} };
  const c = console_(stateWith({ "cab-twin": { name: "Lera" } }), { catalogue: [...CATALOGUE, twin] });
  const a = c.adder("cab-twin");
  c.choose("cab-twin", "november", "juliet");
  expect(c.fields("cab-twin")).toEqual(["Romeo Reserve now", "Romeo Reserve max"]);
  c.set(a.current!, "5");
  c.set(a.place!, "mike");
  expect([a.entry!.value, c.fields("cab-twin")]).toEqual(["juliet", [null, null]]);
  c.set(a.id!, "r-t");
  a.add!.click();
  await settle();
  expect(commands(c.sent)).toEqual([addReference("cab-twin", "r-t", "juliet", "mike", "").command]);
});

// VTT-1159
test("with no properties in the window the value fields are named by the resource's key", () => {
  const c = console_(stateWith({ "cab-key": { name: "Lera" } }), { properties: undefined });
  c.choose("cab-key", "november", "juliet");
  expect(c.fields("cab-key")).toEqual(["romeo now", "romeo max"]);
});

// VTT-1139
test("an addition with the value fields shown sends the resource under resources at the current and the max, trimmed", async () => {
  const c = console_(stateWith({ "cab-send-a": { name: "Lera" }, "cab-send-b": { name: "Dorn" } }));
  const typeAndAdd = async (actor: string, id: string, ability: string, now: string, top: string) => {
    const a = c.adder(actor);
    c.set(a.id!, id);
    c.choose(actor, "november", ability);
    c.set(a.current!, now);
    c.set(a.max!, top);
    a.add!.click();
    await settle();
  };
  await typeAndAdd("cab-send-a", "r-j", "juliet", " 0 ", "+7");
  await typeAndAdd("cab-send-b", "r-g", "golf", "-3", " -1 ");
  expect(commands(c.sent)).toEqual([
    addReference("cab-send-a", "r-j", "juliet", "november", "", { romeo: { current: 0, max: 7 } }).command,
    addReference("cab-send-b", "r-g", "golf", "november", "", { quebec: { current: -3, max: -1 } }).command,
  ]);
  expect(c.notices).toEqual([]);
});

// VTT-1139 VTT-1161
test("a max left empty is sent as none, and the bounds of a 32-bit field are sent", async () => {
  const cases: [string, string, string, Resource][] = [
    ["cab-none", "4", "  ", { current: 4, max: 0 }],
    ["cab-low", "-2147483648", "2147483647", { current: -2147483648, max: 2147483647 }],
    ["cab-high", "2147483647", "-2147483648", { current: 2147483647, max: -2147483648 }],
  ];
  for (const [actor, now, top, sent] of cases) {
    document.body.innerHTML = "";
    const c = console_(stateWith({ [actor]: { name: "Lera" } }));
    const a = c.adder(actor);
    c.set(a.id!, "r-j");
    c.choose(actor, "november", "juliet");
    c.set(a.current!, now);
    c.set(a.max!, top);
    a.add!.click();
    await settle();
    expect([actor, commands(c.sent)]).toEqual([actor, [addReference(actor, "r-j", "juliet", "november", "", { romeo: sent }).command]]);
  }
  const none = addReference("cab-none", "r-j", "juliet", "november", "", { romeo: { current: 4, max: 0 } });
  expect((toJson(ClientCommandSchema, none) as Record<string, any>)["addReference"]["resources"]).toEqual({ romeo: { current: 4 } });
});

// VTT-1160
test("an addition for which no value field shows carries no resources, whatever was typed for an earlier choice", async () => {
  const cases: [string, Sheet, string, string][] = [
    ["cab-stale-a", { name: "Lera" }, "november", "hotel"],
    ["cab-stale-b", { name: "Dorn", resources: { quebec: { current: 1, max: 1 } } }, "november", "golf"],
    ["cab-stale-c", { name: "Bram" }, "mike", "echo"],
  ];
  for (const [actor, sheet, place, entry] of cases) {
    document.body.innerHTML = "";
    const c = console_(stateWith({ [actor]: sheet }));
    const a = c.adder(actor);
    c.set(a.id!, "r-1");
    c.choose(actor, "november", "juliet");
    c.set(a.current!, "5");
    c.set(a.max!, "9");
    c.choose(actor, place, entry);
    expect([actor, c.fields(actor)]).toEqual([actor, [null, null]]);
    a.add!.click();
    await settle();
    expect([actor, commands(c.sent)]).toEqual([actor, [addReference(actor, "r-1", entry, place, "").command]]);
  }
});

// VTT-1157
test("an addition whose shown current is empty or not an integer says so, sends nothing, and keeps what was typed", async () => {
  const currents = ["", "   ", "x", "1.5", "2 3", "1e2", "--1", "+", "0x10"];
  for (const [i, now] of currents.entries()) {
    const actor = `cab-bad-current-${i}`;
    document.body.innerHTML = "";
    const st = stateWith({ [actor]: { name: "Lera" } });
    const c = console_(st);
    const a = c.adder(actor);
    c.set(a.id!, "r-j");
    c.choose(actor, "november", "juliet");
    c.set(a.current!, now);
    c.set(a.max!, "5");
    a.add!.click();
    await settle();
    expect([now, c.sent.length, c.notices]).toEqual([now, 0, [`Give Romeo Reserve ${CURRENT}`]]);
    document.body.innerHTML = "";
    const kept = console_(st).adder(actor);
    expect([now, kept.id!.value, kept.place!.value, kept.entry!.value, kept.current!.value, kept.max!.value, kept.current!.hidden])
      .toEqual([now, "r-j", "november", "juliet", now, "5", false]);
  }
  document.body.innerHTML = "";
  const unnamed = console_(stateWith({ "cab-bad-current-key": { name: "Lera" } }));
  unnamed.set(unnamed.adder("cab-bad-current-key").id!, "r-g");
  unnamed.choose("cab-bad-current-key", "november", "golf");
  unnamed.adder("cab-bad-current-key").add!.click();
  await settle();
  expect([unnamed.sent.length, unnamed.notices]).toEqual([0, [`Give quebec ${CURRENT}`]]);
});

// VTT-1158
test("an addition whose shown max is neither empty nor an integer says so and sends nothing", async () => {
  for (const [i, top] of ["x", "1.5", "2 3", "1e2", "-", "7 "].entries()) {
    const actor = `cab-bad-max-${i}`;
    document.body.innerHTML = "";
    const c = console_(stateWith({ [actor]: { name: "Lera" } }));
    const a = c.adder(actor);
    c.set(a.id!, "r-j");
    c.choose(actor, "november", "juliet");
    c.set(a.current!, "1");
    c.set(a.max!, top);
    a.add!.click();
    await settle();
    const sentOk = top === "7 ";
    expect([top, c.sent.length, c.notices]).toEqual([top, sentOk ? 1 : 0, sentOk ? [] : [`Give Romeo Reserve ${MAX}`]]);
  }
});

// VTT-1161
test("a current or a max a 32-bit signed field cannot hold says so and sends nothing", async () => {
  const cases: [string, string, string][] = [
    ["2147483648", "", `Give Romeo Reserve ${CURRENT}`],
    ["-2147483649", "3", `Give Romeo Reserve ${CURRENT}`],
    ["99999999999", "", `Give Romeo Reserve ${CURRENT}`],
    ["1", "2147483648", `Give Romeo Reserve ${MAX}`],
    ["1", "-2147483649", `Give Romeo Reserve ${MAX}`],
    ["1", "99999999999", `Give Romeo Reserve ${MAX}`],
  ];
  for (const [i, [now, top, notice]] of cases.entries()) {
    const actor = `cab-wide-${i}`;
    document.body.innerHTML = "";
    const c = console_(stateWith({ [actor]: { name: "Lera" } }));
    const a = c.adder(actor);
    c.set(a.id!, "r-j");
    c.choose(actor, "november", "juliet");
    c.set(a.current!, now);
    c.set(a.max!, top);
    a.add!.click();
    await settle();
    expect([now, top, c.sent.length, c.notices]).toEqual([now, top, 0, [notice]]);
  }
});

// VTT-1139 VTT-517 VTT-533
test("a refused addition of an ability keeps every field, and an accepted one clears every field of the addition, the value fields included", async () => {
  const st = stateWith({ "cab-clear": { name: "Lera" }, "cab-clear-free": { name: "Dorn" } });
  const fill = (c: ReturnType<typeof console_>, actor: string, ability: string) => {
    const a = c.adder(actor);
    c.set(a.id!, "r-x");
    c.choose(actor, "november", "juliet");
    c.set(a.current!, "2");
    c.set(a.max!, "3");
    if (ability !== "juliet") c.set(a.entry!, ability);
    a.add!.click();
  };
  const read = (actor: string) => {
    document.body.innerHTML = "";
    const c = console_(st);
    const a = c.adder(actor);
    const drawn = [a.id!.value, a.place!.value, a.entry!.value, a.state!.value];
    c.choose(actor, "november", "juliet");
    return [...drawn, a.current!.value, a.max!.value];
  };
  fill(console_(st, { answer: refused("no") }), "cab-clear", "juliet");
  await settle();
  expect(read("cab-clear")).toEqual(["r-x", "november", "juliet", "", "2", "3"]);
  document.body.innerHTML = "";
  const accepted = console_(st);
  accepted.adder("cab-clear").add!.click();
  await settle();
  expect(accepted.sent).toHaveLength(1);
  expect(read("cab-clear")).toEqual(["", "", "", "", "", ""]);
  document.body.innerHTML = "";
  const free = console_(st);
  fill(free, "cab-clear-free", "hotel");
  await settle();
  expect(commands(free.sent)).toEqual([addReference("cab-clear-free", "r-x", "hotel", "november", "").command]);
  expect(read("cab-clear-free")).toEqual(["", "", "", "", "", ""]);
});

// VTT-1057
test("an addition missing a choice asks for an ability in a place that holds abilities, and for an entry elsewhere", async () => {
  const cases: [string, string, string, string, string][] = [
    ["cab-ask-0", "r-1", "november", "", "an ability"],
    ["cab-ask-1", "", "november", "hotel", "an ability"],
    ["cab-ask-2", "r-1", "mike", "", "an entry"],
    ["cab-ask-3", "r-1", "", "", "an entry"],
  ];
  for (const [actor, id, place, entry, word] of cases) {
    document.body.innerHTML = "";
    const c = console_(stateWith({ [actor]: { name: "Lera" } }));
    const a = c.adder(actor);
    c.set(a.id!, id);
    if (place !== "") c.choose(actor, place, entry);
    a.add!.click();
    await settle();
    expect([actor, c.sent.length, c.notices]).toEqual([actor, 0, [`a reference needs an id, ${word} and a place`]]);
  }
});

// VTT-1139
test("choosing no ability after a limited one hides the value fields, and the row draws again with none chosen", () => {
  const st = stateWith({ "cab-blank": { name: "Lera" } });
  const c = console_(st);
  const a = c.adder("cab-blank");
  c.choose("cab-blank", "november", "juliet");
  expect(c.fields("cab-blank")).toEqual(["Romeo Reserve now", "Romeo Reserve max"]);
  c.set(a.current!, "5");
  c.set(a.entry!, "");
  expect(c.fields("cab-blank")).toEqual([null, null]);
  document.body.innerHTML = "";
  const again = console_(st).adder("cab-blank");
  expect([again.place!.value, again.entry!.value, visible(again.current), visible(again.max)]).toEqual(["november", "", false, false]);
});

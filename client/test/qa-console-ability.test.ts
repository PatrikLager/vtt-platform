import "./support/dom"; // see that module: registers once, keeps real fetch/WebSocket

import { test, expect, beforeEach } from "bun:test";
import { newState, type Actor, type Reference, type Resource, type State } from "../src/state";
import type { Ability, CatalogueEntry, PlaceDef, Property } from "../src/metadata";
import { renderDMConsole } from "../src/view/dm";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import type { AddReference, ClientCommand, CommandResult } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ok, refused, settle } from "./support/answers";

const ABILITIES: Ability[] = [
  { id: "hotel", name: "Hotel Ward", maxTargets: 1, usage: { kind: "resource", resource: "tango", cost: 2 } },
  { id: "golf", name: "Golf Strike", maxTargets: 1, usage: { kind: "resource", resource: "quebec", cost: 1 } },
  { id: "juliet", name: "Juliet Flare", maxTargets: 1, usage: { kind: "resource", resource: "romeo", cost: 1 } },
  { id: "india", name: "India Step", maxTargets: 1, usage: { kind: "atWill" } },
];

const PROPERTIES: Property[] = [
  { key: "quebec", type: "resource", name: "Quebec Wells", description: "" },
  { key: "romeo", type: "resource", name: "Romeo Sparks", description: "" },
];

const CATALOGUE: CatalogueEntry[] = [
  { id: "echo", name: "Echo Blade", description: "", categories: {}, perValue: {}, form: "zulu", values: {} },
  { id: "delta", name: "Delta Mail", description: "", categories: {}, perValue: {}, form: "yankee", values: {} },
];

const PLACES: PlaceDef[] = [
  { key: "mike", name: "Mike Rack", description: "", forms: ["zulu", "yankee"], abilities: false, copies: true, states: [] },
  { key: "november", name: "November Belt", description: "", forms: [], abilities: true, copies: false, states: ["lima"] },
  { key: "kilo", name: "Kilo Hook", description: "", forms: ["yankee"], abilities: false, copies: false, states: [] },
];

const actor = (actorId: string, name: string, resources: Record<string, Resource>,
  references: Record<string, Reference> = {}): Actor => ({
  actorId, name, moduleId: "", attributes: {}, resources, categories: {}, perValue: {}, controllerId: "", controllerIds: [],
  teamId: "", kind: ActorKind.PARTY_MEMBER, references,
});

// Warning: drafts and locks outlive a test; give each test's actors unused ids.
let run = 0;

function table(): { st: State; a: string; b: string } {
  run++;
  const a = `qa-ca${run}-a`;
  const b = `qa-ca${run}-b`;
  const st = newState();
  st.Actors[a] = actor(a, "Wren", { romeo: { current: 2, max: 4 } });
  st.Actors[b] = actor(b, "Tamsin", { quebec: { current: 1, max: 3 } });
  return { st, a, b };
}

interface Opts {
  answer?: CommandResult;
  yes?: boolean;
  abilities?: readonly Ability[];
  properties?: readonly Property[];
}

// Warning: rerender and notify redraw the console, as paint does in app.ts.
function consoleOver(st: State, o: Opts = {}) {
  const sent: ClientCommand[] = [];
  const notices: string[] = [];
  const asked: string[] = [];
  let repaints = 0;
  let node: HTMLElement = document.createElement("div");
  const redraw = () => {
    const next = draw();
    node.replaceWith(next);
    node = next;
  };
  const draw = (): HTMLElement => renderDMConsole({
    st, participants: [], adventures: [], maps: [],
    abilities: o.abilities ?? ABILITIES, properties: o.properties ?? PROPERTIES,
    catalogue: CATALOGUE, places: PLACES,
    guideFor: async () => null, joinLink: null, roster: null, origin: "",
    refreshSharing: () => {},
    send: async (c) => {
      sent.push(c);
      return o.answer ?? ok();
    },
    rerender: () => {
      repaints++;
      redraw();
    },
    notify: (m) => {
      notices.push(m);
      redraw();
    },
    confirm: (m) => {
      asked.push(m);
      return o.yes ?? false;
    },
    doorsArmed: false, toggleDoors: () => {},
  });
  node = draw();
  document.body.appendChild(node);
  return { now: () => node, sent, notices, asked, repaints: () => repaints };
}

type Console = ReturnType<typeof consoleOver>;

function adder(c: Console, a: string) {
  const row = c.now().querySelector<HTMLElement>(`.reference-actor[data-actor="${a}"]`);
  const pick = <T extends Element>(sel: string): T | null => row?.querySelector<T>(sel) ?? null;
  return {
    row,
    id: pick<HTMLInputElement>(`[data-field="add-reference-id:${a}"]`),
    chooser: pick<HTMLSelectElement>("select.add-reference-entry"),
    place: pick<HTMLSelectElement>("select.add-reference-place"),
    state: pick<HTMLInputElement>(`[data-field="add-reference-state:${a}"]`),
    current: pick<HTMLInputElement>(`[data-field="add-reference-current:${a}"]`),
    max: pick<HTMLInputElement>(`[data-field="add-reference-max:${a}"]`),
    add: pick<HTMLButtonElement>('[data-action="add-reference"]'),
  };
}

function shown(el: HTMLElement | null): boolean {
  for (let e: HTMLElement | null = el; e !== null; e = e.parentElement) {
    if (e.hidden || e.style.display === "none") return false;
  }
  return el !== null;
}

const naming = (el: HTMLInputElement | null): string =>
  el === null ? "" : [el.placeholder, el.getAttribute("aria-label") ?? "", el.title,
    el.closest("label")?.textContent ?? ""].join(" | ");

const offered = (sel: HTMLSelectElement | null): string[] =>
  Array.from(sel?.options ?? [], (o) => o.value).filter((v) => v !== "");

function type(box: HTMLInputElement | null, v: string): void {
  if (box === null) throw new Error("no such box");
  box.value = v;
  box.dispatchEvent(new Event("input"));
}

function choose(sel: HTMLSelectElement | null, v: string): void {
  if (sel === null) throw new Error("no such select");
  expect(Array.from(sel.options, (o) => o.value)).toContain(v);
  sel.value = v;
  sel.dispatchEvent(new Event("input"));
  sel.dispatchEvent(new Event("change"));
}

interface Fill { id?: string; place?: string; choice?: string; state?: string; current?: string; max?: string }

function fill(c: Console, a: string, f: Fill): void {
  if (f.id !== undefined) type(adder(c, a).id, f.id);
  if (f.place !== undefined) choose(adder(c, a).place, f.place);
  if (f.choice !== undefined) choose(adder(c, a).chooser, f.choice);
  if (f.state !== undefined) type(adder(c, a).state, f.state);
  if (f.current !== undefined) type(adder(c, a).current, f.current);
  if (f.max !== undefined) type(adder(c, a).max, f.max);
}

async function pressAdd(c: Console, a: string): Promise<void> {
  const add = adder(c, a).add;
  if (add === null) throw new Error("no Add");
  add.click();
  await settle();
}

const additions = (sent: ClientCommand[]): AddReference[] =>
  sent.flatMap((x) => (x.command.case === "addReference" ? [x.command.value] : []));

const plain = (v: AddReference) => ({
  actorId: v.actorId,
  referenceId: v.referenceId,
  reference: { entryId: v.reference?.entryId, place: v.reference?.place, state: v.reference?.state },
  resources: Object.fromEntries(Object.entries(v.resources).map(([k, r]) => [k, { current: r.current, max: r.max }])),
});

const typedIn = (c: Console, a: string) => {
  const f = adder(c, a);
  return {
    id: f.id?.value, place: f.place?.value, choice: f.chooser?.value,
    current: f.current?.value, max: f.max?.value,
  };
};

beforeEach(() => {
  document.body.innerHTML = "";
});

// VTT-1140
test("qaCA: the chooser offers the catalogue's entries for an entry place and every ability for a place that holds abilities, following the place", () => {
  const t = table();
  const c = consoleOver(t.st);
  choose(adder(c, t.a).place, "mike");
  expect(offered(adder(c, t.a).chooser)).toEqual(["echo", "delta"]);
  choose(adder(c, t.a).place, "november");
  expect([...offered(adder(c, t.a).chooser)].sort()).toEqual(["golf", "hotel", "india", "juliet"]);
  choose(adder(c, t.a).place, "kilo");
  expect(offered(adder(c, t.a).chooser)).toEqual(["echo", "delta"]);
  choose(adder(c, t.a).place, "november");
  expect(offered(adder(c, t.a).chooser)).not.toContain("echo");
  expect(offered(adder(c, t.a).chooser)).not.toContain("delta");
});

// VTT-1140
test("qaCA: a place that holds abilities offers them in the window's list order, each by its name", () => {
  const t = table();
  const c = consoleOver(t.st);
  choose(adder(c, t.a).place, "november");
  const opts = Array.from(adder(c, t.a).chooser?.options ?? [], (o) => [o.value, o.textContent])
    .filter(([v]) => v !== "");
  expect(opts).toEqual([
    ["hotel", "Hotel Ward"], ["golf", "Golf Strike"], ["juliet", "Juliet Flare"], ["india", "India Step"],
  ]);
});

// VTT-1140
test("qaCA: every ability of the list is offered, one the sheet already holds by reference included", () => {
  const t = table();
  const held = actor(t.a, "Wren", { romeo: { current: 2, max: 4 } },
    { "n-golf": { entryId: "golf", place: "november", state: "" } });
  t.st.Actors[t.a] = held;
  const c = consoleOver(t.st);
  choose(adder(c, t.a).place, "november");
  expect([...offered(adder(c, t.a).chooser)].sort()).toEqual(["golf", "hotel", "india", "juliet"]);
});

// VTT-1139
test("qaCA: the value fields show exactly while the chosen ability spends a resource that sheet lacks, following each choice", () => {
  const t = table();
  const c = consoleOver(t.st);
  const fields = (a: string) => [shown(adder(c, a).current), shown(adder(c, a).max)];
  expect(fields(t.a)).toEqual([false, false]);
  choose(adder(c, t.a).place, "november");
  expect(fields(t.a)).toEqual([false, false]);
  choose(adder(c, t.a).chooser, "golf");
  expect(fields(t.a)).toEqual([true, true]);
  choose(adder(c, t.a).chooser, "india");
  expect(fields(t.a)).toEqual([false, false]);
  choose(adder(c, t.a).chooser, "juliet");
  expect(fields(t.a)).toEqual([false, false]);
  choose(adder(c, t.a).chooser, "hotel");
  expect(fields(t.a)).toEqual([true, true]);
  choose(adder(c, t.b).place, "november");
  choose(adder(c, t.b).chooser, "golf");
  expect(fields(t.b)).toEqual([false, false]);
  choose(adder(c, t.b).chooser, "juliet");
  expect(fields(t.b)).toEqual([true, true]);
});

// VTT-1139
test("qaCA: an entry place shows no value fields, and moving the place off abilities hides them", () => {
  const t = table();
  const c = consoleOver(t.st);
  choose(adder(c, t.a).place, "mike");
  choose(adder(c, t.a).chooser, "echo");
  expect([shown(adder(c, t.a).current), shown(adder(c, t.a).max)]).toEqual([false, false]);
  choose(adder(c, t.a).place, "november");
  choose(adder(c, t.a).chooser, "golf");
  expect([shown(adder(c, t.a).current), shown(adder(c, t.a).max)]).toEqual([true, true]);
  choose(adder(c, t.a).place, "kilo");
  expect([shown(adder(c, t.a).current), shown(adder(c, t.a).max)]).toEqual([false, false]);
});

// VTT-1139
test("qaCA: a repaint keeps the chosen place and ability, the fields shown and what was typed in them", () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { place: "november", choice: "golf", current: "7", max: "9" });
  const again = consoleOver(t.st);
  expect(typedIn(again, t.a)).toEqual({ id: "", place: "november", choice: "golf", current: "7", max: "9" });
  expect([shown(adder(again, t.a).current), shown(adder(again, t.a).max)]).toEqual([true, true]);
});

// VTT-1159
test("qaCA: the value fields are named by the resource's display name, else its key, following the choice", () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { place: "november", choice: "golf" });
  expect(naming(adder(c, t.a).current)).toContain("Quebec Wells");
  expect(naming(adder(c, t.a).max)).toContain("Quebec Wells");
  choose(adder(c, t.a).chooser, "hotel");
  expect(naming(adder(c, t.a).current)).toContain("tango");
  expect(naming(adder(c, t.a).max)).toContain("tango");
  expect(naming(adder(c, t.a).current)).not.toContain("Quebec");
  expect(naming(adder(c, t.a).max)).not.toContain("Quebec");
});

// VTT-1159
test("qaCA: a number property under the resource's key gives it no display name: its fields are named by the key", () => {
  const t = table();
  const props: Property[] = [...PROPERTIES, { key: "tango", type: "number", name: "Tango Count", description: "" }];
  const c = consoleOver(t.st, { properties: props });
  fill(c, t.a, { place: "november", choice: "hotel" });
  expect(naming(adder(c, t.a).current)).toContain("tango");
  expect(naming(adder(c, t.a).current)).not.toContain("Tango Count");
  expect(naming(adder(c, t.a).max)).not.toContain("Tango Count");
});

// VTT-1139
test("qaCA: an addition sends the reference and the spent resource at the typed current and max", async () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { id: "n-golf", place: "november", choice: "golf", state: "lima", current: "7", max: "9" });
  await pressAdd(c, t.a);
  expect(c.notices).toEqual([]);
  expect(c.sent).toHaveLength(1);
  expect(additions(c.sent).map(plain)).toEqual([{
    actorId: t.a, referenceId: "n-golf",
    reference: { entryId: "golf", place: "november", state: "lima" },
    resources: { quebec: { current: 7, max: 9 } },
  }]);
});

// VTT-1139
test("qaCA: a max left empty is sent as none, and a current of 0 is a value", async () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { id: "n-hotel", place: "november", choice: "hotel", current: "0", max: "" });
  await pressAdd(c, t.a);
  expect(c.notices).toEqual([]);
  expect(additions(c.sent).map((v) => plain(v).resources)).toEqual([{ tango: { current: 0, max: 0 } }]);
});

// VTT-1139
test("qaCA: after a change of choice the addition carries the new choice's resource and not the earlier one's", async () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { id: "n-hotel", place: "november", choice: "golf", current: "7", max: "9" });
  fill(c, t.a, { choice: "hotel", current: "3", max: "11" });
  await pressAdd(c, t.a);
  expect(additions(c.sent).map(plain)).toEqual([{
    actorId: t.a, referenceId: "n-hotel",
    reference: { entryId: "hotel", place: "november", state: "" },
    resources: { tango: { current: 3, max: 11 } },
  }]);
});

// VTT-1139
test("qaCA: the sheet decides the fields: another actor holding the resource adds that ability with none", async () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.b, { id: "n-golf", place: "november", choice: "golf" });
  await pressAdd(c, t.b);
  expect(c.notices).toEqual([]);
  expect(additions(c.sent).map((v) => [v.actorId, v.reference?.entryId, Object.keys(v.resources)]))
    .toEqual([[t.b, "golf", []]]);
});

// VTT-1160
test("qaCA: an at-will choice carries no resources, though an invalid value was typed for an earlier choice", async () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { id: "n-india", place: "november", choice: "golf", current: "abc", max: "2.5" });
  choose(adder(c, t.a).chooser, "india");
  await pressAdd(c, t.a);
  expect(c.notices).toEqual([]);
  expect(additions(c.sent).map(plain)).toEqual([{
    actorId: t.a, referenceId: "n-india",
    reference: { entryId: "india", place: "november", state: "" },
    resources: {},
  }]);
});

// VTT-1160
test("qaCA: a choice whose resource the sheet holds carries no resources, though values were typed for an earlier choice", async () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { id: "n-juliet", place: "november", choice: "hotel", current: "5", max: "8" });
  choose(adder(c, t.a).chooser, "juliet");
  await pressAdd(c, t.a);
  expect(c.notices).toEqual([]);
  expect(additions(c.sent).map((v) => [v.reference?.entryId, plain(v).resources])).toEqual([["juliet", {}]]);
});

// VTT-1160
test("qaCA: an entry chosen after an ability carries no resources, though values were typed for the ability", async () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { id: "m-echo", place: "november", choice: "golf", current: "5", max: "8" });
  choose(adder(c, t.a).place, "mike");
  choose(adder(c, t.a).chooser, "echo");
  await pressAdd(c, t.a);
  expect(c.notices).toEqual([]);
  expect(additions(c.sent).map((v) => [v.reference?.entryId, v.reference?.place, plain(v).resources]))
    .toEqual([["echo", "mike", {}]]);
});

// VTT-1157
for (const current of ["", "seven", "1.5", "4-"]) {
  test(`qaCA: a current of ${JSON.stringify(current)} is refused before sending, said, and left as typed`, async () => {
    const t = table();
    const c = consoleOver(t.st);
    fill(c, t.a, { id: "n-golf", place: "november", choice: "golf", current, max: "9" });
    await pressAdd(c, t.a);
    expect(c.sent).toEqual([]);
    expect(c.notices).toHaveLength(1);
    const want = { id: "n-golf", place: "november", choice: "golf", current, max: "9" };
    expect(typedIn(c, t.a)).toEqual(want);
    expect(typedIn(consoleOver(t.st), t.a)).toEqual(want);
  });
}

// VTT-1158
for (const max of ["nine", "2.5", "9x"]) {
  test(`qaCA: a max of ${JSON.stringify(max)} is refused before sending, said, and left as typed`, async () => {
    const t = table();
    const c = consoleOver(t.st);
    fill(c, t.a, { id: "n-golf", place: "november", choice: "golf", current: "7", max });
    await pressAdd(c, t.a);
    expect(c.sent).toEqual([]);
    expect(c.notices).toHaveLength(1);
    const want = { id: "n-golf", place: "november", choice: "golf", current: "7", max };
    expect(typedIn(c, t.a)).toEqual(want);
    expect(typedIn(consoleOver(t.st), t.a)).toEqual(want);
  });
}

// VTT-1161
const BOUNDS: { current: string; max: string; sends?: { current: number; max: number } }[] = [
  { current: "2147483647", max: "", sends: { current: 2147483647, max: 0 } },
  { current: "2147483648", max: "" },
  { current: "-2147483648", max: "", sends: { current: -2147483648, max: 0 } },
  { current: "-2147483649", max: "" },
  { current: "6", max: "2147483647", sends: { current: 6, max: 2147483647 } },
  { current: "6", max: "2147483648" },
  { current: "6", max: "-2147483648", sends: { current: 6, max: -2147483648 } },
  { current: "6", max: "-2147483649" },
];

for (const b of BOUNDS) {
  const what = `current ${b.current}, max ${JSON.stringify(b.max)}`;
  test(`qaCA: ${what} is ${b.sends ? "sent" : "refused before sending, said, and left as typed"}`, async () => {
    const t = table();
    const c = consoleOver(t.st);
    fill(c, t.a, { id: "n-golf", place: "november", choice: "golf", current: b.current, max: b.max });
    await pressAdd(c, t.a);
    if (b.sends) {
      expect(c.notices).toEqual([]);
      expect(additions(c.sent).map((v) => plain(v).resources)).toEqual([{ quebec: b.sends }]);
    } else {
      expect(c.sent).toEqual([]);
      expect(c.notices).toHaveLength(1);
      expect(typedIn(c, t.a)).toEqual({ id: "n-golf", place: "november", choice: "golf", current: b.current, max: b.max });
    }
  });
}

// VTT-1157
test("qaCA: a press the value check refuses takes no lock: the corrected press sends one addition", async () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { id: "n-golf", place: "november", choice: "golf", current: "x", max: "" });
  await pressAdd(c, t.a);
  expect(c.sent).toEqual([]);
  type(adder(c, t.a).current, "4");
  await pressAdd(c, t.a);
  expect(additions(c.sent).map((v) => plain(v).resources)).toEqual([{ quebec: { current: 4, max: 0 } }]);
});

// VTT-1140
test("qaCA: a place that holds abilities with no ability chosen sends nothing and says so", async () => {
  const t = table();
  const c = consoleOver(t.st);
  fill(c, t.a, { id: "n-none", place: "november" });
  await pressAdd(c, t.a);
  expect(c.sent).toEqual([]);
  expect(c.notices).toHaveLength(1);
});

// VTT-533 VTT-1074
test("qaCA: an accepted addition clears the fields that fed it and no other actor's or form's", async () => {
  const t = table();
  const c = consoleOver(t.st);
  type(c.now().querySelector<HTMLInputElement>('[data-field="note-key"]'), "kept-note");
  fill(c, t.b, { id: "kept-id", place: "november", choice: "juliet", current: "4", max: "5" });
  fill(c, t.a, { id: "n-golf", place: "november", choice: "golf", state: "lima", current: "7", max: "9" });
  await pressAdd(c, t.a);
  expect(c.sent).toHaveLength(1);
  expect(c.repaints()).toBeGreaterThan(0);
  for (const view of [c, consoleOver(t.st)]) {
    expect(typedIn(view, t.a)).toEqual({ id: "", place: "", choice: "", current: "", max: "" });
    expect(adder(view, t.a).state?.value).toBe("");
    expect([shown(adder(view, t.a).current), shown(adder(view, t.a).max)]).toEqual([false, false]);
    expect(typedIn(view, t.b)).toEqual({ id: "kept-id", place: "november", choice: "juliet", current: "4", max: "5" });
    expect(view.now().querySelector<HTMLInputElement>('[data-field="note-key"]')?.value).toBe("kept-note");
  }
  type(c.now().querySelector<HTMLInputElement>('[data-field="note-key"]'), "");
});

// VTT-517
test("qaCA: an addition the server refuses clears none of the fields that fed it", async () => {
  const t = table();
  const c = consoleOver(t.st, { answer: refused("engine: no") });
  fill(c, t.a, { id: "n-golf", place: "november", choice: "golf", current: "7", max: "9" });
  await pressAdd(c, t.a);
  expect(c.sent).toHaveLength(1);
  const want = { id: "n-golf", place: "november", choice: "golf", current: "7", max: "9" };
  expect(typedIn(c, t.a)).toEqual(want);
  expect(typedIn(consoleOver(t.st), t.a)).toEqual(want);
});

function abilityRefTable() {
  const t = table();
  t.st.Actors[t.a] = actor(t.a, "Wren", { quebec: { current: 1, max: 3 } },
    { "n-golf": { entryId: "golf", place: "november", state: "" } });
  return t;
}

const refLine = (c: Console, a: string, r: string) =>
  adder(c, a).row?.querySelector<HTMLElement>(`[data-reference="${r}"]`) ?? null;

// VTT-1140
test("qaCA: a sheet's reference to an ability is shown on its line, by its id and its place's name", () => {
  const t = abilityRefTable();
  const c = consoleOver(t.st);
  const label = refLine(c, t.a, "n-golf")?.querySelector(".reference-label")?.textContent ?? "";
  expect(label.startsWith("n-golf: ")).toBe(true);
  expect(label.endsWith(" in November Belt")).toBe(true);
});

// VTT-1140
test("qaCA: removing a sheet's reference to an ability asks first, and a no sends nothing", async () => {
  const t = abilityRefTable();
  const c = consoleOver(t.st, { yes: false });
  const line = refLine(c, t.a, "n-golf");
  const label = line?.querySelector(".reference-label")?.textContent ?? "";
  line?.querySelector<HTMLButtonElement>('[data-action="remove-reference"]')?.click();
  await settle();
  expect(c.asked).toEqual([`Remove ${label} from Wren? Its id and state go with it.`]);
  expect(c.sent).toEqual([]);
});

// VTT-1140
test("qaCA: removing a sheet's reference to an ability on a yes sends one removal naming the actor and the reference", async () => {
  const t = abilityRefTable();
  const c = consoleOver(t.st, { yes: true });
  refLine(c, t.a, "n-golf")?.querySelector<HTMLButtonElement>('[data-action="remove-reference"]')?.click();
  await settle();
  expect(c.asked).toHaveLength(1);
  expect(c.sent.map((x) => x.command.case === "removeReference"
    ? [x.command.value.actorId, x.command.value.referenceId] : [x.command.case])).toEqual([[t.a, "n-golf"]]);
});

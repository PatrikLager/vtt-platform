import "./support/dom"; // see that module: registers once, keeps real fetch

import { test, expect, beforeEach } from "bun:test";
import {
  newState, type Actor, type Reference, type Resource, type State,
} from "../src/state";
import type { Ability, PlaceDef, Property } from "../src/metadata";
import { renderDMConsole } from "../src/view/dm";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import type {
  AddReference, ClientCommand, CommandResult,
} from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ok, refused, settle } from "./support/answers";

const spends = (resource: string, cost: number): Ability["usage"] =>
  ({ kind: "resource", resource, cost });

const ABILITIES: Ability[] = [
  { id: "hotel", name: "Hotel Ward", maxTargets: 1, usage: spends("romeo", 2) },
  { id: "juliet", name: "Juliet Flare", maxTargets: 1, usage: { kind: "atWill" } },
  { id: "golf", name: "Golf Strike", maxTargets: 1, usage: spends("quebec", 1) },
];

// Warning: romeo is declared only as a number, which names no resource.
const PROPERTIES: Property[] = [
  { key: "quebec", type: "resource", name: "Quebec Wells", description: "" },
  { key: "romeo", type: "number", name: "Romeo Count", description: "" },
];

const place = (key: string, name: string, abilities: boolean): PlaceDef => ({
  key, name, description: "", forms: [], abilities, copies: !abilities, states: [],
});

const PLACES: PlaceDef[] = [
  place("november", "November Belt", true),
  place("mike", "Mike Rack", false),
];

const actor = (actorId: string, name: string,
  resources: Record<string, Resource>,
  references: Record<string, Reference> = {}): Actor => ({
  actorId, name, moduleId: "", attributes: {}, resources,
  categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "", kind: ActorKind.PARTY_MEMBER, references,
});

// Warning: drafts and locks outlive a test; give each test's actors unused ids.
let run = 0;

// Warning: which resource each actor holds decides which value fields show.
function table(): { st: State; x: string; y: string; z: string } {
  run++;
  const [x, y, z] = [`qa-cr${run}-x`, `qa-cr${run}-y`, `qa-cr${run}-z`];
  const st = newState();
  st.Actors[x] = actor(x, "Odile", { romeo: { current: 2, max: 5 } });
  st.Actors[y] = actor(y, "Pell", { quebec: { current: 1, max: 3 } },
    { "ref-y": { entryId: "juliet", place: "november", state: "" } });
  st.Actors[z] = actor(z, "Sorrel", {});
  return { st, x, y, z };
}

interface Opts {
  answer?: CommandResult;
  properties?: readonly Property[] | undefined;
}

// Warning: rerender and notify redraw the console, as paint does in app.ts.
function consoleOver(st: State, o: Opts = {}) {
  const sent: ClientCommand[] = [];
  const notices: string[] = [];
  let repaints = 0;
  let node: HTMLElement = document.createElement("div");
  const repaint = () => {
    const next = draw();
    node.replaceWith(next);
    node = next;
  };
  const draw = (): HTMLElement => renderDMConsole({
    st, participants: [], adventures: [], maps: [], abilities: ABILITIES,
    properties: "properties" in o ? o.properties : PROPERTIES,
    catalogue: [], places: PLACES,
    guideFor: async () => null, joinLink: null, roster: null, origin: "",
    refreshSharing: () => {},
    send: async (c) => {
      sent.push(c);
      return o.answer ?? ok();
    },
    rerender: () => {
      repaints++;
      repaint();
    },
    notify: (m) => {
      notices.push(m);
      repaint();
    },
    confirm: () => false,
    doorsArmed: false, toggleDoors: () => {},
  });
  node = draw();
  document.body.appendChild(node);
  return { now: () => node, sent, notices, repaints: () => repaints, repaint };
}

type Console = ReturnType<typeof consoleOver>;

function adder(c: Console, a: string) {
  const row = c.now().querySelector<HTMLElement>(
    `.reference-actor[data-actor="${a}"]`);
  const pick = <T extends Element>(sel: string): T | null =>
    row?.querySelector<T>(sel) ?? null;
  return {
    row,
    id: pick<HTMLInputElement>(`[data-field="add-reference-id:${a}"]`),
    place: pick<HTMLSelectElement>("select.add-reference-place"),
    chooser: pick<HTMLSelectElement>("select.add-reference-entry"),
    state: pick<HTMLInputElement>(`[data-field="add-reference-state:${a}"]`),
    current: pick<HTMLInputElement>(`[data-field="add-reference-current:${a}"]`),
    max: pick<HTMLInputElement>(`[data-field="add-reference-max:${a}"]`),
    add: pick<HTMLButtonElement>('[data-action="add-reference"]'),
  };
}

function shown(el: Element | null): boolean {
  for (let e: Element | null = el; e !== null; e = e.parentElement) {
    if (!(e instanceof HTMLElement)) continue;
    if (e.hidden || e.style.display === "none") return false;
  }
  return el !== null;
}

const ORDER = ["id", "place", "chooser", "state", "current", "max", "add"] as const;

function drawnOrder(c: Console, a: string) {
  const f = adder(c, a);
  const all = Array.from(f.row?.querySelectorAll("*") ?? []);
  const at = (e: Element | null) => (e === null ? -1 : all.indexOf(e));
  const order: string[] = ORDER.filter((k) => at(f[k]) >= 0)
    .sort((p, q) => at(f[p]) - at(f[q]));
  const lines = Array.from(f.row?.querySelectorAll(".reference-row") ?? []);
  const ends = lines.map((l) => at(l) + l.querySelectorAll("*").length);
  const lastLine = Math.max(-1, ...ends);
  return { order, afterLines: at(f.id) > lastLine };
}

function labelOf(box: HTMLInputElement | null) {
  const label = box?.closest("label") ?? null;
  let before = "";
  let after = "";
  let past = false;
  const walk = (n: Node): void => {
    if (n === box) {
      past = true;
      return;
    }
    if (n.nodeType === 3) {
      if (past) after += n.textContent ?? "";
      else before += n.textContent ?? "";
    }
    Array.from(n.childNodes).forEach(walk);
  };
  if (label !== null) walk(label);
  return {
    before, after, shown: shown(label),
    cls: label?.classList.contains("reference-resource") ?? false,
    placeholder: box?.getAttribute("placeholder") ?? "",
  };
}

function expectLabelled(c: Console, a: string, resource: string): void {
  const f = adder(c, a);
  for (const [box, word] of [[f.current, "now"], [f.max, "max"]] as const) {
    expect(shown(box)).toBe(true);
    expect(labelOf(box)).toEqual({
      before: `${resource} ${word}`, after: "", shown: true, cls: true,
      placeholder: "",
    });
  }
}

function expectNoValueField(c: Console, a: string): void {
  const f = adder(c, a);
  expect([shown(f.current), shown(f.max)]).toEqual([false, false]);
  const labels = Array.from(f.row?.querySelectorAll(".reference-resource") ?? []);
  expect(labels.filter((l) => shown(l)).map((l) => l.textContent)).toEqual([]);
}

const options = (s: HTMLSelectElement | null) =>
  Array.from(s?.options ?? [], (o) => [o.value, o.textContent]);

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

interface Fill {
  id?: string; place?: string; choice?: string; state?: string;
  current?: string; max?: string;
}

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
  reference: {
    entryId: v.reference?.entryId, place: v.reference?.place,
    state: v.reference?.state,
  },
  resources: Object.fromEntries(Object.entries(v.resources)
    .map(([k, r]) => [k, { current: r.current, max: r.max }])),
});

const typedIn = (c: Console, a: string) => {
  const f = adder(c, a);
  return {
    id: f.id?.value, place: f.place?.value, choice: f.chooser?.value,
    state: f.state?.value, current: f.current?.value, max: f.max?.value,
  };
};

beforeEach(() => {
  document.body.innerHTML = "";
});

const valuesOf = (c: Console, a: string) =>
  [adder(c, a).current?.value, adder(c, a).max?.value];

const inOrder = { order: [...ORDER], afterLines: true };

// VTT-1165
test("qaCR: each actor's addition row draws id, place, chooser, state, the two "
  + "values and Add in that order, after its reference lines", () => {
  const { st, x, y, z } = table();
  const c = consoleOver(st);
  const rows = Array.from(c.now().querySelectorAll(".reference-actor"),
    (r) => r.getAttribute("data-actor"));
  expect(rows).toEqual([x, y, z]);
  expect(adder(c, y).row?.querySelectorAll(".reference-row").length).toBe(1);
  for (const a of [x, y, z]) expect(drawnOrder(c, a)).toEqual(inOrder);
  fill(c, x, { place: "mike" });
  fill(c, y, { place: "november", choice: "hotel" });
  fill(c, z, { place: "november", choice: "golf" });
  for (const a of [x, y, z]) expect(drawnOrder(c, a)).toEqual(inOrder);
  c.repaint();
  for (const a of [x, y, z]) expect(drawnOrder(c, a)).toEqual(inOrder);
});

// VTT-1165, VTT-1140
test("qaCR: the place chooser offers 'choose a place' and the window's places, "
  + "named, and fills the chooser drawn after it", () => {
  const { st, x, z } = table();
  const c = consoleOver(st);
  for (const a of [x, z]) {
    expect(options(adder(c, a).place)).toEqual([
      ["", "choose a place"], ["november", "November Belt"], ["mike", "Mike Rack"],
    ]);
    expect(options(adder(c, a).chooser)).toEqual([["", "choose an entry"]]);
  }
  fill(c, z, { place: "november" });
  expect(options(adder(c, z).chooser)).toEqual([
    ["", "choose an ability"], ["hotel", "Hotel Ward"],
    ["juliet", "Juliet Flare"], ["golf", "Golf Strike"],
  ]);
  expect(options(adder(c, x).chooser)).toEqual([["", "choose an entry"]]);
  fill(c, z, { place: "mike" });
  expect(options(adder(c, z).chooser)).toEqual([["", "choose an entry"]]);
});

// VTT-1159, VTT-1139
test("qaCR: a shown value field is labelled before its box by the resource's "
  + "display name else its key, then now or max, per actor", () => {
  const { st, x, y, z } = table();
  const c = consoleOver(st);
  fill(c, x, { place: "november", choice: "golf" });
  fill(c, y, { place: "november", choice: "hotel" });
  fill(c, z, { place: "november", choice: "golf" });
  expectLabelled(c, x, "Quebec Wells");
  expectLabelled(c, y, "romeo");
  expectLabelled(c, z, "Quebec Wells");
  fill(c, z, { choice: "hotel" });
  expectLabelled(c, z, "romeo");
  expectLabelled(c, x, "Quebec Wells");
});

// VTT-1159, VTT-816
test("qaCR: a resource property names the label; a number property or no "
  + "properties leaves the key", () => {
  const named: Property[] = [...PROPERTIES.slice(0, 1),
    { key: "romeo", type: "resource", name: "Romeo Sparks", description: "" }];
  const one = table();
  const withName = consoleOver(one.st, { properties: named });
  fill(withName, one.z, { place: "november", choice: "hotel" });
  expectLabelled(withName, one.z, "Romeo Sparks");
  fill(withName, one.y, { place: "november", choice: "hotel" });
  expectLabelled(withName, one.y, "Romeo Sparks");
  document.body.innerHTML = "";
  const two = table();
  const bare = consoleOver(two.st, { properties: undefined });
  fill(bare, two.z, { place: "november", choice: "golf" });
  expectLabelled(bare, two.z, "quebec");
  fill(bare, two.y, { place: "november", choice: "hotel" });
  expectLabelled(bare, two.y, "romeo");
  document.body.innerHTML = "";
  const three = table();
  const other = consoleOver(three.st, { properties: PROPERTIES.slice(1) });
  fill(other, three.z, { place: "november", choice: "golf" });
  expectLabelled(other, three.z, "quebec");
});

// VTT-1159
test("qaCR: a label stays shown and unchanged while its box is typed in, and "
  + "neither box has a placeholder", () => {
  const { st, x, z } = table();
  const c = consoleOver(st);
  fill(c, z, { place: "november", choice: "golf" });
  fill(c, x, { place: "november", choice: "golf" });
  for (const v of ["-", "-1", "-12", "Quebec", ""]) {
    type(adder(c, z).current, v);
    expect(adder(c, z).current?.value).toBe(v);
    expectLabelled(c, z, "Quebec Wells");
  }
  for (const v of ["7", "70", " 70 "]) {
    type(adder(c, z).max, v);
    expect(adder(c, z).max?.value).toBe(v);
    expectLabelled(c, z, "Quebec Wells");
  }
  expectLabelled(c, x, "Quebec Wells");
  expect(c.repaints()).toBe(0);
});

// VTT-1159
test("qaCR: after a repaint the labels read the same and stay shown, and the "
  + "boxes keep what was typed", async () => {
  const { st, y, z } = table();
  const c = consoleOver(st);
  fill(c, z, { place: "november", choice: "golf", current: "-12", max: "70" });
  fill(c, y, { place: "november", choice: "hotel", current: "4" });
  c.repaint();
  expectLabelled(c, z, "Quebec Wells");
  expectLabelled(c, y, "romeo");
  expect(valuesOf(c, z)).toEqual(["-12", "70"]);
  expect(valuesOf(c, y)).toEqual(["4", ""]);
  await pressAdd(c, z);
  expect(c.sent).toEqual([]);
  expect(c.notices.length).toBe(1);
  expectLabelled(c, z, "Quebec Wells");
  expectLabelled(c, y, "romeo");
  expect(valuesOf(c, z)).toEqual(["-12", "70"]);
});

// VTT-1159, VTT-1139
test("qaCR: the labels follow a change to an ability spending another "
  + "resource, without a repaint", () => {
  const { st, z } = table();
  const c = consoleOver(st);
  const drawn = c.now();
  fill(c, z, { place: "november", choice: "golf" });
  expectLabelled(c, z, "Quebec Wells");
  fill(c, z, { choice: "hotel" });
  expectLabelled(c, z, "romeo");
  fill(c, z, { choice: "golf" });
  expectLabelled(c, z, "Quebec Wells");
  fill(c, z, { choice: "juliet" });
  expectNoValueField(c, z);
  fill(c, z, { choice: "hotel" });
  expectLabelled(c, z, "romeo");
  expect([c.now() === drawn, c.repaints(), c.notices]).toEqual([true, 0, []]);
});

// VTT-1139, VTT-1159
test("qaCR: no value field or label shows for an entry place, no choice, a "
  + "free ability or a resource the sheet holds", () => {
  const { st, x, y, z } = table();
  const c = consoleOver(st);
  for (const a of [x, y, z]) expectNoValueField(c, a);
  fill(c, z, { place: "mike" });
  fill(c, x, { place: "november", choice: "hotel" });
  fill(c, y, { place: "november", choice: "golf" });
  for (const a of [x, y, z]) expectNoValueField(c, a);
  fill(c, z, { place: "november" });
  expectNoValueField(c, z);
  fill(c, z, { choice: "juliet" });
  expectNoValueField(c, z);
  fill(c, z, { choice: "golf" });
  expectLabelled(c, z, "Quebec Wells");
  fill(c, z, { place: "mike" });
  expectNoValueField(c, z);
  c.repaint();
  for (const a of [x, y, z]) expectNoValueField(c, a);
});

// VTT-1139
test("qaCR: Add sends the chosen ability's resource by its key at the current "
  + "and max typed, an empty max as none", async () => {
  const { st, y, z } = table();
  const c = consoleOver(st);
  fill(c, z, { id: " ref-z1 ", place: "november", choice: "golf" });
  fill(c, z, { current: " 3 ", max: " 8 " });
  await pressAdd(c, z);
  fill(c, y, { id: "ref-y2", place: "november", choice: "hotel" });
  fill(c, y, { current: "-4", max: "" });
  await pressAdd(c, y);
  expect(additions(c.sent).map(plain)).toEqual([
    {
      actorId: z, referenceId: "ref-z1",
      reference: { entryId: "golf", place: "november", state: "" },
      resources: { quebec: { current: 3, max: 8 } },
    },
    {
      actorId: y, referenceId: "ref-y2",
      reference: { entryId: "hotel", place: "november", state: "" },
      resources: { romeo: { current: -4, max: 0 } },
    },
  ]);
});

// VTT-1160
test("qaCR: with no value field shown, Add carries no resources, whatever was "
  + "typed for an earlier choice", async () => {
  const { st, x, z } = table();
  const c = consoleOver(st);
  fill(c, z, { id: "ref-z3", place: "november", choice: "golf" });
  fill(c, z, { current: "3", max: "8" });
  fill(c, z, { choice: "juliet" });
  await pressAdd(c, z);
  fill(c, x, { id: "ref-x3", place: "november", choice: "golf" });
  fill(c, x, { current: "6", max: "9" });
  fill(c, x, { choice: "hotel" });
  await pressAdd(c, x);
  expect(additions(c.sent).map(plain)).toEqual([
    {
      actorId: z, referenceId: "ref-z3",
      reference: { entryId: "juliet", place: "november", state: "" },
      resources: {},
    },
    {
      actorId: x, referenceId: "ref-x3",
      reference: { entryId: "hotel", place: "november", state: "" },
      resources: {},
    },
  ]);
});

// VTT-1139, VTT-1160
test("qaCR: after a change to an ability spending another resource, Add sends "
  + "that resource alone", async () => {
  const { st, z } = table();
  const c = consoleOver(st);
  fill(c, z, { id: "ref-z4", place: "november", choice: "golf" });
  fill(c, z, { current: "3", max: "8" });
  fill(c, z, { choice: "hotel", current: "5", max: "" });
  await pressAdd(c, z);
  expect(additions(c.sent).map((v) => plain(v).resources))
    .toEqual([{ romeo: { current: 5, max: 0 } }]);
});

// VTT-517
test("qaCR: a refused addition keeps the id, the choices and both values, live "
  + "and after a repaint", async () => {
  const { st, x, y } = table();
  const c = consoleOver(st, { answer: refused("the table says no") });
  const typed = {
    id: "ref-x4", place: "november", choice: "golf", state: " ",
    current: "4", max: "9",
  };
  fill(c, x, typed);
  fill(c, y, { place: "november", choice: "hotel", current: "2" });
  await pressAdd(c, x);
  expect(additions(c.sent).length).toBe(1);
  expect(typedIn(c, x)).toEqual(typed);
  c.repaint();
  expect(typedIn(c, x)).toEqual(typed);
  expectLabelled(c, x, "Quebec Wells");
  expect(valuesOf(c, y)).toEqual(["2", ""]);
});

// VTT-533
test("qaCR: an accepted addition draws the row anew, both value fields empty, "
  + "whether or not they fed it", async () => {
  const { st, x, z } = table();
  const c = consoleOver(st);
  fill(c, z, { id: "ref-z5", place: "november", choice: "golf" });
  fill(c, z, { current: "2", max: "6" });
  await pressAdd(c, z);
  fill(c, x, { id: "ref-x5", place: "november", choice: "golf" });
  fill(c, x, { current: "7", max: "9" });
  fill(c, x, { choice: "hotel" });
  await pressAdd(c, x);
  expect(additions(c.sent).map((v) => Object.keys(v.resources)))
    .toEqual([["quebec"], []]);
  expect(c.repaints()).toBe(2);
  const blank = { id: "", place: "", choice: "", state: "", current: "", max: "" };
  for (const a of [x, z]) {
    expect(typedIn(c, a)).toEqual(blank);
    expectNoValueField(c, a);
    fill(c, a, { place: "november", choice: "golf" });
    expect(valuesOf(c, a)).toEqual(["", ""]);
    expectLabelled(c, a, "Quebec Wells");
  }
});

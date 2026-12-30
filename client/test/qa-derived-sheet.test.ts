import "./support/dom";
import { afterEach, expect, test } from "bun:test";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import type { DerivedValue, Me, Property, SheetPage } from "../src/metadata";
import { sheetFor, type ShownPage, type ShownValue } from "../src/player";
import { newState, type Actor } from "../src/state";
import { renderPlayerPanel, type PlayerUIState } from "../src/view/player";
import { ok } from "./support/answers";

const HELD = { str: 3 };
const POOLS = { hp: { current: 4, max: 9 } };

function actor(o: Partial<Actor> = {}): Actor {
  return {
    actorId: "a1", name: "Ann", moduleId: "", attributes: { ...HELD },
    resources: { ...POOLS }, controllerId: "p1", controllerIds: ["p1"],
    kind: ActorKind.PARTY_MEMBER, references: {}, teamId: "", categories: {}, perValue: {}, ...o,
  };
}

const prop = (
  key: string, type: Property["type"], name: string, description: string,
): Property => ({ key, type, name, description });

const STR = prop("str", "number", "Strength", "melee");
const HP = prop("hp", "resource", "Health", "life");
const AC = prop("ac", "derived", "Armour", "how hard to hit");
const PLAIN: Property[] = [STR, HP];
const PROPS: Property[] = [STR, AC, HP];

// Parts in an order that is neither by name nor by value, either way.
const PARTS = [
  { name: "Mid", value: 5 }, { name: "Zed", value: -7 }, { name: "Alpha", value: 2 },
];
const ZERO: DerivedValue = { key: "ac", total: 0, parts: PARTS };
const TWELVE: DerivedValue = {
  key: "ac", total: 12,
  parts: [
    { name: "Mid", value: 6 }, { name: "Zed", value: 1 },
    { name: "Alpha", value: 5 },
  ],
};
const ABSENT: [string, DerivedValue][] = [
  ["missing", { key: "ac", why: "missing", missing: "dex" }],
  ["no maximum", { key: "ac", why: "missing", missing: "hp", noMaximum: true }],
  ["fault", { key: "ac", why: "fault", fault: "division by zero" }],
];

const page = (name: string, values: string[]): SheetPage[] =>
  [{ name: "P", sections: [{ name, kind: "values", values }] }];

function model(
  a: Actor, props: Property[] | undefined, sheet: SheetPage[] | undefined,
  derived?: readonly DerivedValue[],
): ShownPage[] {
  return sheetFor(a, [], [], props, [], sheet, [], [], derived);
}

function valuesOf(pages: ShownPage[], name: string): ShownValue[] {
  for (const s of pages[0]?.sections ?? []) {
    if (s.name === name && s.kind === "values") return s.values;
  }
  return [];
}

const sectionNames = (pages: ShownPage[]): string[] =>
  (pages[0]?.sections ?? []).map((s) => s.name);

interface Drawn {
  props?: Property[] | undefined;
  sheet?: SheetPage[] | undefined;
  derived?: readonly DerivedValue[] | undefined;
  role?: Me["role"];
  actor?: Actor;
}

function draw(d: Drawn): HTMLElement {
  const st = newState();
  const a = d.actor ?? actor();
  st.Actors[a.actorId] = a;
  const ui: PlayerUIState = {
    selectedActorId: a.actorId, selectedAbilityId: "", doorsArmed: false,
  };
  const me: Me = { participantId: "p1", name: "P", role: d.role ?? "player" };
  const chips = {
    actors: [{ actorId: a.actorId, name: a.name }], onSwitch: () => {},
  };
  return renderPlayerPanel(
    st, me, [], ui, async () => ok(), () => {}, chips, undefined,
    d.props, { sheet: d.sheet }, d.derived,
  );
}

interface Group {
  name: string;
  nodes: Element[];
}

function groups(el: HTMLElement): Group[] {
  const out: Group[] = [];
  const sheet = el.querySelector(".sheet");
  if (!sheet) return out;
  for (const c of Array.from(sheet.children)) {
    if (c.tagName === "H3") out.push({ name: c.textContent ?? "", nodes: [] });
    else out[out.length - 1]?.nodes.push(c);
  }
  return out;
}

const group = (el: HTMLElement, name: string): Group | undefined =>
  groups(el).find((g) => g.name === name);
const textOf = (g: Group | undefined): string =>
  (g?.nodes ?? []).map((n) => n.textContent ?? "").join("\n");
const sheetHTML = (el: HTMLElement): string =>
  el.querySelector(".sheet")?.outerHTML ?? "";
const numbers = (s: string): string[] =>
  (s.match(/[-−]?\d+/g) ?? []).map((n) => n.replace("−", "-"));

function inOrder(text: string, words: string[]): boolean {
  let at = 0;
  for (const w of words) {
    const i = text.indexOf(w, at);
    if (i < 0) return false;
    at = i + w.length;
  }
  return true;
}

function titled(g: Group | undefined, title: string): Element[] {
  const found: Element[] = [];
  for (const n of g?.nodes ?? []) {
    for (const e of [n, ...Array.from(n.querySelectorAll("*"))]) {
      if (e.getAttribute("title") === title) found.push(e);
    }
  }
  return found;
}

function every(g: Group | undefined): Element[] {
  const found: Element[] = [];
  for (const n of g?.nodes ?? []) {
    found.push(n, ...Array.from(n.querySelectorAll("*")));
  }
  return found;
}

const leaves = (g: Group | undefined): Element[] =>
  every(g).filter((e) => e.matches(".value"));

function isSubsequence(part: string[], whole: string[]): boolean {
  let i = 0;
  for (const w of whole) if (i < part.length && w === part[i]) i++;
  return i === part.length;
}

afterEach(() => {
  document.body.innerHTML = "";
});

// VTT-1194
test("qaDV: the model shows a derived value's name, total and parts", () => {
  const vs = valuesOf(model(actor(), PROPS, page("S", ["ac"]), [ZERO]), "S");
  expect(vs).toHaveLength(1);
  const v = vs[0]!;
  expect(v.key).toBe("ac");
  expect(v.name).toBe("Armour");
  expect(v.title).toBe("how hard to hit");
  expect(v.text).toBe("0");
  expect((v.parts ?? []).map((p) => p.name)).toEqual(["Mid", "Zed", "Alpha"]);
  expect(numbers((v.parts ?? []).map((p) => p.text).join(" ")))
    .toEqual(["5", "-7", "2"]);
});

// VTT-1194
test("qaDV: the model writes a total that is not zero as itself", () => {
  const vs = valuesOf(model(actor(), PROPS, page("S", ["ac"]), [TWELVE]), "S");
  expect(vs.map((v) => v.text)).toEqual(["12"]);
  expect(numbers((vs[0]?.parts ?? []).map((p) => p.text).join(" ")))
    .toEqual(["6", "1", "5"]);
});

// VTT-1194
test("qaDV: the model keeps the section's order around a derived value", () => {
  const sheet = page("S", ["hp", "ac", "str"]);
  const vs = valuesOf(model(actor(), PROPS, sheet, [ZERO]), "S");
  expect(vs.map((v) => v.key)).toEqual(["hp", "ac", "str"]);
  expect(vs.map((v) => v.text)).toEqual(["4/9", "0", "3"]);
});

// VTT-1194
test("qaDV: the model picks the answer for the key the section names", () => {
  const other = prop("init", "derived", "Initiative", "who goes first");
  const answers: DerivedValue[] = [
    { key: "init", total: 31, parts: [{ name: "Wits", value: 31 }] }, TWELVE,
  ];
  const props = [...PROPS, other];
  const vs = valuesOf(model(actor(), props, page("S", ["ac"]), answers), "S");
  expect(vs.map((v) => [v.key, v.name, v.text])).toEqual([["ac", "Armour", "12"]]);
  const two = page("S", ["init", "ac"]);
  const both = valuesOf(model(actor(), props, two, answers), "S");
  expect(both.map((v) => [v.key, v.text])).toEqual([["init", "31"], ["ac", "12"]]);
});

// VTT-1194
test("qaDV: a declared sheet draws no derived value no section names", () => {
  const pages = model(actor(), PROPS, page("S", ["str", "hp"]), [TWELVE]);
  expect(valuesOf(pages, "S").map((v) => v.key)).toEqual(["str", "hp"]);
  expect(JSON.stringify(pages)).not.toContain("Armour");
  const named = model(actor(), PROPS, page("S", ["str", "ac", "hp"]), [TWELVE]);
  expect(JSON.stringify(named)).toContain("Armour");
});

// VTT-1217
test("qaDV: the model writes a number and a resource as without derived", () => {
  const plain = valuesOf(model(actor(), PLAIN, page("S", ["str", "hp"])), "S");
  expect(plain).toEqual([
    { key: "str", name: "Strength", text: "3", title: "melee" },
    { key: "hp", name: "Health", text: "4/9", title: "life" },
  ]);
  const mixed = valuesOf(
    model(actor(), PROPS, page("S", ["str", "ac", "hp"]), [ZERO]), "S",
  );
  expect(mixed.filter((v) => v.key !== "ac")).toEqual(plain);
  expect(mixed.map((v) => v.key)).toEqual(["str", "ac", "hp"]);
});

// VTT-1195
test.each(ABSENT)("qaDV: the model shows no value for one absent: %s", (_n, v) => {
  const sheet = page("S", ["str", "ac", "hp"]);
  const plain = valuesOf(model(actor(), PLAIN, page("S", ["str", "hp"])), "S");
  const pages = model(actor(), PROPS, sheet, [v]);
  expect(valuesOf(pages, "S")).toEqual(plain);
  expect(JSON.stringify(pages)).not.toContain("Armour");
  const control = valuesOf(model(actor(), PROPS, sheet, [ZERO]), "S");
  expect(control.map((x) => x.key)).toEqual(["str", "ac", "hp"]);
});

// VTT-1195
test("qaDV: the model shows no value for a property with no answer", () => {
  const sheet = page("S", ["str", "ac", "hp"]);
  const other: DerivedValue = { key: "init", total: 4, parts: [] };
  for (const derived of [undefined, [], [other]]) {
    const pages = model(actor(), PROPS, sheet, derived);
    expect(valuesOf(pages, "S").map((v) => v.key)).toEqual(["str", "hp"]);
    expect(JSON.stringify(pages)).not.toContain("Armour");
  }
  const control = valuesOf(model(actor(), PROPS, sheet, [ZERO]), "S");
  expect(control.map((x) => x.key)).toEqual(["str", "ac", "hp"]);
});

// VTT-1195
test("qaDV: a section holding only an absent derived value is left out", () => {
  const bare = actor({ attributes: {}, resources: {} });
  const sheet = page("Only", ["ac"]);
  for (const [, v] of ABSENT) {
    expect(sectionNames(model(bare, PROPS, sheet, [v]))).toEqual([]);
  }
  expect(sectionNames(model(bare, PROPS, sheet, undefined))).toEqual([]);
  expect(sectionNames(model(bare, PROPS, sheet, [ZERO]))).toEqual(["Only"]);
});

// The ruleset's order mu, gone, zeta, alpha; the answer's another.
const MANY: Property[] = [
  prop("mu", "derived", "Mu Name", "mu desc"),
  STR,
  prop("gone", "derived", "Gone Name", "gone desc"),
  HP,
  prop("zeta", "derived", "Zeta Name", "zeta desc"),
  prop("alpha", "derived", "Alpha Name", "alpha desc"),
];
const one = (key: string, total: number): DerivedValue =>
  ({ key, total, parts: [{ name: "Base", value: total }] });
const SHUFFLED: DerivedValue[] = [
  one("alpha", 19), one("mu", 15),
  { key: "gone", why: "missing", missing: "dex" }, one("zeta", 11),
];

// VTT-1218
test("qaDV: the default page lists held values, then derived by ruleset", () => {
  const a = actor({ attributes: { str: 3, k: 8 } });
  for (const sheet of [undefined, [] as SheetPage[]]) {
    const pages = model(a, MANY, sheet, SHUFFLED);
    expect(pages).toHaveLength(1);
    expect(sectionNames(pages)).toEqual(["Values"]);
    const vs = valuesOf(pages, "Values");
    expect(vs.map((v) => v.key)).toEqual(["str", "hp", "k", "mu", "zeta", "alpha"]);
    expect(vs.map((v) => v.text)).toEqual(["3", "4/9", "8", "15", "11", "19"]);
    expect(vs.slice(3).map((v) => [v.name, v.title])).toEqual([
      ["Mu Name", "mu desc"], ["Zeta Name", "zeta desc"],
      ["Alpha Name", "alpha desc"],
    ]);
    expect(JSON.stringify(pages)).not.toContain("Gone Name");
  }
});

// VTT-1218
test("qaDV: the default page of a sheet holding nothing lists derived alone", () => {
  const bare = actor({ attributes: {}, resources: {} });
  const pages = model(bare, MANY, undefined, SHUFFLED);
  expect(sectionNames(pages)).toEqual(["Values"]);
  expect(valuesOf(pages, "Values").map((v) => v.key))
    .toEqual(["mu", "zeta", "alpha"]);
});

// VTT-1218
test("qaDV: the default page draws no Values section for absent ones alone", () => {
  const bare = actor({ attributes: {}, resources: {} });
  const gone: DerivedValue[] = MANY.filter((p) => p.type === "derived")
    .map((p) => ({ key: p.key, why: "fault", fault: "loop" }));
  expect(sectionNames(model(bare, MANY, undefined, gone))).toEqual([]);
  expect(sectionNames(model(bare, MANY, undefined, undefined))).toEqual([]);
  expect(sectionNames(model(bare, MANY, undefined, SHUFFLED))).toEqual(["Values"]);
});

// VTT-1218
test("qaDV: the default page with no answer lists the held values alone", () => {
  const a = actor({ attributes: { str: 3, k: 8 } });
  const before = valuesOf(model(a, PLAIN, undefined), "Values");
  expect(before.map((v) => `${v.key}:${v.text}`))
    .toEqual(["str:3", "hp:4/9", "k:8"]);
  expect(valuesOf(model(a, MANY, undefined, undefined), "Values")).toEqual(before);
  const withAnswer = valuesOf(model(a, MANY, undefined, SHUFFLED), "Values");
  expect(withAnswer.slice(0, 3)).toEqual(before);
  expect(withAnswer).toHaveLength(6);
});

// VTT-1194
test("qaDV: the panel's row reads name, total and parts as answered", () => {
  const sheet = page("S", ["hp", "ac", "str"]);
  const el = draw({ props: PROPS, sheet, derived: [ZERO] });
  const g = group(el, "S");
  const text = textOf(g);
  expect(inOrder(text, [
    "Health", "4/9", "Armour", "0", "Mid", "5", "Zed", "7", "Alpha", "2",
    "Strength", "3",
  ])).toBe(true);
  expect(numbers(text)).toEqual(["4", "9", "0", "5", "-7", "2", "3"]);
});

// VTT-1194
test("qaDV: the panel's row is titled by the property's description", () => {
  const sheet = page("S", ["str", "ac", "hp"]);
  const el = draw({ props: PROPS, sheet, derived: [TWELVE] });
  const hits = titled(group(el, "S"), "how hard to hit");
  expect(hits.length).toBeGreaterThan(0);
  expect(hits.some((e) => (e.textContent ?? "").includes("Armour"))).toBe(true);
  const untitled = [STR, prop("ac", "derived", "Armour", ""), HP];
  const bare = draw({ props: untitled, sheet, derived: [TWELVE] });
  expect(titled(group(bare, "S"), "how hard to hit")).toEqual([]);
  expect(textOf(group(bare, "S"))).toContain("Armour");
});

// VTT-1194
test("qaDV: the panel draws a total of zero as 0 and one of twelve as 12", () => {
  const sheet = page("S", ["ac"]);
  const zero = textOf(group(draw({ props: PROPS, sheet, derived: [ZERO] }), "S"));
  expect(numbers(zero)).toEqual(["0", "5", "-7", "2"]);
  const drawn = draw({ props: PROPS, sheet, derived: [TWELVE] });
  const twelve = textOf(group(drawn, "S"));
  expect(numbers(twelve)).toEqual(["12", "6", "1", "5"]);
  expect(inOrder(twelve, ["Armour", "12", "Mid", "6", "Zed", "1", "Alpha", "5"]))
    .toBe(true);
});

// VTT-1194
test.each(["dm", "agent"] as const)("qaDV: the row in the panel of: %s", (role) => {
  const a = actor({ controllerId: "", controllerIds: [] });
  const sheet = page("S", ["ac"]);
  const el = draw({ props: PROPS, sheet, derived: [TWELVE], role, actor: a });
  expect(numbers(textOf(group(el, "S")))).toEqual(["12", "6", "1", "5"]);
  const none = draw({ props: PROPS, sheet, role, actor: a });
  expect(group(none, "S")).toBeUndefined();
});

// VTT-1217
test("qaDV: the panel draws a number and a resource as a plain section does", () => {
  const plain = draw({ props: PLAIN, sheet: page("S", ["str", "hp"]) });
  const g = group(plain, "S");
  expect(leaves(g).map((n) => n.textContent)).toEqual(["Strength 3", "Health 4/9"]);
  expect(leaves(g).map((n) => n.getAttribute("title"))).toEqual(["melee", "life"]);
  const mixed = draw({
    props: PROPS, sheet: page("S", ["str", "ac", "hp"]), derived: [ZERO],
  });
  const m = group(mixed, "S");
  const plainHTML = leaves(g).map((n) => n.outerHTML);
  expect(isSubsequence(plainHTML, every(m).map((n) => n.outerHTML))).toBe(true);
  expect(textOf(m)).toContain("Armour");
  const moved = draw({
    props: PROPS, sheet: page("S", ["hp", "ac", "str"]), derived: [ZERO],
  });
  const movedHTML = every(group(moved, "S")).map((n) => n.outerHTML);
  expect(isSubsequence(plainHTML, movedHTML)).toBe(false);
  expect(isSubsequence([...plainHTML].reverse(), movedHTML)).toBe(true);
});

// VTT-1195
test.each(ABSENT)("qaDV: the panel draws nothing for one absent: %s", (_n, v) => {
  const sheet = page("S", ["str", "ac", "hp"]);
  const plain = draw({ props: PLAIN, sheet: page("S", ["str", "hp"]) });
  const el = draw({ props: PROPS, sheet, derived: [v] });
  expect(sheetHTML(el)).toBe(sheetHTML(plain));
  expect(sheetHTML(el)).not.toBe("");
  expect(el.textContent).not.toContain("Armour");
  const control = draw({ props: PROPS, sheet, derived: [ZERO] });
  expect(sheetHTML(control)).not.toBe(sheetHTML(plain));
  expect(textOf(group(control, "S"))).toContain("Armour");
});

// VTT-1195
test("qaDV: the panel draws nothing for a derived property with no answer", () => {
  const sheet = page("S", ["str", "ac", "hp"]);
  const plain = draw({ props: PLAIN, sheet: page("S", ["str", "hp"]) });
  const other: DerivedValue = { key: "init", total: 4, parts: [] };
  for (const derived of [undefined, [], [other]]) {
    const el = draw({ props: PROPS, sheet, derived });
    expect(sheetHTML(el)).toBe(sheetHTML(plain));
    expect(el.textContent).not.toContain("Armour");
  }
  const control = draw({ props: PROPS, sheet, derived: [ZERO] });
  expect(textOf(group(control, "S"))).toContain("Armour");
});

// VTT-1195
test("qaDV: the panel leaves out a section whose only value is absent", () => {
  const bare = actor({ attributes: {}, resources: {} });
  const sheet = page("Only", ["ac"]);
  for (const [, v] of ABSENT) {
    const el = draw({ props: PROPS, sheet, derived: [v], actor: bare });
    expect(groups(el).map((g) => g.name)).toEqual([]);
    expect(el.textContent).not.toContain("Only");
  }
  const control = draw({ props: PROPS, sheet, derived: [ZERO], actor: bare });
  expect(groups(control).map((g) => g.name)).toEqual(["Only"]);
});

// VTT-1218
test("qaDV: the panel's default page draws derived after held, by ruleset", () => {
  const a = actor({ attributes: { str: 3, k: 8 } });
  const el = draw({ props: MANY, derived: SHUFFLED, actor: a });
  expect(groups(el).map((g) => g.name)).toEqual(["Values"]);
  const text = textOf(group(el, "Values"));
  expect(inOrder(text, [
    "Strength", "3", "Health", "4/9", "k", "8", "Mu Name", "15", "Base", "15",
    "Zeta Name", "11", "Base", "11", "Alpha Name", "19", "Base", "19",
  ])).toBe(true);
  expect(numbers(text))
    .toEqual(["3", "4", "9", "8", "15", "15", "11", "11", "19", "19"]);
  expect(text).not.toContain("Gone Name");
  expect(el.querySelectorAll(".tab")).toHaveLength(0);
});

// VTT-1218
test("qaDV: the panel's default page with no answer draws held values", () => {
  const a = actor({ attributes: { str: 3, k: 8 } });
  const plain = draw({ props: PLAIN, actor: a });
  const g = group(plain, "Values");
  expect(leaves(g).map((n) => n.textContent))
    .toEqual(["Strength 3", "Health 4/9", "k 8"]);
  expect(sheetHTML(draw({ props: MANY, actor: a }))).toBe(sheetHTML(plain));
  const answered = draw({ props: MANY, derived: SHUFFLED, actor: a });
  expect(sheetHTML(answered)).not.toBe(sheetHTML(plain));
  const all = every(group(answered, "Values")).map((n) => n.outerHTML);
  expect(isSubsequence(leaves(g).map((n) => n.outerHTML), all)).toBe(true);
});

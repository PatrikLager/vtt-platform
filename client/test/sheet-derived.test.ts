import { test, expect } from "bun:test";
import { sheetFor, type ShownPage } from "../src/player";
import type { Actor } from "../src/state";
import type { DerivedValue, Property, SheetPage } from "../src/metadata";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";

// SPEC-022: the sheet model's rows for a derived property, from one answer of
// /api/derived handed in beside the folded actor.

const actor = (over: Partial<Actor> = {}): Actor => ({
  actorId: "a1", name: "Lera", moduleId: "", controllerId: "", controllerIds: [], kind: ActorKind.PARTY_MEMBER,
  attributes: { alfa: 4, bravo: 2 },
  resources: { tango: { current: 3, max: 9 } },
  references: {},
  teamId: "",
  categories: {},
  perValue: {},
  ...over,
});

const PROPS: Property[] = [
  { key: "victor", type: "derived", name: "Victor", description: "Reads uniform.", parts: [{ name: "Twice", expression: "uniform * 2" }] },
  { key: "tango", type: "resource", name: "Tango", description: "What is left." },
  { key: "uniform", type: "derived", name: "Uniform", description: "Reads the sheet.", parts: [
    { name: "Reserve", expression: "^tango" }, { name: "Base", expression: "alfa" }, { name: "Carried", expression: "sum(mike, quebec)" },
  ] },
  { key: "alfa", type: "number", name: "Alfa", description: "The first." },
  { key: "whiskey", type: "derived", name: "", description: "", parts: [{ name: "Share", expression: "alfa / bravo" }] },
];

const ANSWER: DerivedValue[] = [
  { key: "victor", total: 26, parts: [{ name: "Twice", value: 26 }] },
  { key: "uniform", total: 13, parts: [{ name: "Reserve", value: 9 }, { name: "Base", value: 4 }, { name: "Carried", value: 0 }] },
  { key: "whiskey", total: 2, parts: [{ name: "Share", value: 2 }] },
];

const SHEET: SheetPage[] = [
  { name: "Front", sections: [
    { name: "Worked", kind: "values", values: ["uniform", "alfa", "victor"] },
    { name: "Held", kind: "values", values: ["tango", "bravo"] },
    { name: "Shares", kind: "values", values: ["whiskey"] },
  ] },
];

const page = (derived: readonly DerivedValue[] | undefined, sheet: SheetPage[] | "none" = SHEET, a: Actor = actor(), props = PROPS): ShownPage =>
  sheetFor(a, [], [], props, undefined, sheet === "none" ? undefined : sheet, undefined, undefined, derived)[0]!;

const values = (p: ShownPage, section: string) => {
  const s = p.sections.find((x) => x.name === section);
  return s?.kind === "values" ? s.values : undefined;
};

// VTT-1194
test("sheetFor shows a derived value with its parts in order", () => {
  expect(values(page(ANSWER), "Worked")).toEqual([
    { key: "uniform", name: "Uniform", text: "13", title: "Reads the sheet.", parts: [
      { name: "Reserve", text: "9" }, { name: "Base", text: "4" }, { name: "Carried", text: "0" },
    ] },
    { key: "alfa", name: "Alfa", text: "4", title: "The first." },
    { key: "victor", name: "Victor", text: "26", title: "Reads uniform.", parts: [{ name: "Twice", text: "26" }] },
  ]);
});

// VTT-1194
test("a derived value's parts stand in the answer's order, and a property with no name is named by its key, untitled", () => {
  const unsorted: DerivedValue[] = [
    { key: "whiskey", total: -3, parts: [{ name: "Zed", value: -4 }, { name: "Able", value: 1 }, { name: "Mid", value: 0 }] },
  ];
  expect(values(page(unsorted), "Shares")).toEqual([
    { key: "whiskey", name: "whiskey", text: "-3", title: "", parts: [
      { name: "Zed", text: "-4" }, { name: "Able", text: "1" }, { name: "Mid", text: "0" },
    ] },
  ]);
});

// VTT-1194
test("a derived value whose total is zero is shown as 0", () => {
  const zero: DerivedValue[] = [{ key: "whiskey", total: 0, parts: [{ name: "Share", value: 0 }] }];
  expect(values(page(zero), "Shares")).toEqual([
    { key: "whiskey", name: "whiskey", text: "0", title: "", parts: [{ name: "Share", text: "0" }] },
  ]);
});

// VTT-1195
test("sheetFor leaves out a derived value that is absent", () => {
  const absent: DerivedValue[] = [
    { key: "victor", why: "the sheet holds no \"alfa\"", missing: "alfa" },
    { key: "uniform", why: "the sheet's resource \"tango\" has no maximum", missing: "tango", noMaximum: true },
    { key: "whiskey", why: "part \"Share\" of \"whiskey\": division by zero", fault: "Share" },
  ];
  const p = page(absent);
  expect(p.sections.map((s) => s.name)).toEqual(["Worked", "Held"]);
  expect(values(p, "Worked")).toEqual([{ key: "alfa", name: "Alfa", text: "4", title: "The first." }]);
});

// VTT-1195
test("sheetFor shows no derived value without an answer, or for a key the answer does not hold", () => {
  for (const none of [undefined, [], [ANSWER[2]!]] as const) {
    expect(values(page(none), "Worked")).toEqual([{ key: "alfa", name: "Alfa", text: "4", title: "The first." }]);
  }
});

// VTT-1195
test("an answer's value is drawn only for a key the window's ruleset declares as derived", () => {
  const strays: DerivedValue[] = [
    { key: "alfa", total: 99, parts: [{ name: "Stray", value: 99 }] },
    { key: "zulu", total: 7, parts: [{ name: "Stray", value: 7 }] },
  ];
  const sheet: SheetPage[] = [{ name: "Front", sections: [{ name: "Worked", kind: "values", values: ["alfa", "zulu"] }] }];
  const only = [{ key: "alfa", name: "Alfa", text: "4", title: "The first." }];
  expect(values(page(strays, sheet), "Worked")).toEqual(only);
  expect(values(page(strays, "none"), "Values")).toEqual([
    { key: "tango", name: "Tango", text: "3/9", title: "What is left." },
    ...only,
    { key: "bravo", name: "bravo", text: "2", title: "" },
  ]);
});

// VTT-1217
test("sheetFor shows a number and a resource as before", () => {
  for (const derived of [undefined, ANSWER]) {
    const p = page(derived);
    expect(values(p, "Held")).toEqual([
      { key: "tango", name: "Tango", text: "3/9", title: "What is left." },
      { key: "bravo", name: "bravo", text: "2", title: "" },
    ]);
    expect(values(p, "Worked")!.find((v) => v.key === "alfa")).toEqual({ key: "alfa", name: "Alfa", text: "4", title: "The first." });
  }
  const bare = page(ANSWER, SHEET, actor({ attributes: {}, resources: {} }));
  expect(bare.sections.map((s) => [s.name, values(bare, s.name)!.map((v) => v.key)])).toEqual([
    ["Worked", ["uniform", "victor"]], ["Shares", ["whiskey"]],
  ]);
});

// VTT-1218
test("the default page shows derived values after the held ones", () => {
  const p = page(ANSWER, "none");
  expect(p.sections.map((s) => s.name)).toEqual(["Values"]);
  expect(values(p, "Values")).toEqual([
    { key: "tango", name: "Tango", text: "3/9", title: "What is left." },
    { key: "alfa", name: "Alfa", text: "4", title: "The first." },
    { key: "bravo", name: "bravo", text: "2", title: "" },
    { key: "victor", name: "Victor", text: "26", title: "Reads uniform.", parts: [{ name: "Twice", text: "26" }] },
    { key: "uniform", name: "Uniform", text: "13", title: "Reads the sheet.", parts: [
      { name: "Reserve", text: "9" }, { name: "Base", text: "4" }, { name: "Carried", text: "0" },
    ] },
    { key: "whiskey", name: "whiskey", text: "2", title: "", parts: [{ name: "Share", text: "2" }] },
  ]);
});

// VTT-1218
test("the default page shows derived values in the properties' order, whatever the answer's, and leaves out an absent one", () => {
  const shuffled: DerivedValue[] = [
    ANSWER[2]!, { key: "uniform", why: "the sheet holds no \"alfa\"", missing: "alfa" }, ANSWER[0]!,
  ];
  expect(values(page(shuffled, []), "Values")!.map((v) => v.key)).toEqual(["tango", "alfa", "bravo", "victor", "whiskey"]);
  const bare = page(ANSWER, "none", actor({ attributes: {}, resources: {} }));
  expect(bare.sections.map((s) => [s.name, values(bare, s.name)!.map((v) => v.key)])).toEqual([
    ["Values", ["victor", "uniform", "whiskey"]],
  ]);
  expect(page(undefined, "none", actor({ attributes: {}, resources: {} })).sections).toEqual([]);
});

// VTT-1217 VTT-1218
test("with no sheet declared, a resource held under a derived property's key is shown once, by its key", () => {
  const held = actor({ resources: { victor: { current: 1, max: 2 } } });
  const shown = values(page(undefined, "none", held), "Values")!.filter((v) => v.key === "victor");
  expect(shown).toEqual([{ key: "victor", name: "victor", text: "1/2", title: "" }]);
});

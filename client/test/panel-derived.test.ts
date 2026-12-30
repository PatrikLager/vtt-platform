import "./support/dom";
import { test, expect } from "bun:test";
import { renderPlayerPanel, drawnActor, type PanelLayout, type PlayerUIState, type Switcher } from "../src/view/player";
import { newState, type State } from "../src/state";
import type { DerivedValue, Me, Property, SheetPage } from "../src/metadata";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import { create } from "@bufbuild/protobuf";
import { CommandResultSchema } from "../../contract/gen/ts/vtt/v1/commands_pb";

// SPEC-022: the row the player panel draws for a derived property.

const ME: Me = { participantId: "p-me", name: "Me", role: "player" };
const DM: Me = { participantId: "p-me", name: "Dee", role: "dm" };

function table(): State {
  const st = newState();
  st.Scenes["s1"] = { ID: "s1", Name: "Hall", GridWidth: 6, GridHeight: 4 };
  for (const [id, name, x] of [["a1", "Lera", 1], ["a2", "Bram", 3]] as const) {
    st.Actors[id] = {
      actorId: id, name, moduleId: "", attributes: { alfa: 4 }, resources: { tango: { current: 3, max: 9 } },
      categories: {}, perValue: {}, controllerId: "p-me", controllerIds: ["p-me"], teamId: "", kind: ActorKind.PARTY_MEMBER, references: {},
    };
    st.Tokens[`t-${id}`] = { ID: `t-${id}`, SceneID: "s1", ActorID: id, X: x, Y: 1 };
  }
  return st;
}

const PROPS: Property[] = [
  { key: "alfa", type: "number", name: "Alfa", description: "The first." },
  { key: "tango", type: "resource", name: "Tango", description: "What is left." },
  { key: "uniform", type: "derived", name: "Uniform", description: "Reads the sheet.", parts: [
    { name: "Reserve", expression: "^tango" }, { name: "Base", expression: "alfa" },
  ] },
  { key: "victor", type: "derived", name: "Victor", description: "", parts: [{ name: "Twice", expression: "uniform * 2" }] },
];
const ANSWER: DerivedValue[] = [
  { key: "uniform", total: 13, parts: [{ name: "Reserve", value: 9 }, { name: "Base", value: 4 }] },
  { key: "victor", total: 26, parts: [{ name: "Twice", value: 26 }] },
];
const SHEET: SheetPage[] = [
  { name: "Front", sections: [{ name: "Worked", kind: "values", values: ["tango", "uniform", "alfa", "victor"] }] },
];
const SWITCH: Switcher = { actors: [{ actorId: "a1", name: "Lera" }, { actorId: "a2", name: "Bram" }], onSwitch: () => {} };

function draw(derived: readonly DerivedValue[] | undefined, layout: PanelLayout = { sheet: SHEET }): HTMLElement {
  const ui: PlayerUIState = { selectedActorId: "a1", selectedAbilityId: "", doorsArmed: false };
  return renderPlayerPanel(table(), ME, [], ui, async () => create(CommandResultSchema, { ok: true }),
    () => {}, SWITCH, undefined, PROPS, layout, derived);
}

/** Each drawn value: its classes, its title, and its own text or its children's classes and texts. */
function rows(node: HTMLElement) {
  return Array.from(node.querySelectorAll(".sheet .values > *"), (v) => ({
    cls: v.className,
    title: v.getAttribute("title"),
    shows: v.children.length === 0 ? v.textContent : Array.from(v.children, (c) => [c.tagName, c.className, c.textContent]),
  }));
}

// VTT-1194 VTT-1217
test("a derived row draws its name and total, each part beneath in order, titled by the description", () => {
  expect(rows(draw(ANSWER))).toEqual([
    { cls: "value", title: "What is left.", shows: "Tango 3/9" },
    { cls: "value derived", title: "Reads the sheet.", shows: [
      ["SPAN", "total", "Uniform 13"], ["SPAN", "part", "Reserve 9"], ["SPAN", "part", "Base 4"],
    ] },
    { cls: "value", title: "The first.", shows: "Alfa 4" },
    { cls: "value derived", title: null, shows: [["SPAN", "total", "Victor 26"], ["SPAN", "part", "Twice 26"]] },
  ]);
});

// VTT-1195
test("an absent derived value, or no answer, draws no row and no empty one", () => {
  const absent: DerivedValue[] = [
    { key: "uniform", why: "the sheet holds no \"alfa\"", missing: "alfa" },
    { key: "victor", why: "part \"Twice\" of \"victor\": division by zero", fault: "Twice" },
  ];
  for (const none of [absent, undefined]) {
    const node = draw(none);
    expect(rows(node)).toEqual([
      { cls: "value", title: "What is left.", shows: "Tango 3/9" },
      { cls: "value", title: "The first.", shows: "Alfa 4" },
    ]);
    expect(node.querySelectorAll(".derived, .total, .part")).toHaveLength(0);
  }
});

// VTT-1218
test("with no sheet declared the panel draws derived rows after the held values", () => {
  const node = draw(ANSWER, {});
  expect(Array.from(node.querySelectorAll(".sheet h3"), (h) => h.textContent)).toEqual(["Values"]);
  expect(rows(node).map((r) => [r.cls, typeof r.shows === "string" ? r.shows : r.shows![0]![2]])).toEqual([
    ["value", "Alfa 4"], ["value", "Tango 3/9"], ["value derived", "Uniform 13"], ["value derived", "Victor 26"],
  ]);
});

test("drawnActor is the selected actor, else the first the panel lists, else none", () => {
  const st = table();
  const ui = (selectedActorId: string): PlayerUIState => ({ selectedActorId, selectedAbilityId: "", doorsArmed: false });
  expect(drawnActor(st, ME, ui("a2"), SWITCH)).toBe("a2");
  expect(drawnActor(st, ME, ui(""), { actors: [{ actorId: "a2", name: "Bram" }], onSwitch: () => {} })).toBe("a2");
  expect(drawnActor(st, ME, ui("a2"), { actors: [], onSwitch: () => {} })).toBe("");
  expect(drawnActor(st, DM, ui(""))).toBe("a1");
  expect(drawnActor(st, DM, ui("a2"))).toBe("a2");
  expect(drawnActor(st, { ...DM, participantId: "p-other" }, ui("a2"))).toBe("");
});

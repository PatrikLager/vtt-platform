import "./support/dom";

import { test, expect } from "bun:test";
import { create, fromJson } from "@bufbuild/protobuf";
import { ActorKind, EnvelopeSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import { CommandResultSchema } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { fold } from "../src/fold";
import { FoldError, newState, type Actor, type State } from "../src/state";
import type { Ability, ChartDef, DerivedValue, Me, Property, SheetPage } from "../src/metadata";
import { renderPlayerPanel, type PanelLayout, type PlayerUIState } from "../src/view/player";
import { describe as describeEvent, renderSpectator, useBreakdown } from "../src/view/spectator";
import { namer } from "../src/view/naming";

// SPEC-022: what a window shows of a category, of a number written per value
// of one, and of a lookup; and SPEC-018: what the fold refuses of the first two.

const ME: Me = { participantId: "p-me", name: "Me", role: "player" };

function actor(id: string, name: string, kind: ActorKind, over: Partial<Actor> = {}): Actor {
  return {
    actorId: id, name, moduleId: "", attributes: {}, resources: {}, references: {}, teamId: "",
    categories: {}, perValue: {}, controllerId: "", controllerIds: [], kind, ...over,
  };
}

// Lera holds a value golf lists, one hotel does not list, and a category and
// a number per value the ruleset does not declare. Of romeo she holds no
// number for mike, and one for zulu, which golf does not list.
function table(): State {
  const st = newState();
  st.Actors["act-lera"] = actor("act-lera", "Lera", ActorKind.PARTY_MEMBER, {
    controllerId: "p-me", controllerIds: ["p-me"],
    attributes: { alfa: 4 },
    categories: { india: "lima", hotel: "zulu", golf: "alfa" },
    perValue: { sierra: { bravo: 1, alfa: 3 }, romeo: { zulu: 9, alfa: 5, kilo: 0 } },
  });
  st.Actors["act-gob"] = actor("act-gob", "Goblin Cutter", ActorKind.NON_PARTY);
  return st;
}

// Keep golf's values out of key order, or a sort passes for the ruleset's order.
const PROPS: Property[] = [
  { key: "alfa", type: "number", name: "Alfa", description: "The first." },
  { key: "uniform", type: "derived", name: "Uniform", description: "", parts: [{ name: "Base", expression: "alfa" }] },
  { key: "romeo", type: "number", name: "Romeo", description: "A number for each standing.", per: "golf" },
  { key: "hotel", type: "category", name: "Hotel", description: "", ordered: false, values: [{ key: "lima", name: "Lima" }] },
  {
    key: "golf", type: "category", name: "Golf", description: "How it stands.", ordered: true,
    values: [{ key: "kilo", name: "Kilo" }, { key: "mike", name: "Mike" }, { key: "alfa", name: "Alfa" }],
  },
];
const ANSWER: DerivedValue[] = [{ key: "uniform", total: 4, parts: [{ name: "Base", value: 4 }] }];

function sheet(...values: string[]): PanelLayout {
  const pages: SheetPage[] = [{ name: "Front", sections: [{ name: "Held", kind: "values", values }] }];
  return { sheet: pages };
}

function draw(layout: PanelLayout, properties: Property[] = PROPS): HTMLElement {
  const ui: PlayerUIState = { selectedActorId: "act-lera", selectedAbilityId: "", doorsArmed: false };
  return renderPlayerPanel(table(), ME, [], ui, async () => create(CommandResultSchema, { ok: true }),
    () => {}, undefined, undefined, properties, layout, ANSWER);
}

/** Each drawn value: its class, its title, and its own text or its children's classes and texts. */
function rows(node: HTMLElement) {
  return Array.from(node.querySelectorAll(".sheet .values > *"), (v) => ({
    cls: v.className,
    title: v.getAttribute("title"),
    shows: v.children.length === 0 ? v.textContent : Array.from(v.children, (c) => [c.className, c.textContent]),
  }));
}

const GOLF = { cls: "value", title: "How it stands.", shows: "Golf Alfa" };
const HOTEL = { cls: "value", title: null, shows: "Hotel zulu" };
const INDIA = { cls: "value", title: null, shows: "india lima" };
const ROMEO = {
  cls: "value derived", title: "A number for each standing.",
  shows: [["total", "Romeo"], ["part", "Kilo 0"], ["part", "Alfa 5"], ["part", "zulu 9"]],
};
const SIERRA = { cls: "value derived", title: null, shows: [["total", "sierra"], ["part", "alfa 3"], ["part", "bravo 1"]] };

// VTT-1426
test("a category is shown by the name of its value", () => {
  expect(rows(draw(sheet("golf", "alfa", "hotel", "india", "kilo")))).toEqual([
    GOLF, { cls: "value", title: "The first.", shows: "Alfa 4" }, HOTEL, INDIA,
  ]);
  expect(rows(draw(sheet("golf", "hotel"), []))).toEqual([
    { cls: "value", title: null, shows: "golf alfa" }, { cls: "value", title: null, shows: "hotel zulu" },
  ]);
});

// VTT-1426
test("a number per value is shown beside each value's name", () => {
  expect(rows(draw(sheet("sierra", "romeo")))).toEqual([SIERRA, ROMEO]);
  expect(rows(draw(sheet("romeo"), []))).toEqual([{
    cls: "value derived", title: null, shows: [["total", "romeo"], ["part", "alfa 5"], ["part", "kilo 0"], ["part", "zulu 9"]],
  }]);
});

// VTT-1426
test("with no sheet declared, categories and numbers per value follow the numbers", () => {
  expect(rows(draw({}))).toEqual([
    { cls: "value", title: "The first.", shows: "Alfa 4" },
    HOTEL, GOLF, INDIA, ROMEO, SIERRA,
    { cls: "value derived", title: null, shows: [["total", "Uniform 4"], ["part", "Base 4"]] },
  ]);
});

const ABILITIES: Ability[] = [{ id: "volley", name: "Volley", range: 3, maxTargets: 1, usage: { kind: "atWill" } }];
const CHARTS: ChartDef[] = [{ id: "tiering", name: "Tiering", description: "What a mark comes to." }];

// A use as protojson sends it, which omits a zero and an empty word: one
// lookup in a lap whose answer holds a number of 0, and one outside a lap,
// of a chart the window's ruleset does not list, by a number key of 0.
function used(): Envelope {
  return fromJson(EnvelopeSchema, {
    sequence: "4",
    abilityUsed: {
      actorId: "act-lera", abilityId: "volley", targetIds: ["act-gob"],
      rolls: [{
        expression: "1d20 + @item.romeo[~target.golf]", results: [9], sides: [20], total: 17, targetId: "act-gob",
        operands: [
          { scope: "SCOPE_ITEM", kind: "KIND_NUMBER", key: "romeo", value: 8, word: "kilo" },
          { scope: "SCOPE_TARGET", kind: "KIND_CATEGORY", key: "golf", word: "kilo" },
        ],
      }],
      lookups: [
        {
          chart: "tiering", word: "high", targetId: "act-gob",
          keys: [
            { name: "mark", number: 17, operands: [{ key: "shove", value: 17 }] },
            {
              name: "side", word: "kilo",
              operands: [{ scope: "SCOPE_TARGET", kind: "KIND_CATEGORY", key: "golf", word: "kilo" }],
            },
          ],
          numbers: [{ name: "extra", value: 8 }, { name: "spare" }],
        },
        { chart: "banding", keys: [{ name: "mark" }], numbers: [{ name: "extra", value: 2 }] },
      ],
      compared: [{ expression: "(@target.alfa)", total: 12, targetId: "act-gob" }],
      outcomes: [{ targetId: "act-gob", result: "high", total: 17 }],
    },
  } as never);
}

const ROLL = " | Goblin Cutter: 1d20 + @item.romeo[~target.golf] = 17 [d20 9; @item.romeo[kilo] 8; ~target.golf kilo]";
const COMPARED = " | vs Goblin Cutter: (@target.alfa) = 12";

// VTT-1427
test("a lookup is shown with its chart and its answer", () => {
  const e = used();
  const line = "Lera used Volley on Goblin Cutter: high, rolled 17";
  const lookups = " | Goblin Cutter: Tiering: mark 17, side kilo = high, extra 8, spare 0 | banding: mark 0 = extra 2";
  const root = document.createElement("div");
  renderSpectator(root, table(), [e], "connected", { dm: true, ticker: true, abilities: ABILITIES, charts: CHARTS });
  expect(root.querySelector(".ticker .tick")?.textContent).toBe(line + ROLL + lookups + COMPARED);

  const unlisted = namer(table(), [e], true, ABILITIES);
  expect(describeEvent(e, unlisted)).toBe(line);
  if (e.payload.case !== "abilityUsed") throw new Error("fixture: not a use");
  expect(useBreakdown(e.payload.value, unlisted)).toBe(ROLL
    + " | Goblin Cutter: tiering: mark 17, side kilo = high, extra 8, spare 0 | banding: mark 0 = extra 2" + COMPARED);
});

test("an operand says the value a category held and the value a number was read for", () => {
  const e = used();
  if (e.payload.case !== "abilityUsed") throw new Error("fixture: not a use");
  expect(useBreakdown(e.payload.value, namer(table(), [e], true, ABILITIES))).toStartWith(ROLL);
});

function env(seq: number, payload: Record<string, unknown>): Envelope {
  return fromJson(EnvelopeSchema, {
    eventId: `evt-${seq}`, sequence: String(seq), sessionId: "sess-1", actorRole: "dm", participantId: "p-dm", ...payload,
  } as never);
}

const started = env(1, { sessionStarted: { name: "S" } });
const added = (held: Record<string, unknown>) => [started, env(2, { actorAdded: { actor: { actorId: "a1", ...held } } })];

// VTT-1421
test("the fold bounds a category's key and word", () => {
  // 64 two-byte characters are 128 bytes, and 65 are 130 bytes in 65 characters.
  const fits = "é".repeat(64);
  const over = "é".repeat(65);
  const st = fold(added({
    categories: { [fits]: fits, golf: "alfa" },
    perValue: { [fits]: { numbers: { [fits]: 1 } }, romeo: { numbers: { bravo: 5, alfa: 0 } }, sierra: {} },
  }));
  expect(st.Actors["a1"]!.categories).toEqual({ [fits]: fits, golf: "alfa" });
  expect(st.Actors["a1"]!.perValue).toEqual({ [fits]: { [fits]: 1 }, romeo: { bravo: 5, alfa: 0 }, sierra: {} });

  const refused: [string, (word: string) => Record<string, unknown>][] = [
    ["category name", (w) => ({ categories: { [w]: "alfa" } })],
    ["category value", (w) => ({ categories: { golf: w } })],
    ["per-value name", (w) => ({ perValue: { [w]: { numbers: { alfa: 1 } } } })],
    ["per-value word", (w) => ({ perValue: { romeo: { numbers: { alfa: 1 } }, sierra: { numbers: { [w]: 1 } } } })],
  ];
  for (const [what, holding] of refused) {
    expect(() => fold(added(holding("")))).toThrow(new FoldError(`${what} is shorter than 1 bytes`));
    expect(() => fold(added(holding(over)))).toThrow(new FoldError(`${what} exceeds 128 bytes`));
  }
  // The four are judged in internal/engine's order.
  expect(() => fold(added({ categories: { "": "" }, perValue: { "": { numbers: { "": 1 } } }, attributes: { "": 1 } })))
    .toThrow(new FoldError("attribute name is shorter than 1 bytes"));
  expect(() => fold(added({ categories: { "": "" }, perValue: { "": { numbers: { "": 1 } } } })))
    .toThrow(new FoldError("category name is shorter than 1 bytes"));
  expect(() => fold(added({ categories: { golf: "" }, perValue: { "": { numbers: { "": 1 } } } })))
    .toThrow(new FoldError("category value is shorter than 1 bytes"));
  expect(() => fold(added({ perValue: { "": { numbers: { "": 1 } } } })))
    .toThrow(new FoldError("per-value name is shorter than 1 bytes"));
});

import "./support/dom";

import { expect, test } from "bun:test";
import { create } from "@bufbuild/protobuf";
import {
  AbilityUsedSchema, AbilityUsed_Operand_Kind as Kind, AbilityUsed_Operand_Scope as Scope,
  ActorKind, EnvelopeSchema, type AbilityUsed, type Envelope,
} from "../../contract/gen/ts/vtt/v1/events_pb";
import type { Ability, CatalogueEntry, PlaceDef, Property } from "../src/metadata";
import { newState, type Actor, type State } from "../src/state";
import { namer } from "../src/view/naming";
import { describe, renderSpectator, useBreakdown } from "../src/view/spectator";

const ABILITIES: Ability[] = [
  { id: "victor", name: "Victor Strike", maxTargets: 2, usage: { kind: "atWill" } },
];
const PROPERTIES: Property[] = [
  { key: "delta", type: "derived", name: "Delta Sum", description: "" },
  { key: "golf", type: "number", name: "Golf Count", description: "" },
  { key: "echo", type: "resource", name: "Echo Pool", description: "" },
  { key: "bravo", type: "number", name: "Bravo Mark", description: "" },
  { key: "hotel", type: "number", name: "Hotel Wall", description: "" },
];
const CATALOGUE: CatalogueEntry[] = [
  { id: "tango", name: "Tango Blade", description: "", categories: {}, perValue: {}, form: "gear", values: {} },
];
const PLACES: PlaceDef[] = [
  { key: "held", name: "Held", description: "", forms: ["gear"], abilities: false, copies: true, states: [] },
];

function actor(actorId: string, name: string, kind: ActorKind): Actor {
  return {
    actorId, name, moduleId: "", attributes: {}, resources: {}, categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "", kind,
    references: {},
  };
}

function world(): State {
  const st = newState();
  st.Scenes["s"] = { ID: "s", Name: "S", GridWidth: 9, GridHeight: 9 };
  const add = (a: Actor, x: number) => {
    st.Actors[a.actorId] = a;
    st.Tokens[`t-${a.actorId}`] = { ID: `t-${a.actorId}`, SceneID: "s", ActorID: a.actorId, X: x, Y: 1 };
  };
  add(actor("ay", "Yara", ActorKind.PARTY_MEMBER), 1);
  add(actor("az", "Zed", ActorKind.NON_PARTY), 2);
  add(actor("ao", "Osk", ActorKind.NON_PARTY), 3);
  return st;
}

/** A use by Yara on Zed and Osk through the Tango Blade: no number repeats, none is part of another. */
function use(): AbilityUsed {
  const casterReads = [
    {
      scope: Scope.CASTER, kind: Kind.NUMBER, key: "delta", value: 151,
      parts: [{ name: "Kilo", value: 113 }, { name: "Lima", value: 38 }],
    },
    { scope: Scope.ITEM, kind: Kind.NUMBER, key: "golf", value: 47 },
    { scope: Scope.CASTER, kind: Kind.CURRENT, key: "echo", value: 53 },
  ];
  // KEEP the expressions free of every size and key below: the panel may
  // write an expression's text, and a size or key found there would not be
  // a die's or an operand's.
  const expression = "roll-text";
  return create(AbilityUsedSchema, {
    actorId: "ay", abilityId: "victor", targetIds: ["az", "ao"],
    outcomeSummary: "victor on az: yes, rolled 311; victor on ao: no, rolled 322",
    outcomes: [
      { targetId: "az", result: "yes", total: 311 },
      { targetId: "ao", result: "no", total: 322 },
    ],
    referenceId: "r-one", entryId: "tango",
    rolls: [
      {
        expression, results: [17, 18], sides: [23, 29], total: 311, targetId: "az",
        operands: [...casterReads, { scope: Scope.TARGET, kind: Kind.NUMBER, key: "bravo", value: 59 }],
      },
      {
        expression, results: [16, 14], sides: [23, 29], total: 322, targetId: "ao",
        operands: [...casterReads, { scope: Scope.TARGET, kind: Kind.NUMBER, key: "bravo", value: 67 }],
      },
    ],
    compared: [
      {
        expression: "compared-text", results: [35], sides: [37], total: 613, targetId: "az",
        operands: [{ scope: Scope.TARGET, kind: Kind.NUMBER, key: "hotel", value: 582 }],
      },
      {
        expression: "compared-text", results: [34], sides: [41], total: 727, targetId: "ao",
        operands: [{ scope: Scope.TARGET, kind: Kind.NUMBER, key: "hotel", value: 693 }],
      },
    ],
  });
}

function envelope(u: AbilityUsed): Envelope {
  return create(EnvelopeSchema, {
    eventId: "e-use", sequence: 7n, sessionId: "sess", payload: { case: "abilityUsed", value: u },
  });
}

const EXTRAS = { abilities: ABILITIES, properties: PROPERTIES, catalogue: CATALOGUE, places: PLACES };

/** The window a DM or an agent has: ViewExtras tells the two apart by nothing. */
function dmWindow(u: AbilityUsed): { root: HTMLElement; line: string } {
  const st = world();
  const log = [envelope(u)];
  const root = document.createElement("div");
  renderSpectator(root, st, log, "open", { ...EXTRAS, ticker: true, dm: true });
  const names = namer(st, log, true, ABILITIES, PROPERTIES, [], CATALOGUE, PLACES);
  return { root, line: describe(log[0]!, names) };
}

/** What the Events panel writes after the use's line. */
function afterTheLine(u: AbilityUsed): string {
  const { root, line } = dmWindow(u);
  const panels = Array.from(root.querySelectorAll("section")).filter(
    (s) => s.querySelector("h2")?.textContent === "Events",
  );
  expect(panels.length).toBe(1);
  const text = panels[0]!.textContent ?? "";
  const at = text.indexOf(line);
  expect(at).toBeGreaterThanOrEqual(0);
  return text.slice(at + line.length);
}

/** Whether text holds n as a whole number, not as digits of a longer one. */
function holds(text: string, n: number): boolean {
  return new RegExp(`(^|[^0-9])${n}([^0-9]|$)`).test(text);
}

/** Every number of the record that the use's own line does not hold. */
const BREAKDOWN_NUMBERS = [17, 18, 16, 14, 23, 29, 151, 113, 38, 47, 53, 59, 67, 613, 727, 35, 34, 37, 41, 582, 693];

// VTT-1249
test("the Events panel names the item after a use's line as the window names an entry", () => {
  expect(afterTheLine(use())).toContain("Tango Blade");
  const none = use();
  none.referenceId = "";
  none.entryId = "";
  const after = afterTheLine(none);
  expect(after).not.toContain("Tango Blade");
  expect(holds(after, 17)).toBe(true);
});

// VTT-1249
test("the Events panel writes each roll's dice with their sizes", () => {
  const after = afterTheLine(use());
  for (const n of [17, 18, 16, 14, 23, 29]) expect(holds(after, n)).toBe(true);
  // A die's value stands nearer its own size than the other die's.
  const nearest = (value: number) => {
    const at = after.indexOf(String(value));
    const gap = (size: number) => {
      let best = Infinity;
      for (let i = after.indexOf(String(size)); i >= 0; i = after.indexOf(String(size), i + 1)) {
        best = Math.min(best, Math.abs(i - at));
      }
      return best;
    };
    return gap(23) < gap(29) ? 23 : 29;
  };
  expect([17, 18, 16, 14].map(nearest)).toEqual([23, 29, 23, 29]);
});

// VTT-1249
test("the Events panel writes each operand by its key with its value, and a derived one's parts", () => {
  const after = afterTheLine(use());
  for (const key of ["delta", "golf", "echo", "bravo"]) expect(after).toContain(key);
  for (const n of [151, 47, 53, 59, 67]) expect(holds(after, n)).toBe(true);
  for (const part of ["Kilo", "Lima"]) expect(after).toContain(part);
  for (const n of [113, 38]) expect(holds(after, n)).toBe(true);
});

// VTT-1249
test("the Events panel writes each target's compared roll with what it was made of", () => {
  const after = afterTheLine(use());
  for (const n of [613, 727, 35, 34, 37, 41, 582, 693]) expect(holds(after, n)).toBe(true);
  expect(after).toContain("hotel");
  // The compared rolls are written per target: Zed's parts stand together,
  // apart from Osk's.
  const zed = [613, 35, 37, 582].map((n) => after.indexOf(String(n)));
  const osk = [727, 34, 41, 693].map((n) => after.indexOf(String(n)));
  expect(Math.max(...zed) < Math.min(...osk) || Math.max(...osk) < Math.min(...zed)).toBe(true);
  const none = use();
  none.compared = [];
  const without = afterTheLine(none);
  for (const n of [613, 727, 35, 34, 37, 41, 582, 693]) expect(holds(without, n)).toBe(false);
  expect(holds(without, 17)).toBe(true);
});

// VTT-1249 VTT-1232
test("the use's own line and the Story hold nothing of the breakdown", () => {
  const { root, line } = dmWindow(use());
  const story = Array.from(root.querySelectorAll("section")).filter(
    (s) => s.querySelector("h2")?.textContent === "Story",
  );
  expect(story.length).toBe(1);
  const told = story[0]!.textContent ?? "";
  expect(told).toContain(line);
  for (const text of [line, told]) {
    for (const n of BREAKDOWN_NUMBERS) expect(holds(text, n)).toBe(false);
    for (const word of ["Tango Blade", "delta", "hotel", "Kilo"]) expect(text).not.toContain(word);
  }
  for (const part of ["Yara", "Victor Strike", "Zed", "Osk", "yes", "no", "311", "322"]) expect(line).toContain(part);
});

// VTT-1249
test("useBreakdown answers what the panel writes after the line", () => {
  const u = use();
  const st = world();
  const names = namer(st, [envelope(u)], true, ABILITIES, PROPERTIES, [], CATALOGUE, PLACES);
  expect(afterTheLine(u)).toBe(useBreakdown(u, names));
});

// VTT-1249: "In a DM's or an agent's window", and of no other.
test("a window that draws no Events panel writes nothing of the breakdown", () => {
  const st = world();
  const root = document.createElement("div");
  renderSpectator(root, st, [envelope(use())], "open", { ...EXTRAS, ticker: false, dm: false });
  const text = Array.from(root.querySelectorAll("section, header, p"))
    .map((n) => n.textContent ?? "").join(" ");
  expect(text).toContain("rolled 311");
  for (const n of BREAKDOWN_NUMBERS) expect(holds(text, n)).toBe(false);
  expect(text).not.toContain("Tango Blade");
});

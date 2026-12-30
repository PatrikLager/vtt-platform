import "./support/dom";

import { test, expect } from "bun:test";
import { create } from "@bufbuild/protobuf";
import {
  AbilityUsedSchema, AbilityUsed_Operand_Kind as Kind, AbilityUsed_Operand_Scope as Scope,
  ActorKind, EnvelopeSchema, type Envelope,
} from "../../contract/gen/ts/vtt/v1/events_pb";
import { describe as describeEvent, renderSpectator, useBreakdown } from "../src/view/spectator";
import { newState, type State } from "../src/state";
import { namer } from "../src/view/naming";
import type { Ability, CatalogueEntry } from "../src/metadata";

const ABILITIES: Ability[] = [
  { id: "echo", name: "Echo", range: 1, maxTargets: 2, usage: { kind: "atWill" } },
];
const CATALOGUE: CatalogueEntry[] = [
  { id: "kilo-blade", name: "Kilo Blade", description: "", categories: {}, perValue: {}, form: "zulu", values: {} },
];

function table(): State {
  const st = newState();
  const actor = (id: string, name: string, kind: ActorKind) => {
    st.Actors[id] = {
      actorId: id, name, moduleId: "", attributes: {}, resources: {},
      categories: {}, perValue: {}, controllerId: "", controllerIds: [], teamId: "", kind, references: {},
    };
  };
  actor("act-lera", "Lera", ActorKind.PARTY_MEMBER);
  actor("act-gob", "Goblin Cutter", ActorKind.NON_PARTY);
  actor("act-rat", "Rat", ActorKind.NON_PARTY);
  return st;
}

// A use through an item on two targets: two sizes of die, an operand of each
// scope and of none, of each kind, one derived operand with parts, and a
// change that rolled nothing.
function whole(): Envelope {
  return create(EnvelopeSchema, {
    sequence: 4n,
    payload: { case: "abilityUsed", value: create(AbilityUsedSchema, {
      actorId: "act-lera", abilityId: "echo", targetIds: ["act-gob", "act-rat"],
      referenceId: "ref-7", entryId: "kilo-blade",
      rolls: [
        {
          expression: "1d20 + @caster.alfa + @item.bravo", results: [9], sides: [20], total: 16,
          targetId: "act-gob",
          operands: [
            {
              scope: Scope.CASTER, kind: Kind.NUMBER, key: "alfa", value: 4,
              parts: [{ name: "base", value: 3 }, { name: "worn", value: 1 }],
            },
            { scope: Scope.ITEM, kind: Kind.NUMBER, key: "bravo", value: 3 },
          ],
        },
        {
          expression: "(2d6 + 1d4 - #target.charlie + @foxtrot)", results: [5, 2, 3], sides: [6, 6, 4], total: 8,
          targetId: "act-gob",
          operands: [
            { scope: Scope.TARGET, kind: Kind.CURRENT, key: "charlie", value: 2 },
            { kind: Kind.NUMBER, key: "foxtrot" },
          ],
        },
        { expression: "(1)", total: 1, targetId: "act-rat" },
      ],
      compared: [
        {
          expression: "^target.delta", total: 15, targetId: "act-gob",
          operands: [{ scope: Scope.TARGET, kind: Kind.MAXIMUM, key: "delta", value: 15 }],
        },
        { expression: "1d8", results: [6], sides: [8], total: 6, targetId: "act-rat" },
      ],
      outcomeSummary: "Echo on act-gob: hit, rolled 16; Echo on act-rat: hit, rolled 16",
      outcomes: [
        { targetId: "act-gob", result: "hit", total: 16 },
        { targetId: "act-rat", result: "hit", total: 16 },
      ],
    }) },
  });
}

const BREAKDOWN =
  " | through Kilo Blade" +
  " | Goblin Cutter: 1d20 + @caster.alfa + @item.bravo = 16" +
  " [d20 9; @caster.alfa 4 (base 3, worn 1); @item.bravo 3]" +
  " | Goblin Cutter: (2d6 + 1d4 - #target.charlie + @foxtrot) = 8" +
  " [d6 5; d6 2; d4 3; #target.charlie 2; @foxtrot 0]" +
  " | Rat: (1) = 1" +
  " | vs Goblin Cutter: ^target.delta = 15 [^target.delta 15]" +
  " | vs Rat: 1d8 = 6 [d8 6]";

function ticks(log: Envelope[], dm: boolean): (string | null)[] {
  const root = document.createElement("div");
  renderSpectator(root, table(), log, "connected", {
    dm, ticker: true, abilities: ABILITIES, catalogue: CATALOGUE,
  });
  return Array.from(root.querySelectorAll(".ticker .tick"), (n) => n.textContent);
}

// VTT-1249
test("the Events panel writes a use's breakdown after its line", () => {
  const dm = true;
  const used = whole();
  const line = describeEvent(used, namer(table(), [used], dm, ABILITIES, undefined, undefined, CATALOGUE));
  expect(line).toBe("Lera used Echo on Goblin Cutter: hit, rolled 16; on Rat: hit, rolled 16");
  const root = document.createElement("div");
  renderSpectator(root, table(), [used], "connected", {
    dm, ticker: true, abilities: ABILITIES, catalogue: CATALOGUE,
  });
  expect(root.querySelector(".ticker .tick")?.textContent).toBe(line + BREAKDOWN);
  expect(root.querySelector(".feed .mechanical")?.textContent).toBe(line);
});

// VTT-1249
test("a use that carries none of the record is written as its line alone", () => {
  const bare = create(EnvelopeSchema, {
    sequence: 5n,
    payload: { case: "abilityUsed", value: create(AbilityUsedSchema, {
      actorId: "act-lera", abilityId: "echo", targetIds: ["act-gob"],
    }) },
  });
  expect(useBreakdown(bare.payload.value as never, namer(table(), [bare], true, ABILITIES))).toBe("");
  expect(ticks([bare], true)).toEqual(["Lera used Echo on Goblin Cutter"]);
});

// VTT-1249
test("an event that is no use is written as its line alone", () => {
  const started = create(EnvelopeSchema, {
    sequence: 1n, payload: { case: "sessionEnded", value: {} },
  });
  expect(ticks([started], true)).toEqual(["session ended"]);
});

// VTT-1249
test("an entry no catalogue names is written by its id, and each target by the window's naming", () => {
  const used = whole();
  const st = table();
  st.Tokens["tok-gob"] = { ID: "tok-gob", SceneID: "s1", ActorID: "act-gob", X: 0, Y: 0, Name: "a hunched goblin" };
  const got = useBreakdown(used.payload.value as never, namer(st, [used], false, ABILITIES));
  expect(got).toStartWith(" | through kilo-blade | a hunched goblin: 1d20");
  expect(got).toContain(" | vs a hunched goblin: ^target.delta = 15");
});

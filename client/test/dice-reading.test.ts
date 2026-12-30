import "./support/dom";

import { test, expect } from "bun:test";
import { create } from "@bufbuild/protobuf";
import {
  AbilityUsedSchema, AbilityUsed_Operand_Kind as Kind, AbilityUsed_Operand_Scope as Scope,
  ActorKind, EnvelopeSchema, type Envelope,
} from "../../contract/gen/ts/vtt/v1/events_pb";
import { describe as describeEvent, renderSpectator } from "../src/view/spectator";
import { newState, type State } from "../src/state";
import { namer } from "../src/view/naming";
import type { Ability } from "../src/metadata";

const ABILITIES: Ability[] = [
  { id: "volley", name: "Volley", range: 3, maxTargets: 1, usage: { kind: "atWill" } },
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
  return st;
}

// A use whose first roll was read three times, against a literal, against one
// operand with parts, and against two, and whose second roll was read by none.
function read(): Envelope {
  return create(EnvelopeSchema, {
    sequence: 4n,
    payload: { case: "abilityUsed", value: create(AbilityUsedSchema, {
      actorId: "act-lera", abilityId: "volley", targetIds: ["act-gob"],
      rolls: [
        {
          expression: "4d6 + @caster.alfa", results: [6, 2, 5, 3], sides: [6, 6, 6, 6], total: 18,
          targetId: "act-gob",
          operands: [{ scope: Scope.CASTER, kind: Kind.NUMBER, key: "alfa", value: 2 }],
          readings: [
            { expression: "count($pool where face at_least 5)", value: 2, targetId: "act-gob" },
            {
              expression: "max($pool where face at_most @caster.alfa)", value: 2,
              operands: [{
                scope: Scope.CASTER, kind: Kind.NUMBER, key: "alfa", value: 2,
                parts: [{ name: "base", value: 1 }, { name: "worn", value: 1 }],
              }],
            },
            {
              expression: "sum($pool where rank at_most #target.charlie - $kilo)", value: 11,
              targetId: "act-gob",
              operands: [
                { scope: Scope.TARGET, kind: Kind.CURRENT, key: "charlie", value: 3 },
                { kind: Kind.NUMBER, key: "kilo", value: 1 },
              ],
            },
          ],
        },
        { expression: "1d4", results: [3], sides: [4], total: 3, targetId: "act-gob" },
        {
          expression: "(1)", total: 1, targetId: "act-gob",
          readings: [{ expression: "count($none)", value: 0 }],
        },
      ],
      outcomeSummary: "Volley on act-gob: soaked, rolled 2",
      outcomes: [{ targetId: "act-gob", result: "soaked", total: 2 }],
    }) },
  });
}

const BREAKDOWN =
  " | Goblin Cutter: 4d6 + @caster.alfa = 18" +
  " [d6 6; d6 2; d6 5; d6 3; @caster.alfa 2]" +
  " {count($pool where face at_least 5) = 2;" +
  " max($pool where face at_most @caster.alfa) = 2 (@caster.alfa 2 (base 1, worn 1));" +
  " sum($pool where rank at_most #target.charlie - $kilo) = 11 (#target.charlie 3, @kilo 1)}" +
  " | Goblin Cutter: 1d4 = 3 [d4 3]" +
  " | Goblin Cutter: (1) = 1 {count($none) = 0}";

// VTT-1400
test("a roll's line says what was read of its dice", () => {
  const used = read();
  const line = describeEvent(used, namer(table(), [used], true, ABILITIES));
  expect(line).toBe("Lera used Volley on Goblin Cutter: soaked, rolled 2");
  const root = document.createElement("div");
  renderSpectator(root, table(), [used], "connected", { dm: true, ticker: true, abilities: ABILITIES });
  expect(root.querySelector(".ticker .tick")?.textContent).toBe(line + BREAKDOWN);
});

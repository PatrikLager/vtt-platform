import { describe as suite, expect, test } from "bun:test";
import { create } from "@bufbuild/protobuf";
import {
  AbilityUsedSchema,
  AbilityUsed_Operand_Kind,
  AbilityUsed_Operand_Scope,
  ActorKind,
  EnvelopeSchema,
  type Envelope,
} from "../../contract/gen/ts/vtt/v1/events_pb";
import { fold } from "../src/fold";
import type { Property } from "../src/metadata";
import { sheetFor, type ShownValue } from "../src/player";
import { namer } from "../src/view/naming";
import { useBreakdown } from "../src/view/spectator";

function added(categories: Record<string, string>, perValue: Record<string, Record<string, number>>): Envelope {
  const per: Record<string, { numbers: Record<string, number> }> = {};
  for (const key of Object.keys(perValue)) {
    per[key] = { numbers: perValue[key]! };
  }
  return create(EnvelopeSchema, {
    sequence: 1n,
    payload: {
      case: "actorAdded",
      value: {
        actor: {
          actorId: "a",
          name: "A",
          kind: ActorKind.PARTY_MEMBER,
          attributes: { golf: 2 },
          categories,
          perValue: per,
        },
      },
    },
  });
}

const properties: Property[] = [
  { key: "golf", type: "number", name: "The Golf", description: "d" },
  {
    key: "quebec",
    type: "category",
    name: "The Quebec",
    description: "d",
    ordered: true,
    values: [
      { key: "zulu", name: "Named Zulu" },
      { key: "mike", name: "Named Mike" },
      { key: "alpha", name: "Named Alpha" },
    ],
  },
  { key: "sierra", type: "number", name: "The Sierra", description: "d", per: "quebec" },
];

suite("QACH categories and charts in the client", () => {
  // VTT-1421
  test("the fold holds an actor's categories and numbers per value", () => {
    const st = fold([added({ quebec: "alpha" }, { sierra: { zulu: 71, mike: 82, alpha: 93 } })]);
    expect(st.Actors["a"]!.categories).toEqual({ quebec: "alpha" });
    expect(st.Actors["a"]!.perValue).toEqual({ sierra: { zulu: 71, mike: 82, alpha: 93 } });
  });

  // VTT-1421
  test("the fold bounds a key and a word at 128 bytes", () => {
    const at = "k".repeat(128);
    const over = "k".repeat(129);
    const wideAt = "é".repeat(64);
    const wideOver = "é".repeat(65);
    const folds: [Record<string, string>, Record<string, Record<string, number>>][] = [
      [{ [at]: at }, {}],
      [{ [wideAt]: wideAt }, {}],
      [{}, { [at]: { [at]: 1 } }],
      [{}, { [wideAt]: { [wideAt]: 1 } }],
    ];
    for (const [categories, perValue] of folds) {
      const st = fold([added(categories, perValue)]);
      expect(st.Actors["a"]!.categories).toEqual(categories);
      expect(st.Actors["a"]!.perValue).toEqual(perValue);
    }
    const refused: [Record<string, string>, Record<string, Record<string, number>>][] = [
      [{ [over]: "w" }, {}],
      [{ golf: over }, {}],
      [{ "": "w" }, {}],
      [{ golf: "" }, {}],
      [{ [wideOver]: "w" }, {}],
      [{ golf: wideOver }, {}],
      [{}, { [over]: { w: 1 } }],
      [{}, { golf: { [over]: 1 } }],
      [{}, { "": { w: 1 } }],
      [{}, { golf: { "": 1 } }],
      [{}, { [wideOver]: { w: 1 } }],
      [{}, { golf: { [wideOver]: 1 } }],
    ];
    for (const [categories, perValue] of refused) {
      expect(() => fold([added(categories, perValue)])).toThrow();
    }
  });

  // VTT-1426
  test("the sheet shows a category by its value's name and each number beside its value's name", () => {
    const st = fold([added({ quebec: "alpha" }, { sierra: { zulu: 71, mike: 82, alpha: 93 } })]);
    const pages = sheetFor(st.Actors["a"]!, [], [], properties, [], undefined);
    const values: ShownValue[] = [];
    for (const page of pages) {
      for (const section of page.sections) {
        if (section.kind === "values") values.push(...section.values);
      }
    }
    const said = (v: ShownValue): string =>
      [v.text, ...(v.parts ?? []).map((p) => `${p.name} ${p.text}`)].join(" ");
    const quebec = values.find((v) => v.key === "quebec");
    expect(quebec).toBeDefined();
    expect(quebec!.name).toBe("The Quebec");
    expect(said(quebec!)).toContain("Named Alpha");
    expect(said(quebec!)).not.toContain("Named Zulu");
    const sierra = values.find((v) => v.key === "sierra");
    expect(sierra).toBeDefined();
    expect(sierra!.name).toBe("The Sierra");
    const text = said(sierra!);
    for (const [name, n] of [["Named Zulu", "71"], ["Named Mike", "82"], ["Named Alpha", "93"]] as const) {
      expect(text).toContain(name);
      expect(text).toContain(n);
      expect(text.indexOf(n)).toBeGreaterThan(text.indexOf(name));
    }
    expect(text.indexOf("Named Zulu")).toBeLessThan(text.indexOf("Named Mike"));
    expect(text.indexOf("Named Mike")).toBeLessThan(text.indexOf("Named Alpha"));
  });

  // VTT-1427
  test("a use's breakdown writes a lookup's chart, its keys' values and its answer", () => {
    const st = fold([added({ quebec: "alpha" }, {})]);
    const used = create(AbilityUsedSchema, {
      actorId: "a",
      abilityId: "m",
      targetIds: ["a"],
      lookups: [
        {
          chart: "shoving",
          word: "sprawled",
          targetId: "a",
          numbers: [{ name: "spilled", value: 4321 }],
          keys: [
            { name: "push", number: 1777 },
            {
              name: "build",
              word: "sturdy",
              operands: [
                {
                  scope: AbilityUsed_Operand_Scope.TARGET,
                  kind: AbilityUsed_Operand_Kind.CATEGORY,
                  key: "build",
                  word: "sturdy",
                },
              ],
            },
          ],
        },
      ],
    });
    const names = namer(st, [], true, [{ id: "m", name: "Em" }], properties, [], undefined, [], [
      { id: "shoving", name: "The Big Chart" },
    ]);
    const text = useBreakdown(used, names);
    for (const want of ["The Big Chart", "1777", "sturdy", "sprawled", "4321"]) {
      expect(text.toLowerCase()).toContain(want.toLowerCase());
    }
    const none = useBreakdown(create(AbilityUsedSchema, { actorId: "a", abilityId: "m", targetIds: ["a"] }), names);
    expect(none).not.toContain("The Big Chart");
  });
});

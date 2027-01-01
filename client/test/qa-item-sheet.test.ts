import "./support/dom";
import { afterEach, describe, expect, test } from "bun:test";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import type { ClientCommand } from "../../contract/gen/ts/vtt/v1/commands_pb";
import type {
  Ability, CatalogueEntry, FormDef, Me, PlaceDef, Property, SheetPage,
} from "../src/metadata";
import { newState, type Reference, type Resource, type State } from "../src/state";
import { renderPlayerPanel, type PanelLayout, type PlayerUIState } from "../src/view/player";
import { ok } from "./support/answers";
import { NOVEMBER } from "./support/held";

// Independent QA of an item's tally on the player's panel: the sheet's own
// line of it, and the buttons of the abilities used through it.

const FORMS: FormDef[] = [
  {
    key: "zulu", name: "Zulu", description: "", properties: [],
    tally: { name: "Drops", description: "What is left." },
  },
  {
    key: "yankee", name: "Yankee", description: "", properties: [],
    tally: { name: "Sparks", description: "What still glows." },
  },
  { key: "xray", name: "Xray", description: "", properties: [] },
];

const entry = (id: string, name: string, form: string): CatalogueEntry => ({
  id, name, form, description: "", values: {}, categories: {}, perValue: {},
});
const CATALOGUE = [
  entry("echo", "Echo Flask", "zulu"), entry("foxtrot", "Foxtrot Flask", "zulu"),
  entry("golf", "Golf Rope", "xray"), entry("hotel", "Hotel Lamp", "yankee"),
];

const PLACES: PlaceDef[] = [
  {
    key: "mike", name: "Mike Rack", description: "", forms: ["zulu", "yankee", "xray"],
    abilities: false, copies: true, states: ["lit", "dim"], othersMayChoose: true,
  },
  {
    key: "kilo", name: "Kilo Hook", description: "", forms: ["zulu", "yankee", "xray"],
    abilities: false, copies: true, states: [], othersMayChoose: false,
  },
  NOVEMBER,
];

const PROPS: Property[] = [
  { key: "romeo", type: "resource", name: "Romeo Reserve", description: "" },
];

const item = (entryId: string, place: string, state: string, tally?: number): Reference =>
  ({ entryId, place, state, ...(tally === undefined ? {} : { tally }) });

const PLAYER: Me = { participantId: "p-1", name: "Pia", role: "player" };

/** Ada with a token, and Kilo one square away to aim at. */
function world(references: Record<string, Reference>, romeo?: Resource): State {
  const st = newState();
  st.Scenes["sc"] = { ID: "sc", Name: "Hall", GridWidth: 6, GridHeight: 6 };
  const add = (actorId: string, name: string, held: Record<string, Reference>, x: number) => {
    st.Actors[actorId] = {
      actorId, name, moduleId: "", attributes: {}, resources: romeo ? { romeo } : {},
      categories: {}, perValue: {}, controllerId: "p-1", controllerIds: ["p-1"],
      teamId: "", kind: ActorKind.PARTY_MEMBER, references: held,
    };
    st.Tokens[`tk-${actorId}`] = { ID: `tk-${actorId}`, SceneID: "sc", ActorID: actorId, X: x, Y: 0 };
  };
  add("ac-ada", "Ada", references, 0);
  add("ac-kilo", "Kilo", {}, 1);
  return st;
}

interface Drawn {
  el: HTMLElement;
  sent: ClientCommand[];
  ui: PlayerUIState;
}

function draw(
  st: State, layout: PanelLayout, abilities: Ability[] = [], me = PLAYER,
  ui: PlayerUIState = { selectedActorId: "ac-ada", selectedAbilityId: "", doorsArmed: false },
): Drawn {
  const sent: ClientCommand[] = [];
  const el = renderPlayerPanel(st, me, abilities, ui, async (c) => {
    sent.push(c);
    return ok();
  }, () => {}, undefined, undefined, PROPS, layout);
  document.body.replaceChildren(el);
  return { el, sent, ui };
}

const WHOLE: PanelLayout = { catalogue: CATALOGUE, places: PLACES, forms: FORMS };
const bag = (...places: string[]): SheetPage[] =>
  [{ name: "All", sections: [{ name: "Bag", kind: "places", places }] }];
const lines = (d: Drawn): string[] =>
  Array.from(d.el.querySelectorAll(".sheet .reference"), (r) => r.textContent ?? "");

afterEach(() => document.body.replaceChildren());

describe("the sheet's line of an item", () => {
  const held = {
    a: item("echo", "mike", "lit", 0),
    b: item("echo", "mike", "", 7),
    c: item("golf", "mike", "dim"),
    d: item("hotel", "kilo", "", 12),
    e: item("golf", "kilo", ""),
  };

  // VTT-1509
  test("place, state, then tally in a section of several places", () => {
    expect(lines(draw(world(held), { ...WHOLE, sheet: bag("mike", "kilo") }))).toEqual([
      "Echo Flask (Mike Rack, lit, Drops 0)", "Echo Flask (Mike Rack, Drops 7)",
      "Golf Rope (Mike Rack, dim)", "Hotel Lamp (Kilo Hook, Sparks 12)", "Golf Rope (Kilo Hook)",
    ]);
  });

  // VTT-1509
  test("a section of one place leaves the place out", () => {
    expect(lines(draw(world(held), { ...WHOLE, sheet: bag("mike") }))).toEqual([
      "Echo Flask (lit, Drops 0)", "Echo Flask (Drops 7)", "Golf Rope (dim)",
    ]);
    expect(lines(draw(world(held), { ...WHOLE, sheet: bag("kilo") }))).toEqual([
      "Hotel Lamp (Sparks 12)", "Golf Rope",
    ]);
  });

  // VTT-1509
  test("with no sheet declared each place's own section shows the tally", () => {
    expect(lines(draw(world(held), WHOLE))).toEqual([
      "Echo Flask (lit, Drops 0)", "Echo Flask (Drops 7)", "Golf Rope (dim)",
      "Hotel Lamp (Sparks 12)", "Golf Rope",
    ]);
  });

  // VTT-1509
  test("with no name known it is the word tally", () => {
    const st = world({ a: item("echo", "mike", "lit", 3) });
    const sheet = bag("mike");
    const nameless = FORMS.map(({ tally: _, ...rest }) => rest);
    for (const forms of [undefined, [], FORMS.slice(1), nameless]) {
      expect(lines(draw(st, { ...WHOLE, forms, sheet }))).toEqual(["Echo Flask (lit, tally 3)"]);
    }
    expect(lines(draw(st, { ...WHOLE, catalogue: [], sheet }))).toEqual(["echo (lit, tally 3)"]);
  });

  // VTT-1509
  test("the largest tally is written whole", () => {
    const st = world({ a: item("echo", "mike", "", 2147483647) });
    expect(lines(draw(st, WHOLE))).toEqual(["Echo Flask (Drops 2147483647)"]);
  });
});

const POUR: Ability = {
  id: "ab-pour", name: "Pour", description: "Tip it out.", range: 2, maxTargets: 1,
  usage: { kind: "tally", cost: 2 }, item: { place: "mike", form: "zulu" },
};
const WAVE: Ability = {
  id: "ab-wave", name: "Wave", range: 2, maxTargets: 1,
  usage: { kind: "atWill" }, item: { place: "mike", form: "zulu" },
};
const HURL: Ability = {
  id: "ab-hurl", name: "Hurl", description: "Away with it.", range: 2, maxTargets: 1,
  usage: { kind: "resource", resource: "romeo", cost: 4 }, item: { place: "mike", form: "zulu" },
};
const COIL: Ability = {
  id: "ab-coil", name: "Coil", range: 2, maxTargets: 1,
  usage: { kind: "atWill" }, item: { place: "mike", form: "xray" },
};
const HUM: Ability = {
  id: "ab-hum", name: "Hum", range: 2, maxTargets: 1, usage: { kind: "atWill" },
};
const ALL = [POUR, WAVE, HURL, COIL, HUM];
const knows = Object.fromEntries(
  ALL.map((a) => [`n-${a.id}`, item(a.id, NOVEMBER.key, "")] as const),
);

/** Each ability button of the sheet: what it reads, its title, whether it is off. */
const offers = (d: Drawn): [string, string, boolean][] =>
  Array.from(d.el.querySelectorAll<HTMLButtonElement>(".sheet button"), (b) =>
    [b.textContent ?? "", b.title, b.disabled]);
const offer = (d: Drawn, label: string): HTMLButtonElement =>
  Array.from(d.el.querySelectorAll<HTMLButtonElement>(".sheet button"))
    .find((b) => b.textContent === label)!;

describe("an ability used through an item", () => {
  // VTT-1509
  for (const role of ["player", "dm", "agent"] as const) {
    test(`the cost and the tally are the button's own item's, ${role}`, () => {
      // The ids put the poorer item between two richer ones.
      const st = world({
        ...knows, r1: item("echo", "mike", "lit", 2), r2: item("foxtrot", "mike", "", 1),
        r3: item("echo", "kilo", "", 99),
      });
      const d = draw(st, WHOLE, [POUR], { ...PLAYER, role });
      expect(offers(d)).toEqual([
        ["Pour — Echo Flask", "Tip it out.\nDrops 2, costs 2", false],
        ["Pour — Foxtrot Flask", "Tip it out.\nDrops 1, costs 2 — not enough", true],
      ]);
    });
  }

  // VTT-1509 VTT-1517
  test("two items of one entry keep their own tallies", () => {
    const st = world({
      ...knows, r1: item("echo", "mike", "", 0), r2: item("echo", "mike", "", 5),
    });
    expect(offers(draw(st, WHOLE, [POUR])).map(([, t, off]) => [t, off])).toEqual([
      ["Tip it out.\nDrops 0, costs 2 — not enough", true],
      ["Tip it out.\nDrops 5, costs 2", false],
    ]);
  });

  // VTT-1517
  test("a disabled one arms nothing, and the other is used through its own item", () => {
    const st = world({
      ...knows, r1: item("echo", "mike", "", 1), r2: item("foxtrot", "mike", "", 2),
    });
    const first = draw(st, WHOLE, [POUR]);
    offer(first, "Pour — Echo Flask").click();
    expect([first.ui.selectedAbilityId, first.sent]).toEqual(["", []]);
    offer(first, "Pour — Foxtrot Flask").click();
    const armed = draw(st, WHOLE, [POUR], PLAYER, first.ui);
    const aims = armed.el.querySelectorAll<HTMLButtonElement>('[data-action="use-ability"]');
    Array.from(aims).find((b) => (b.textContent ?? "").startsWith("Kilo"))!.click();
    const uses = armed.sent.map((c) =>
      c.command.case === "useAbility" ? c.command.value.referenceId : "?");
    expect(uses).toEqual(["r2"]);
  });

  // VTT-1517
  test("a cost equal to the tally can be paid", () => {
    const st = world({ ...knows, r1: item("echo", "mike", "", 2) });
    expect(offers(draw(st, WHOLE, [POUR])))
      .toEqual([["Pour — Echo Flask", "Tip it out.\nDrops 2, costs 2", false]]);
  });

  // VTT-1509 VTT-1517
  test("with no name known the button says tally", () => {
    const st = world({ ...knows, r1: item("echo", "mike", "", 1) });
    const { description: _, ...plain } = POUR;
    expect(offers(draw(st, { ...WHOLE, forms: undefined }, [plain])))
      .toEqual([["Pour — Echo Flask", "tally 1, costs 2 — not enough", true]]);
  });

  // VTT-1509 VTT-1514 VTT-1515
  test("one that spends a resource has its title, then the item's tally", () => {
    const held = { ...knows, r1: item("echo", "mike", "", 0) };
    expect(offers(draw(world(held, { current: 5, max: 9 }), WHOLE, [HURL]))).toEqual([
      ["Hurl — Echo Flask", "Away with it.\nRomeo Reserve 5/9, costs 4\nDrops 0", false],
    ]);
    expect(offers(draw(world(held, { current: 3, max: 9 }), WHOLE, [HURL]))).toEqual([[
      "Hurl — Echo Flask",
      "Away with it.\nRomeo Reserve 3/9, costs 4 — not enough\nDrops 0", true,
    ]]);
  });

  // VTT-1509 VTT-1515 VTT-1516
  test("one that spends nothing has its title, then the item's tally", () => {
    const st = world({ ...knows, r1: item("echo", "mike", "", 3) });
    expect(offers(draw(st, { ...WHOLE, freeUsageName: "As you like" }, [WAVE])))
      .toEqual([["Wave — Echo Flask", "As you like\nDrops 3", false]]);
    expect(offers(draw(st, WHOLE, [WAVE]))).toEqual([["Wave — Echo Flask", "Drops 3", false]]);
  });

  // VTT-1515
  test("an item that keeps none, and no item, add no line", () => {
    const st = world({
      ...knows, r1: item("golf", "mike", ""), r2: item("echo", "mike", "", 3),
    });
    expect(offers(draw(st, { ...WHOLE, freeUsageName: "As you like" }, [COIL, HUM])))
      .toEqual([["Coil — Golf Rope", "As you like", false], ["Hum", "As you like", false]]);
  });
});

describe("a section of abilities by what they spend", () => {
  const st = world({ ...knows, r1: item("echo", "mike", "", 3), r2: item("golf", "mike", "") },
    { current: 5, max: 9 });
  const sheet: SheetPage[] = [{
    name: "All", sections: [
      { name: "Free", kind: "abilities", abilities: [{ kind: "atWill" }] },
      { name: "Poured", kind: "abilities", abilities: [{ kind: "tally" }] },
      { name: "Paid", kind: "abilities", abilities: [{ kind: "resource", resource: "romeo" }] },
      {
        name: "Both", kind: "abilities",
        abilities: [{ kind: "tally" }, { kind: "resource", resource: "romeo" }],
      },
    ],
  }];
  const sections = (abilities: Ability[]): Record<string, string[]> => {
    const out: Record<string, string[]> = {};
    let now = "";
    for (const el of Array.from(draw(st, { ...WHOLE, sheet }, abilities).el
      .querySelector(".sheet")!.children)) {
      if (el.tagName === "H3") out[(now = el.textContent ?? "")] = [];
      else out[now]!.push(...Array.from(el.querySelectorAll("button"), (b) => b.textContent ?? ""));
    }
    return out;
  };

  // VTT-1121
  test("the tally's section lists those that spend a tally and no others", () => {
    expect(sections(ALL)).toEqual({
      Free: ["Wave — Echo Flask", "Coil — Golf Rope", "Hum"],
      Poured: ["Pour — Echo Flask"],
      Paid: ["Hurl — Echo Flask"],
      Both: ["Pour — Echo Flask", "Hurl — Echo Flask"],
    });
  });

  // VTT-1121
  test("with none that spends a tally the section is left out", () => {
    expect(Object.keys(sections([WAVE, HURL, HUM]))).toEqual(["Free", "Paid", "Both"]);
  });
});

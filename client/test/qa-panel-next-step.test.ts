import "./support/dom";
import { describe, expect, test } from "bun:test";
import { create } from "@bufbuild/protobuf";
import {
  CommandResultSchema,
  type ClientCommand,
  type CommandResult,
} from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import type {
  Ability,
  CatalogueEntry,
  Me,
  PlaceDef,
  SheetPage,
} from "../src/metadata";
import { newState, type State } from "../src/state";
import {
  renderPlayerPanel,
  type PanelLayout,
  type PlayerUIState,
} from "../src/view/player";

type Role = "player" | "dm" | "agent";
const ROLES: Role[] = ["player", "dm", "agent"];

const MOVE = "Click the board to move.";
const TWO_STEP = "Click the board to move. Choose an ability, then its target.";
const AIM = "Click a marked token, or a button below.";

const ABILITIES: Ability[] = [
  { id: "strike", name: "Strike", range: 2, maxTargets: 1, usage: { kind: "atWill" } },
  {
    id: "swing",
    name: "Swing",
    rangeFrom: "reach",
    maxTargets: 1,
    usage: { kind: "atWill" },
    item: { place: "hand", form: "weapon" },
  },
  {
    id: "blast",
    name: "Blast",
    range: 3,
    maxTargets: 1,
    usage: { kind: "resource", resource: "focus", cost: 3 },
  },
];

const PLACES: PlaceDef[] = [
  {
    key: "hand",
    name: "Hand",
    description: "",
    forms: ["weapon"],
    abilities: false,
    copies: false,
    states: [],
  },
  {
    key: "powers",
    name: "Powers",
    description: "",
    forms: ["power"],
    abilities: true,
    copies: false,
    states: [],
  },
];

const entry = (
  id: string,
  form: string,
  values: Record<string, number>,
): CatalogueEntry => ({ id, name: id, description: "", categories: {}, perValue: {}, form, values });

const CATALOGUE: CatalogueEntry[] = [
  entry("sword", "weapon", { reach: 1 }),
  entry("club", "weapon", {}),
  entry("strike", "power", {}),
  entry("swing", "power", {}),
  entry("blast", "power", {}),
];

const LAYOUT: PanelLayout = { catalogue: CATALOGUE, places: PLACES };

const PAGES: SheetPage[] = [
  {
    name: "Powers",
    sections: [{ name: "At will", kind: "abilities", abilities: [{ kind: "atWill" }] }],
  },
  {
    name: "Gear",
    sections: [{ name: "Carried", kind: "places", places: ["hand"] }],
  },
];

type Holding = Record<string, { entryId: string; place: string; state: string }>;

const FULL: Holding = {
  r1: { entryId: "sword", place: "hand", state: "" },
  r2: { entryId: "club", place: "hand", state: "" },
  r3: { entryId: "strike", place: "powers", state: "" },
  r4: { entryId: "swing", place: "powers", state: "" },
};
const ONLY_COSTLY: Holding = {
  r9: { entryId: "blast", place: "powers", state: "" },
};

function world(holding: Holding, heroOnBoard: boolean): State {
  const st = newState();
  st.Scenes["s1"] = {
    ID: "s1",
    Name: "s1",
    GridWidth: 10,
    GridHeight: 10,
    Tiles: {},
    Objects: [],
    OpenDoors: {},
    Explored: {},
  };
  const actor = (id: string, name: string, who: string[], kind: ActorKind) => {
    st.Actors[id] = {
      actorId: id,
      name,
      moduleId: "m",
      attributes: {},
      resources: { focus: { current: 1, max: 5 } },
      categories: {}, perValue: {}, controllerId: who[0] ?? "",
      controllerIds: who,
      teamId: "", kind,
      references: {},
    };
  };
  actor("hero", "Hero", ["p1"], ActorKind.PARTY_MEMBER);
  const hero = st.Actors["hero"];
  if (hero) hero.references = holding;
  actor("g1", "Goblin", [], ActorKind.UNSPECIFIED);
  actor("g2", "Goblin", [], ActorKind.UNSPECIFIED);
  const token = (id: string, a: string, x: number, y: number) => {
    st.Tokens[id] = { ID: id, SceneID: "s1", ActorID: a, X: x, Y: y };
  };
  if (heroOnBoard) token("t-hero", "hero", 2, 2);
  token("t-a", "g1", 2, 3);
  token("t-b", "g2", 4, 2);
  return st;
}

interface Opts {
  holding?: Holding;
  onBoard?: boolean;
  ui?: Partial<PlayerUIState>;
  layout?: PanelLayout;
}

function panel(role: Role, o: Opts = {}): HTMLElement {
  const st = world(o.holding ?? FULL, o.onBoard ?? true);
  const me: Me = { participantId: "p1", name: "Pat", role };
  const ui: PlayerUIState = {
    selectedActorId: "hero",
    selectedAbilityId: "",
    doorsArmed: false,
    ...o.ui,
  };
  const send = (_c: ClientCommand): Promise<CommandResult> =>
    Promise.resolve(create(CommandResultSchema, { ok: true }));
  return renderPlayerPanel(
    st,
    me,
    ABILITIES,
    ui,
    send,
    () => {},
    undefined,
    undefined,
    undefined,
    o.layout ?? LAYOUT,
  );
}

const hints = (root: HTMLElement): string[] =>
  Array.from(root.querySelectorAll("p.hint")).map((p) => p.textContent ?? "");

const targets = (root: HTMLElement): HTMLElement[] =>
  Array.from(
    root.querySelectorAll<HTMLElement>('button[data-action="use-ability"]'),
  );

const labelled = (root: HTMLElement, label: string): HTMLButtonElement[] =>
  Array.from(root.querySelectorAll("button")).filter(
    (b) => b.textContent === label,
  );

const says = (root: HTMLElement, sentence: string): boolean =>
  (root.textContent ?? "").includes(sentence);

const STRIKE = { selectedAbilityId: "strike", selectedReferenceId: "" };
const SWORD = { selectedAbilityId: "swing", selectedReferenceId: "r1" };
const CLUB = { selectedAbilityId: "swing", selectedReferenceId: "r2" };
const PAGED: PanelLayout = { ...LAYOUT, sheet: PAGES };

for (const role of ROLES) {
  describe(`the panel's next step, in a ${role}'s window`, () => {
    test("VTT-1228: nothing armed, a token on the board and an ability button drawn reads the two steps", () => {
      const root = panel(role);
      expect(labelled(root, "Strike")).toHaveLength(1);
      expect(hints(root)).toEqual([TWO_STEP]);
      expect(says(root, AIM)).toBe(false);
      expect(targets(root)).toHaveLength(0);
    });

    test("VTT-1228: an actor holding no ability reads the move sentence alone", () => {
      const root = panel(role, { holding: {} });
      expect(labelled(root, "Strike")).toHaveLength(0);
      expect(hints(root)).toEqual([MOVE]);
      expect(says(root, "Choose an ability")).toBe(false);
    });

    test("VTT-1228: a shown page holding no ability button reads the move sentence alone", () => {
      const gear = panel(role, { layout: PAGED, ui: { page: "Gear" } });
      expect(labelled(gear, "Strike")).toHaveLength(0);
      expect(hints(gear)).toEqual([MOVE]);
      const powers = panel(role, { layout: PAGED, ui: { page: "Powers" } });
      expect(labelled(powers, "Strike")).toHaveLength(1);
      expect(hints(powers)).toEqual([TWO_STEP]);
    });

    test("VTT-1228, VTT-1120: an ability button that cannot be afforded still counts as drawn", () => {
      const root = panel(role, { holding: ONLY_COSTLY });
      const blast = labelled(root, "Blast");
      expect(blast).toHaveLength(1);
      expect(blast[0]?.disabled).toBe(true);
      expect(labelled(root, "Strike")).toHaveLength(0);
      expect(hints(root)).toEqual([TWO_STEP]);
    });

    test("VTT-1228: no token on the board reads neither sentence", () => {
      const root = panel(role, { onBoard: false });
      expect(labelled(root, "Strike")).toHaveLength(1);
      expect(hints(root)).toEqual([]);
      expect(says(root, MOVE)).toBe(false);
      expect(says(root, "Choose an ability")).toBe(false);
      expect(says(root, AIM)).toBe(false);
    });

    for (const [name, armed] of [
      ["a range of its own", STRIKE],
      ["its item's reach", SWORD],
    ] as const) {
      test(`VTT-1234: a pair armed with ${name} reads the aim sentence before its target buttons`, () => {
        const root = panel(role, { ui: armed });
        const drawn = hints(root);
        expect(drawn).toEqual([AIM]);
        expect(says(root, MOVE)).toBe(false);
        expect(says(root, "Choose an ability")).toBe(false);
        const buttons = targets(root);
        expect(buttons.length).toBeGreaterThan(0);
        const hint = root.querySelector("p.hint");
        const first = buttons[0];
        if (!hint || !first) throw new Error("no hint or no target button");
        expect(
          hint.compareDocumentPosition(first) & Node.DOCUMENT_POSITION_FOLLOWING,
        ).toBeTruthy();
        expect(hint.nextElementSibling?.contains(first)).toBe(true);
      });
    }

    test("VTT-1234: the door tool armed draws the target buttons and no aim sentence", () => {
      const open = targets(panel(role, { ui: STRIKE }));
      const root = panel(role, { ui: { ...STRIKE, doorsArmed: true } });
      expect(says(root, AIM)).toBe(false);
      expect(says(root, "Choose an ability")).toBe(false);
      expect(targets(root).map((b) => b.dataset["targetToken"])).toEqual(
        open.map((b) => b.dataset["targetToken"]),
      );
      expect(targets(root).length).toBeGreaterThan(0);
      expect(hints(root).length).toBeLessThanOrEqual(1);
    });

    test("VTT-1234, VTT-1313: a pair armed with no reach draws neither sentence nor target buttons", () => {
      const root = panel(role, { ui: CLUB });
      expect(labelled(root, "Swing — club")).toHaveLength(1);
      expect(says(root, AIM)).toBe(false);
      expect(says(root, "Choose an ability")).toBe(false);
      expect(targets(root)).toHaveLength(0);
      expect(hints(root).length).toBeLessThanOrEqual(1);
    });

    for (const [name, stale] of [
      ["an ability the sheet does not hold", { selectedAbilityId: "blast", selectedReferenceId: "" }],
      ["a reference the sheet does not hold", { selectedAbilityId: "swing", selectedReferenceId: "r7" }],
      ["an item ability with no reference", { selectedAbilityId: "swing" }],
    ] as const) {
      test(`VTT-1228: a selection naming ${name} reads the two steps`, () => {
        const root = panel(role, { ui: stale });
        expect(hints(root)).toEqual([TWO_STEP]);
        expect(says(root, AIM)).toBe(false);
        expect(targets(root)).toHaveLength(0);
      });
    }

    test("VTT-1228, VTT-1234: no panel draws more than one hint", () => {
      const panels = [
        panel(role),
        panel(role, { holding: {} }),
        panel(role, { holding: ONLY_COSTLY }),
        panel(role, { onBoard: false }),
        panel(role, { onBoard: false, ui: STRIKE }),
        panel(role, { ui: STRIKE }),
        panel(role, { ui: SWORD }),
        panel(role, { ui: CLUB }),
        panel(role, { ui: { ...STRIKE, doorsArmed: true } }),
        panel(role, { ui: { selectedAbilityId: "", doorsArmed: true } }),
        panel(role, { layout: PAGED, ui: { page: "Gear" } }),
        panel(role, { layout: PAGED, ui: { ...STRIKE, page: "Gear" } }),
      ];
      const counts = panels.map((p) => hints(p).length);
      expect(Math.max(...counts)).toBe(1);
      expect(counts.filter((n) => n > 1)).toEqual([]);
    });
  });
}

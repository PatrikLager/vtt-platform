import "./support/dom";
import { describe, expect, test } from "bun:test";
import { create } from "@bufbuild/protobuf";
import {
  CommandResultSchema,
  type ClientCommand,
  type CommandResult,
} from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind } from "../../contract/gen/ts/vtt/v1/events_pb";
import type { Ability, CatalogueEntry, Me, PlaceDef } from "../src/metadata";
import { newState, type State } from "../src/state";
import {
  aimableTokens,
  markAim,
  renderPlayerPanel,
  watchAim,
  type PanelLayout,
  type PlayerUIState,
} from "../src/view/player";
import { renderSpectator } from "../src/view/spectator";

type Role = Me["role"];

const ABILITIES: Ability[] = [
  {
    id: "strike",
    name: "Strike",
    range: 2,
    maxTargets: 1,
    usage: { kind: "atWill" },
  },
  { id: "ward", name: "Ward", range: 0, maxTargets: 1, usage: { kind: "atWill" } },
  {
    id: "swing",
    name: "Swing",
    rangeFrom: "reach",
    maxTargets: 1,
    usage: { kind: "atWill" },
    item: { place: "hand", form: "weapon" },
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
  entry("bow", "weapon", { reach: 3 }),
  entry("strike", "power", {}),
  entry("ward", "power", {}),
  entry("swing", "power", {}),
];

const LAYOUT: PanelLayout = { catalogue: CATALOGUE, places: PLACES };

const HIDDEN = "1,1";

function world(role: Role): State {
  const st = newState();
  const scene = (id: string) => {
    st.Scenes[id] = {
      ID: id,
      Name: id,
      GridWidth: 10,
      GridHeight: 10,
      Tiles: {},
      Objects: [],
      OpenDoors: {},
      Explored: {},
    };
  };
  scene("s0");
  scene("s1");
  if (role === "player") {
    const seen: Record<string, boolean> = {};
    for (let x = 0; x < 10; x++) {
      for (let y = 0; y < 10; y++) {
        if (`${x},${y}` !== HIDDEN) seen[`${x},${y}`] = true;
      }
    }
    const s1 = st.Scenes["s1"];
    if (s1) s1.Visible = seen;
  }
  const actor = (id: string, name: string, who: string[], kind: ActorKind) => {
    st.Actors[id] = {
      actorId: id,
      name,
      moduleId: "m",
      attributes: {},
      resources: {},
      categories: {}, perValue: {}, controllerId: who[0] ?? "",
      controllerIds: who,
      teamId: "", kind,
      references: {},
    };
  };
  actor("hero", "Hero", ["p1"], ActorKind.PARTY_MEMBER);
  const hero = st.Actors["hero"];
  if (hero) {
    hero.references = {
      r1: { entryId: "sword", place: "hand", state: "" },
      r2: { entryId: "bow", place: "hand", state: "" },
      r3: { entryId: "strike", place: "powers", state: "" },
      r4: { entryId: "ward", place: "powers", state: "" },
      r5: { entryId: "swing", place: "powers", state: "" },
    };
  }
  for (const id of ["g1", "g2", "g3", "g4", "g5", "g6"]) {
    actor(id, "Goblin", [], ActorKind.UNSPECIFIED);
  }
  const token = (id: string, a: string, x: number, y: number, s = "s1") => {
    st.Tokens[id] = { ID: id, SceneID: s, ActorID: a, X: x, Y: y };
  };
  token("t-hero", "hero", 2, 2);
  token("t-a", "g1", 2, 3);
  token("t-b", "g2", 4, 2);
  token("t-c", "g3", 5, 2);
  token("t-far", "g4", 8, 8);
  token("t-hid", "g5", 1, 1);
  token("t-else", "g6", 2, 2, "s0");
  return st;
}

interface Window {
  root: HTMLElement;
  st: State;
  ui: PlayerUIState;
  sent: ClientCommand[];
  paint: () => void;
}

function open(role: Role): Window {
  const st = world(role);
  const me: Me = { participantId: "p1", name: "Pat", role };
  const ui: PlayerUIState = {
    selectedActorId: "hero",
    selectedAbilityId: "",
    doorsArmed: false,
  };
  const root = document.createElement("div");
  document.body.appendChild(root);
  const sent: ClientCommand[] = [];
  const send = (c: ClientCommand): Promise<CommandResult> => {
    sent.push(c);
    return Promise.resolve(create(CommandResultSchema, { ok: true }));
  };
  const watchable = role === "player" ? ["hero"] : undefined;
  const paint = (): void => {
    const panel = renderPlayerPanel(
      st,
      me,
      ABILITIES,
      ui,
      send,
      paint,
      undefined,
      undefined,
      undefined,
      LAYOUT,
    );
    renderSpectator(root, st, [], "open", {
      panel,
      aimable: aimableTokens(st, me, ui, watchable, ABILITIES, LAYOUT),
      abilities: ABILITIES,
      catalogue: CATALOGUE,
      places: PLACES,
      doorsArmed: ui.doorsArmed,
      dm: role !== "player",
      onCell: () => {},
    });
    markAim(root, ui);
  };
  watchAim(root, ui);
  paint();
  return { root, st, ui, sent, paint };
}

function arm(w: Window, abilityId: string, referenceId = ""): void {
  w.ui.selectedAbilityId = abilityId;
  w.ui.selectedReferenceId = referenceId;
  w.paint();
}

function all(root: HTMLElement, selector: string): HTMLElement[] {
  return Array.from(root.querySelectorAll(selector)) as HTMLElement[];
}

const attr = (name: string) => (e: HTMLElement) => e.getAttribute(name) ?? "";

const TARGET = 'button[data-action="use-ability"]';

function buttons(root: HTMLElement): string[] {
  return all(root, TARGET).map(attr("data-target-token")).sort();
}

function drawn(root: HTMLElement): string[] {
  return all(root, ".token[data-token-id]").map(attr("data-token-id")).sort();
}

function reachMarked(root: HTMLElement): string[] {
  return all(root, ".token.aimable").map(attr("data-token-id")).sort();
}

function button(root: HTMLElement, tokenId: string): HTMLElement {
  const found = all(root, `${TARGET}[data-target-token="${tokenId}"]`);
  expect(found.length).toBe(1);
  return found[0] as HTMLElement;
}

function disc(root: HTMLElement, tokenId: string): HTMLElement {
  const found = all(root, `.token[data-token-id="${tokenId}"]`);
  expect(found.length).toBe(1);
  return found[0] as HTMLElement;
}

function expectReach(w: Window, wantButtons: string[], wantMarked: string[]): void {
  const onBoard = drawn(w.root);
  expect(buttons(w.root)).toEqual([...wantButtons].sort());
  expect(reachMarked(w.root)).toEqual([...wantMarked].sort());
  expect(reachMarked(w.root)).toEqual(
    buttons(w.root).filter((id) => onBoard.includes(id)),
  );
  expect(all(w.root, ".aimable").length).toBe(wantMarked.length);
  expect(all(w.root, `${TARGET}[data-token-id]`).length).toBe(0);
}

function expectAim(root: HTMLElement, tokenIds: string[]): void {
  const want = [...tokenIds].sort();
  expect(all(root, ".token.aim").map(attr("data-token-id")).sort()).toEqual(want);
  expect(all(root, `${TARGET}.aim`).map(attr("data-target-token")).sort()).toEqual(
    want,
  );
  expect(all(root, ".aim").length).toBe(2 * want.length);
}

function over(el: Element, from: Element | null = null): void {
  el.dispatchEvent(
    new MouseEvent("mouseover", { bubbles: true, relatedTarget: from }),
  );
}

function out(el: Element, to: Element | null = null): void {
  el.dispatchEvent(new MouseEvent("mouseout", { bubbles: true, relatedTarget: to }));
}

const SEEN_ON_SCENE = ["t-a", "t-b", "t-c", "t-far", "t-hero"];
const ON_SCENE = [...SEEN_ON_SCENE, "t-hid"].sort();

describe("the reach mark", () => {
  // VTT-1473
  test("VTT-1473: a player's board marks the drawn tokens with a button", () => {
    const w = open("player");
    arm(w, "strike");
    expect(drawn(w.root)).toEqual(SEEN_ON_SCENE);
    expectReach(w, ["t-a", "t-b", "t-hero", "t-hid"], ["t-a", "t-b", "t-hero"]);
  });

  // VTT-1473
  test("VTT-1473: a button for a token on an unseen square marks nothing", () => {
    const w = open("player");
    arm(w, "strike");
    expect(buttons(w.root)).toContain("t-hid");
    expect(all(w.root, '[data-token-id="t-hid"]').length).toBe(0);
    expect(reachMarked(w.root)).not.toContain("t-hid");
  });

  // VTT-1473
  test("VTT-1473: a token on another scene has no button and no mark", () => {
    for (const role of ["player", "dm", "agent"] as const) {
      const w = open(role);
      arm(w, "swing", "r2");
      expect(buttons(w.root)).not.toContain("t-else");
      expect(all(w.root, '[data-token-id="t-else"]').length).toBe(0);
    }
  });

  // VTT-1473
  test("VTT-1473: a DM's and an agent's board mark every token in reach", () => {
    for (const role of ["dm", "agent"] as const) {
      const w = open(role);
      arm(w, "strike");
      expect(drawn(w.root)).toEqual(ON_SCENE);
      const reached = ["t-a", "t-b", "t-hero", "t-hid"];
      expectReach(w, reached, reached);
    }
  });

  // VTT-1473
  test("VTT-1473: a reach of zero marks the acting token alone", () => {
    for (const role of ["player", "dm", "agent"] as const) {
      const w = open(role);
      arm(w, "ward");
      expectReach(w, ["t-hero"], ["t-hero"]);
    }
  });

  // VTT-1473
  test("VTT-1473: a reference reaching further marks more tokens", () => {
    const w = open("player");
    arm(w, "swing", "r1");
    expectReach(w, ["t-a", "t-hero", "t-hid"], ["t-a", "t-hero"]);
    arm(w, "swing", "r2");
    expectReach(
      w,
      ["t-a", "t-b", "t-c", "t-hero", "t-hid"],
      ["t-a", "t-b", "t-c", "t-hero"],
    );
    const dm = open("dm");
    arm(dm, "swing", "r1");
    expectReach(dm, ["t-a", "t-hero", "t-hid"], ["t-a", "t-hero", "t-hid"]);
    arm(dm, "swing", "r2");
    const reached = ["t-a", "t-b", "t-c", "t-hero", "t-hid"];
    expectReach(dm, reached, reached);
  });

  // VTT-1473
  test("VTT-1473: with nothing armed no token is marked", () => {
    for (const role of ["player", "dm", "agent"] as const) {
      const w = open(role);
      expect(drawn(w.root).length).toBeGreaterThan(0);
      expectReach(w, [], []);
    }
  });

  // VTT-1473
  test("VTT-1473: a pair the sheet does not offer marks no token", () => {
    const w = open("player");
    arm(w, "swing", "r9");
    expectReach(w, [], []);
    arm(w, "strike");
    expect(reachMarked(w.root).length).toBe(3);
    const hero = w.st.Actors["hero"];
    if (hero) delete hero.references["r3"];
    w.paint();
    expectReach(w, [], []);
  });

  // VTT-1473
  test("VTT-1473: the door tool armed marks none and the buttons remain", () => {
    for (const role of ["dm", "agent"] as const) {
      const w = open(role);
      arm(w, "strike");
      expect(reachMarked(w.root).length).toBe(4);
      w.ui.doorsArmed = true;
      w.paint();
      expect(buttons(w.root)).toEqual(["t-a", "t-b", "t-hero", "t-hid"]);
      expect(all(w.root, ".aimable").length).toBe(0);
      w.ui.doorsArmed = false;
      w.paint();
      expect(reachMarked(w.root).length).toBe(4);
    }
  });

  // VTT-1473
  test("VTT-1473: disarming the pair leaves no token marked", () => {
    const w = open("player");
    arm(w, "strike");
    expect(reachMarked(w.root).length).toBe(3);
    arm(w, "");
    expectReach(w, [], []);
  });

  // VTT-1473 VTT-1227
  test("VTT-1473, VTT-1227: a pressed target button leaves no mark", async () => {
    const w = open("player");
    arm(w, "strike");
    const b = button(w.root, "t-b");
    over(b);
    expectAim(w.root, ["t-b"]);
    b.click();
    await Promise.resolve();
    await Promise.resolve();
    expect(w.sent.length).toBe(1);
    expect(w.ui.selectedAbilityId).toBe("");
    w.paint();
    expectReach(w, [], []);
    expectAim(w.root, []);
  });
});

describe("the aim mark", () => {
  // VTT-1227
  test("VTT-1227: over each target button, it and its one token", () => {
    for (const role of ["player", "dm", "agent"] as const) {
      const w = open(role);
      arm(w, "swing", "r2");
      const ids = reachMarked(w.root);
      expect(ids.length).toBeGreaterThan(3);
      for (const id of ids) {
        const b = button(w.root, id);
        over(b);
        expectAim(w.root, [id]);
        out(b);
        expectAim(w.root, []);
      }
    }
  });

  // VTT-1227
  test("VTT-1227: over each reachable token, it and its one button", () => {
    for (const role of ["player", "dm", "agent"] as const) {
      const w = open(role);
      arm(w, "swing", "r2");
      const ids = reachMarked(w.root);
      expect(ids.length).toBeGreaterThan(3);
      for (const id of ids) {
        const t = disc(w.root, id);
        over(t);
        expectAim(w.root, [id]);
        out(t);
        expectAim(w.root, []);
      }
    }
  });

  // VTT-1227
  test("VTT-1227: over a child of a token or of a button, the same pair", () => {
    const w = open("player");
    arm(w, "strike");
    const inner = disc(w.root, "t-a").firstElementChild;
    expect(inner).not.toBeNull();
    if (!inner) return;
    over(inner);
    expectAim(w.root, ["t-a"]);
    out(inner);
    expectAim(w.root, []);
    const span = document.createElement("span");
    button(w.root, "t-b").appendChild(span);
    over(span);
    expectAim(w.root, ["t-b"]);
    out(span);
    expectAim(w.root, []);
  });

  // VTT-1227
  test("VTT-1227: over a button for an undrawn token, no token is marked", () => {
    const w = open("player");
    arm(w, "strike");
    over(button(w.root, "t-hid"));
    expect(all(w.root, ".token.aim").length).toBe(0);
  });

  // VTT-1227
  test("VTT-1227: over what is not a pair, nothing is marked", () => {
    const w = open("player");
    arm(w, "strike");
    expect(reachMarked(w.root)).not.toContain("t-far");
    expect(reachMarked(w.root)).not.toContain("t-c");
    over(disc(w.root, "t-far"));
    expectAim(w.root, []);
    over(disc(w.root, "t-c"));
    expectAim(w.root, []);
    const board = w.root.querySelector(".board");
    expect(board).not.toBeNull();
    if (board) over(board);
    expectAim(w.root, []);
    const plain = all(w.root, "button").filter(
      (b) => b.getAttribute("data-action") !== "use-ability",
    );
    expect(plain.length).toBeGreaterThan(2);
    for (const b of plain) {
      over(b);
      expectAim(w.root, []);
    }
    over(w.root);
    expectAim(w.root, []);
  });

  // VTT-1227
  test("VTT-1227: with nothing armed, over any token, nothing is marked", () => {
    for (const role of ["player", "dm", "agent"] as const) {
      const w = open(role);
      const ids = drawn(w.root);
      expect(ids.length).toBeGreaterThan(4);
      for (const id of ids) {
        over(disc(w.root, id));
        expectAim(w.root, []);
        w.paint();
        expectAim(w.root, []);
      }
    }
  });

  // VTT-1227
  test("VTT-1227: moving from one button to another marks the second", () => {
    const w = open("player");
    arm(w, "strike");
    const first = button(w.root, "t-a");
    const second = button(w.root, "t-b");
    over(first);
    expectAim(w.root, ["t-a"]);
    out(first, second);
    over(second, first);
    expectAim(w.root, ["t-b"]);
    const token = disc(w.root, "t-hero");
    out(second, token);
    over(token, second);
    expectAim(w.root, ["t-hero"]);
  });

  // VTT-1227
  test("VTT-1227: a repaint under a resting pointer keeps the pair", () => {
    for (const role of ["player", "dm", "agent"] as const) {
      const w = open(role);
      arm(w, "strike");
      over(button(w.root, "t-b"));
      w.paint();
      expectAim(w.root, ["t-b"]);
      w.paint();
      expectAim(w.root, ["t-b"]);
      out(button(w.root, "t-b"));
      expectAim(w.root, []);
      over(disc(w.root, "t-a"));
      w.paint();
      expectAim(w.root, ["t-a"]);
      out(disc(w.root, "t-a"));
      expectAim(w.root, []);
      w.paint();
      expectAim(w.root, []);
    }
  });

  // VTT-1227
  test("VTT-1227: a repaint after the pair is disarmed marks nothing", () => {
    const viaButton = open("player");
    arm(viaButton, "strike");
    over(button(viaButton.root, "t-b"));
    expectAim(viaButton.root, ["t-b"]);
    arm(viaButton, "");
    expectAim(viaButton.root, []);
    arm(viaButton, "strike");
    expect(reachMarked(viaButton.root)).toContain("t-b");
    expectAim(viaButton.root, []);

    const viaToken = open("dm");
    arm(viaToken, "strike");
    over(disc(viaToken.root, "t-a"));
    expectAim(viaToken.root, ["t-a"]);
    arm(viaToken, "");
    expectAim(viaToken.root, []);
    arm(viaToken, "strike");
    expect(reachMarked(viaToken.root)).toContain("t-a");
    expectAim(viaToken.root, []);
  });

  // VTT-1227
  test("VTT-1227: a repaint after the token left the reach marks nothing", () => {
    for (const from of ["token", "button"] as const) {
      const w = open("player");
      arm(w, "strike");
      over(from === "token" ? disc(w.root, "t-b") : button(w.root, "t-b"));
      expectAim(w.root, ["t-b"]);
      const moved = w.st.Tokens["t-b"];
      expect(moved).toBeDefined();
      if (!moved) return;
      moved.X = 7;
      w.paint();
      expect(drawn(w.root)).toContain("t-b");
      expect(reachMarked(w.root)).not.toContain("t-b");
      expectAim(w.root, []);
      moved.X = 4;
      w.paint();
      expect(reachMarked(w.root)).toContain("t-b");
      expectAim(w.root, []);
      over(disc(w.root, "t-b"));
      expectAim(w.root, ["t-b"]);
    }
  });

  // VTT-1227
  test("VTT-1227: two tokens named alike each link to their own button", () => {
    const w = open("player");
    arm(w, "strike");
    const a = button(w.root, "t-a");
    const b = button(w.root, "t-b");
    expect(a.textContent).toBe(b.textContent ?? "");
    expect(a).not.toBe(b);
    over(disc(w.root, "t-a"));
    expectAim(w.root, ["t-a"]);
    expect(a.classList.contains("aim")).toBe(true);
    expect(b.classList.contains("aim")).toBe(false);
    out(disc(w.root, "t-a"));
    over(disc(w.root, "t-b"));
    expectAim(w.root, ["t-b"]);
    out(disc(w.root, "t-b"));
    over(a);
    expectAim(w.root, ["t-a"]);
    out(a, b);
    over(b, a);
    expectAim(w.root, ["t-b"]);
    expect(disc(w.root, "t-a").classList.contains("aim")).toBe(false);
  });

  // VTT-1227
  test("VTT-1227: watched once, many repaints later one pair is marked", () => {
    const w = open("player");
    arm(w, "strike");
    for (let i = 0; i < 6; i++) {
      over(button(w.root, "t-a"));
      w.paint();
      out(button(w.root, "t-a"));
      w.paint();
    }
    expectAim(w.root, []);
    over(disc(w.root, "t-b"));
    expectAim(w.root, ["t-b"]);
    out(disc(w.root, "t-b"));
    over(button(w.root, "t-hero"));
    expectAim(w.root, ["t-hero"]);
    w.paint();
    expectAim(w.root, ["t-hero"]);
  });
});

describe("the aim mark with the door tool armed", () => {
  // VTT-1227
  test("VTT-1227: over a target button, its token carries the aim mark", () => {
    const w = open("dm");
    arm(w, "strike");
    w.ui.doorsArmed = true;
    w.paint();
    over(button(w.root, "t-a"));
    expect(all(w.root, ".token.aim").map(attr("data-token-id"))).toEqual(["t-a"]);
  });
});

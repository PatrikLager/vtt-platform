import "./support/dom";
import { describe, expect, test } from "bun:test";
import { ActorKind, Stance } from "../../contract/gen/ts/vtt/v1/events_pb";
import type {
  ClientCommand, CommandResult,
} from "../../contract/gen/ts/vtt/v1/commands_pb";
import type { Ability, Me, PlaceDef, Relation } from "../src/metadata";
import { newState, type Actor, type State } from "../src/state";
import { mayAim, onOwnTeam } from "../src/player";
import {
  aimableTokens, aimedAt, renderPlayerPanel, sendAimed,
  type PanelLayout, type PlayerUIState,
} from "../src/view/player";
import { ok, settle } from "./support/answers";

const QA_PLACE: PlaceDef = {
  key: "moves", name: "Moves", description: "", forms: [], abilities: true,
  copies: false, states: [],
};
const QA_LAYOUT: PanelLayout = { places: [QA_PLACE] };

function qaAbility(id: string, name: string, aimAt?: Relation[]): Ability {
  const a: Ability = {
    id, name, range: 1, maxTargets: 1, usage: { kind: "atWill" },
  };
  if (aimAt) a.aimAt = aimAt;
  return a;
}

const QA_SORTED: Ability[] = [
  qaAbility("jab", "Jab", ["enemy"]),
  qaAbility("punch", "Punch", ["neutral", "enemy"]),
  qaAbility("guard", "Guard", ["allied"]),
  qaAbility("mend", "Mend", ["own_team"]),
  qaAbility("cheer", "Cheer", ["own_team", "allied"]),
  qaAbility("shove", "Shove", ["own_team", "allied", "neutral", "enemy"]),
  qaAbility("trip", "Trip", ["own_team", "enemy"]),
];
const QA_UNSORTED: Ability[] = QA_SORTED.map((a) => qaAbility(a.id, a.name));

const QA_PLAYER: Me = { participantId: "p1", name: "Pat", role: "player" };
const QA_DM: Me = { participantId: "d1", name: "Dee", role: "dm" };
const QA_AGENT: Me = { participantId: "a1", name: "Ag", role: "agent" };

const QA_NAMES: Record<string, string> = {
  hero: "Hero", mate: "Mate", foe: "Foe", stray: "Stray", far: "Far",
};

// hero and mate on the crew, foe and far on the rivals, stray on no team; all
// but far within reach 1 of hero.
function qaState(heroTeam = "crew"): State {
  const st = newState();
  st.Scenes.s = { ID: "s", Name: "S", GridWidth: 6, GridHeight: 6 };
  st.Teams = {
    crew: { Name: "The Crew", Stances: { rivals: Stance.ENEMY } },
    rivals: { Name: "The Rivals", Stances: { crew: Stance.ENEMY } },
  };
  const put = (id: string, teamId: string, x: number, y: number): void => {
    const references: Actor["references"] = {};
    for (const a of QA_SORTED) {
      references[a.id] = { entryId: a.id, place: "moves", state: "" };
    }
    const party = id === "hero" || id === "mate";
    st.Actors[id] = {
      actorId: id, name: QA_NAMES[id]!, moduleId: "", attributes: {}, resources: {},
      categories: {}, perValue: {}, controllerId: "", controllerIds: id === "hero" ? ["p1"] : [],
      kind: party ? ActorKind.PARTY_MEMBER : ActorKind.NON_PARTY, references, teamId,
    };
    st.Tokens[`t-${id}`] = {
      ID: `t-${id}`, SceneID: "s", ActorID: id, X: x, Y: y, Name: QA_NAMES[id]!,
    };
  };
  put("hero", heroTeam, 1, 1);
  put("mate", "crew", 2, 1);
  put("foe", "rivals", 1, 2);
  put("stray", "", 2, 2);
  put("far", "rivals", 5, 5);
  return st;
}

function qaUi(abilityId: string): PlayerUIState {
  return {
    selectedActorId: "hero", selectedAbilityId: abilityId, selectedReferenceId: "",
    doorsArmed: false,
  };
}

interface QaWindow {
  el: HTMLElement;
  sent: ClientCommand[];
  asked: string[];
}

function qaPanel(
  st: State, me: Me, abilities: Ability[], abilityId: string, answer = true,
): QaWindow {
  const sent: ClientCommand[] = [];
  const asked: string[] = [];
  const send = async (c: ClientCommand): Promise<CommandResult> => {
    sent.push(c);
    return ok();
  };
  const confirm = (q: string): boolean => {
    asked.push(q);
    return answer;
  };
  // A DM's and an agent's panel draws the actor its switcher names.
  const switcher = me.role === "player"
    ? undefined
    : { actors: [{ actorId: "hero", name: "Hero" }], onSwitch: () => {} };
  const el = renderPlayerPanel(
    st, me, abilities, qaUi(abilityId), send, () => {}, switcher, undefined,
    undefined, QA_LAYOUT, undefined, confirm,
  );
  return { el, sent, asked };
}

function qaButtons(el: HTMLElement): string[] {
  const all = Array.from(el.querySelectorAll<HTMLElement>("[data-target-token]"));
  return all.map((b) => b.dataset.targetToken ?? "").sort();
}

function qaMarked(
  st: State, me: Me, abilities: Ability[], abilityId: string,
): string[] {
  const set = aimableTokens(st, me, qaUi(abilityId), ["hero"], abilities, QA_LAYOUT);
  return Array.from(set).sort();
}

async function qaClick(w: QaWindow, tokenId: string): Promise<void> {
  const b = w.el.querySelector<HTMLElement>(`[data-target-token="${tokenId}"]`);
  if (!b) throw new Error(`the panel draws no button for ${tokenId}`);
  b.click();
  await settle();
}

function qaUses(sent: ClientCommand[]): string[] {
  return sent.map((c) => {
    if (c.command.case !== "useAbility") return String(c.command.case);
    const u = c.command.value;
    return `${u.actorId} ${u.abilityId} ${u.targetIds.join(",")}`;
  });
}

const QA_ALL = ["t-foe", "t-hero", "t-mate", "t-stray"];
const QA_OWN = ["t-hero", "t-mate"];
const QA_OUTSIDE = ["t-foe", "t-stray"];

describe("item 8: a player is offered only targets the check would pass", () => {
  const want: Record<string, string[]> = {
    jab: QA_OUTSIDE, punch: QA_OUTSIDE, guard: QA_OUTSIDE,
    mend: QA_OWN,
    cheer: QA_ALL, shove: QA_ALL, trip: QA_ALL,
  };
  for (const [id, tokens] of Object.entries(want)) {
    test(`a player's panel and board, ${id}`, () => {
      const st = qaState();
      expect(qaButtons(qaPanel(st, QA_PLAYER, QA_SORTED, id).el)).toEqual(tokens);
      expect(qaMarked(st, QA_PLAYER, QA_SORTED, id)).toEqual(tokens);
    });
  }

  test("an acting actor on no team has itself alone as its own team", () => {
    const st = qaState("");
    const mend = qaPanel(st, QA_PLAYER, QA_SORTED, "mend");
    expect(qaButtons(mend.el)).toEqual(["t-hero"]);
    expect(qaMarked(st, QA_PLAYER, QA_SORTED, "mend")).toEqual(["t-hero"]);
    const others = ["t-foe", "t-mate", "t-stray"];
    expect(qaButtons(qaPanel(st, QA_PLAYER, QA_SORTED, "jab").el)).toEqual(others);
    expect(qaMarked(st, QA_PLAYER, QA_SORTED, "jab")).toEqual(others);
  });

  test("a click on the board aims only at a marked token", () => {
    const st = qaState();
    const at = (id: string, cell: { x: number; y: number }) =>
      aimedAt(st, QA_PLAYER, qaUi(id), ["hero"], cell, QA_SORTED, QA_LAYOUT);
    expect(at("jab", { x: 1, y: 2 })?.target.ID).toBe("t-foe");
    expect(at("jab", { x: 2, y: 1 })).toBeNull();
    expect(at("mend", { x: 2, y: 1 })?.target.ID).toBe("t-mate");
    expect(at("mend", { x: 1, y: 2 })).toBeNull();
  });

  for (const me of [QA_DM, QA_AGENT]) {
    test(`the ${me.role}'s window is offered every token in reach`, () => {
      const st = qaState();
      for (const a of QA_SORTED) {
        expect(qaButtons(qaPanel(st, me, QA_SORTED, a.id).el)).toEqual(QA_ALL);
        expect(qaMarked(st, me, QA_SORTED, a.id)).toEqual(QA_ALL);
      }
    });
  }
});

describe("item 2: a ruleset that does not sort aim by team", () => {
  test("a player's panel offers every token in reach", () => {
    const st = qaState();
    for (const a of QA_UNSORTED) {
      const w = qaPanel(st, QA_PLAYER, QA_UNSORTED, a.id);
      expect(qaButtons(w.el)).toEqual(QA_ALL);
      expect(qaMarked(st, QA_PLAYER, QA_UNSORTED, a.id)).toEqual(QA_ALL);
    }
  });

  test("a player is asked nothing before a use", async () => {
    for (const token of QA_ALL) {
      const w = qaPanel(qaState(), QA_PLAYER, QA_UNSORTED, "shove");
      await qaClick(w, token);
      expect(w.asked).toEqual([]);
      expect(qaUses(w.sent)).toEqual([`hero shove ${token.slice(2)}`]);
    }
  });
});

describe("item 9: the question follows the team and the ability", () => {
  for (const id of ["shove", "trip"]) {
    test(`${id} at a teammate asks once, and yes sends it`, async () => {
      const w = qaPanel(qaState(), QA_PLAYER, QA_SORTED, id, true);
      await qaClick(w, "t-mate");
      expect(w.asked).toHaveLength(1);
      const name = QA_SORTED.find((a) => a.id === id)!.name;
      expect(w.asked[0]).toContain(name);
      expect(w.asked[0]).toContain("Mate");
      expect(qaUses(w.sent)).toEqual([`hero ${id} mate`]);
    });

    test(`${id} at a teammate asks once, and no sends nothing`, async () => {
      const w = qaPanel(qaState(), QA_PLAYER, QA_SORTED, id, false);
      await qaClick(w, "t-mate");
      expect(w.asked).toHaveLength(1);
      expect(w.sent).toEqual([]);
    });
  }

  const silent: [string, string][] = [
    ["shove", "t-hero"], ["shove", "t-foe"], ["shove", "t-stray"],
    ["trip", "t-hero"], ["trip", "t-foe"],
    ["cheer", "t-mate"], ["cheer", "t-hero"], ["cheer", "t-foe"],
    ["mend", "t-mate"], ["mend", "t-hero"],
    ["jab", "t-foe"], ["jab", "t-stray"],
  ];
  for (const [id, token] of silent) {
    test(`${id} at ${token} is sent with no question`, async () => {
      const w = qaPanel(qaState(), QA_PLAYER, QA_SORTED, id, false);
      await qaClick(w, token);
      expect(w.asked).toEqual([]);
      expect(qaUses(w.sent)).toEqual([`hero ${id} ${token.slice(2)}`]);
    });
  }

  test("a teamless acting actor is asked nothing of one on a team", async () => {
    const w = qaPanel(qaState(""), QA_PLAYER, QA_SORTED, "shove", false);
    await qaClick(w, "t-mate");
    expect(w.asked).toEqual([]);
    expect(qaUses(w.sent)).toEqual(["hero shove mate"]);
  });

  for (const me of [QA_DM, QA_AGENT]) {
    test(`the ${me.role}'s window asks nothing of a use at a teammate`, async () => {
      const w = qaPanel(qaState(), me, QA_SORTED, "shove", false);
      await qaClick(w, "t-mate");
      expect(w.asked).toEqual([]);
      expect(qaUses(w.sent)).toEqual(["hero shove mate"]);
    });
  }

  test("a click on the board asks the same question", async () => {
    for (const [cell, target, questions] of [
      [{ x: 2, y: 1 }, "mate", 1], [{ x: 1, y: 2 }, "foe", 0],
      [{ x: 1, y: 1 }, "hero", 0],
    ] as const) {
      for (const answer of [true, false]) {
        const st = qaState();
        const ui = qaUi("shove");
        const aimed = aimedAt(
          st, QA_PLAYER, ui, ["hero"], cell, QA_SORTED, QA_LAYOUT,
        );
        if (!aimed) throw new Error(`no aim at ${target}`);
        const sent: ClientCommand[] = [];
        const asked: string[] = [];
        sendAimed(st, QA_PLAYER, ui, aimed, (q) => {
          asked.push(q);
          return answer;
        }, async (c) => {
          sent.push(c);
          return ok();
        }, () => {});
        await settle();
        expect(asked).toHaveLength(questions);
        if (questions === 1) {
          expect(asked[0]).toContain("Shove");
          expect(asked[0]).toContain("Mate");
        }
        const went = questions === 0 || answer;
        expect(qaUses(sent)).toEqual(went ? [`hero shove ${target}`] : []);
      }
    }
  });
});

describe("items 3, 5 and 8: own team and what a list lets a player aim at", () => {
  test("onOwnTeam", () => {
    const st = qaState();
    expect(onOwnTeam(st, "hero", "hero")).toBe(true);
    expect(onOwnTeam(st, "hero", "mate")).toBe(true);
    expect(onOwnTeam(st, "hero", "foe")).toBe(false);
    expect(onOwnTeam(st, "hero", "stray")).toBe(false);
    expect(onOwnTeam(st, "stray", "stray")).toBe(true);
    expect(onOwnTeam(st, "stray", "hero")).toBe(false);
    st.Actors.far!.teamId = "";
    expect(onOwnTeam(st, "stray", "far")).toBe(false);
  });

  test("mayAim", () => {
    expect(mayAim(undefined, true)).toBe(true);
    expect(mayAim(undefined, false)).toBe(true);
    expect(mayAim(["own_team"], true)).toBe(true);
    expect(mayAim(["own_team"], false)).toBe(false);
    expect(mayAim(["enemy"], true)).toBe(false);
    expect(mayAim(["enemy"], false)).toBe(true);
    expect(mayAim(["allied"], true)).toBe(false);
    expect(mayAim(["allied"], false)).toBe(true);
    expect(mayAim(["own_team", "allied"], true)).toBe(true);
    expect(mayAim(["own_team", "allied"], false)).toBe(true);
    expect(mayAim(["neutral", "enemy"], true)).toBe(false);
  });
});

import "./support/dom"; // see that module: registers once, keeps real fetch/WebSocket

import { test, expect, beforeEach } from "bun:test";
import { toJson } from "@bufbuild/protobuf";
import { newState, emptyMap, type State, type Team } from "../src/state";
import { ActorKind, Stance } from "../../contract/gen/ts/vtt/v1/events_pb";
import { ClientCommandSchema, type ClientCommand, type CommandResult } from "../../contract/gen/ts/vtt/v1/commands_pb";
import { renderDMConsole } from "../src/view/dm";
import { ok, refused, settle } from "./support/answers";

// Each test names its own teams: the console keeps what was typed and chosen
// across renders, keyed by the team.

beforeEach(() => {
  document.body.replaceChildren();
});

function stateWith(teams: Record<string, Team>): State {
  const st = newState();
  if (Object.keys(teams).length > 0) {
    st.Teams = emptyMap<Team>();
    for (const [id, t] of Object.entries(teams)) st.Teams[id] = t;
  }
  return st;
}

function console_(st: State, answer: CommandResult = ok()) {
  const sent: ClientCommand[] = [];
  const draw = () => {
    const node = renderDMConsole({
      st, participants: [], adventures: [], maps: [], abilities: [],
      guideFor: async () => null, joinLink: null, roster: null, origin: "https://table.example",
      refreshSharing: () => {},
      send: async (c) => {
        sent.push(c);
        return answer;
      },
      rerender: () => {}, notify: () => {}, confirm: () => true,
      doorsArmed: false, toggleDoors: () => {}, catalogue: undefined, places: undefined,
    });
    document.body.replaceChildren(node);
    return node;
  };
  const set = (control: HTMLInputElement | HTMLSelectElement | null, value: string) => {
    if (!control) throw new Error("no such control");
    control.value = value;
    control.dispatchEvent(new Event(control.tagName === "SELECT" ? "change" : "input"));
  };
  return { draw, sent, set, wire: () => sent.map((c) => toJson(ClientCommandSchema, c) as Record<string, unknown>) };
}

const teamsGroup = (node: HTMLElement) =>
  Array.from(node.querySelectorAll<HTMLElement>(".dmgroup")).find((g) => g.querySelector("h3")?.textContent === "Teams") ?? null;
const pair = (node: HTMLElement, a: string, b: string) =>
  node.querySelector<HTMLElement>(`.stance-row[data-pair="${a}:${b}"]`);
const field = <T extends Element>(node: ParentNode | null, f: string) => node?.querySelector<T>(`[data-field="${f}"]`) ?? null;

const THREE = (p: string) => ({
  [`${p}band`]: { Name: "The Band", Stances: { [`${p}watch`]: Stance.ALLIED, [`${p}pack`]: Stance.ENEMY } },
  [`${p}watch`]: { Name: "The Watch", Stances: { [`${p}band`]: Stance.ALLIED, [`${p}pack`]: Stance.NEUTRAL } },
  [`${p}pack`]: { Name: "The Pack", Stances: { [`${p}band`]: Stance.ENEMY, [`${p}watch`]: Stance.NEUTRAL } },
});

// VTT-1295
test("the console lists each team by its name and each pair once with its stance", () => {
  const node = console_(stateWith(THREE("l-"))).draw();
  const g = teamsGroup(node);
  expect(Array.from(g?.querySelectorAll(".team") ?? [], (n) => n.textContent)).toEqual(["The Band", "The Watch", "The Pack"]);
  const rows = Array.from(g?.querySelectorAll<HTMLElement>(".stance-row") ?? []);
  expect(rows.map((r) => [r.dataset["pair"], r.querySelector(".stance-pair")?.textContent,
    r.querySelector<HTMLSelectElement>("select")?.selectedOptions[0]?.textContent])).toEqual([
    ["l-band:l-watch", "The Band and The Watch: allied", "allied"],
    ["l-band:l-pack", "The Band and The Pack: enemies", "enemies"],
    ["l-watch:l-pack", "The Watch and The Pack: neutral", "neutral"],
  ]);
  expect(g?.textContent).not.toContain("l-band");
});

// VTT-1295
test("a pair's row states the stance the campaign holds while another is chosen and not sent", () => {
  const c = console_(stateWith(THREE("h-")));
  c.set(pair(c.draw(), "h-band", "h-pack")?.querySelector<HTMLSelectElement>("select") ?? null, "STANCE_ALLIED");
  const row = pair(c.draw(), "h-band", "h-pack");
  expect(row?.querySelector<HTMLSelectElement>("select")?.value).toBe("STANCE_ALLIED");
  expect(row?.querySelector(".stance-pair")?.textContent).toBe("The Band and The Pack: enemies");
  expect(c.sent).toEqual([]);
});

// VTT-1295
test("a console over a campaign with no team offers Add team and lists none", () => {
  const c = console_(stateWith({}));
  const g = teamsGroup(c.draw());
  expect(g?.querySelectorAll(".team, .stance-row, select").length).toBe(0);
  c.set(field<HTMLInputElement>(g, "add-team-id"), "n-band");
  c.set(field<HTMLInputElement>(g, "add-team-name"), "The Band");
  g?.querySelector<HTMLButtonElement>('[data-action="add-team"]')?.click();
  expect(c.wire()).toEqual([{ requestId: expect.any(String), addTeam: { teamId: "n-band", name: "The Band" } }]);
});

// VTT-1295
test("Add team sends the id, the name and the stance chosen toward each team, and no stance left unchosen", async () => {
  const c = console_(stateWith(THREE("a-")));
  let g = teamsGroup(c.draw());
  const towards = Array.from(g?.querySelectorAll<HTMLSelectElement>("select.add-team-toward") ?? []);
  expect(towards.map((s) => Array.from(s.options, (o) => o.textContent))).toEqual([
    ["toward The Band…", "enemies", "neutral", "allied"],
    ["toward The Watch…", "enemies", "neutral", "allied"],
    ["toward The Pack…", "enemies", "neutral", "allied"],
  ]);
  c.set(field<HTMLInputElement>(g, "add-team-id"), "a-crowd");
  c.set(field<HTMLInputElement>(g, "add-team-name"), "The Crowd");
  c.set(towards[0]!, "STANCE_ENEMY");
  c.set(towards[2]!, "STANCE_ALLIED");
  g?.querySelector<HTMLButtonElement>('[data-action="add-team"]')?.click();
  expect(c.wire()).toEqual([{ requestId: expect.any(String), addTeam: { teamId: "a-crowd", name: "The Crowd",
    stances: [{ teamId: "a-band", stance: "STANCE_ENEMY" }, { teamId: "a-pack", stance: "STANCE_ALLIED" }] } }]);
  await settle();
  g = teamsGroup(c.draw());
  expect(field<HTMLInputElement>(g, "add-team-id")?.value).toBe("");
  expect(field<HTMLInputElement>(g, "add-team-name")?.value).toBe("");
  expect(Array.from(g?.querySelectorAll<HTMLSelectElement>("select.add-team-toward") ?? [], (s) => s.value)).toEqual(["", "", ""]);
});

// VTT-1295
test("a refused Add team keeps what was typed and chosen", async () => {
  const c = console_(stateWith(THREE("r-")), refused("Say how the new team stands to The Watch: enemy, neutral or allied."));
  let g = teamsGroup(c.draw());
  c.set(field<HTMLInputElement>(g, "add-team-id"), "r-crowd");
  c.set(field<HTMLInputElement>(g, "add-team-name"), "The Crowd");
  c.set(g?.querySelector<HTMLSelectElement>("select.add-team-toward") ?? null, "STANCE_NEUTRAL");
  g?.querySelector<HTMLButtonElement>('[data-action="add-team"]')?.click();
  await settle();
  g = teamsGroup(c.draw());
  expect(field<HTMLInputElement>(g, "add-team-id")?.value).toBe("r-crowd");
  expect(field<HTMLInputElement>(g, "add-team-name")?.value).toBe("The Crowd");
  expect(g?.querySelector<HTMLSelectElement>("select.add-team-toward")?.value).toBe("STANCE_NEUTRAL");
});

// VTT-1295
test("Set on a pair sends its two teams and the stance chosen", async () => {
  const c = console_(stateWith(THREE("s-")));
  const node = c.draw();
  const row = pair(node, "s-band", "s-pack");
  expect(Array.from(row?.querySelector("select")?.options ?? [], (o) => [o.value, o.textContent])).toEqual([
    ["STANCE_ENEMY", "enemies"], ["STANCE_NEUTRAL", "neutral"], ["STANCE_ALLIED", "allied"]]);
  c.set(row?.querySelector("select") ?? null, "STANCE_NEUTRAL");
  row?.querySelector<HTMLButtonElement>('[data-action="set-stance"]')?.click();
  pair(node, "s-band", "s-watch")?.querySelector<HTMLButtonElement>('[data-action="set-stance"]')?.click();
  expect(c.wire()).toEqual([
    { requestId: expect.any(String), setStance: { teamA: "s-band", teamB: "s-pack", stance: "STANCE_NEUTRAL" } },
    { requestId: expect.any(String), setStance: { teamA: "s-band", teamB: "s-watch", stance: "STANCE_ALLIED" } },
  ]);
  await settle();
  expect(pair(c.draw(), "s-band", "s-pack")?.querySelector("select")?.value).toBe("STANCE_ENEMY");
});

function withActors(st: State, on: Record<string, [name: string, teamId: string]>): State {
  for (const [actorId, [name, teamId]] of Object.entries(on)) {
    st.Actors[actorId] = {
      actorId, name, moduleId: "", attributes: {}, resources: {}, categories: {}, perValue: {}, controllerId: "", controllerIds: [],
      kind: ActorKind.NON_PARTY, references: {}, teamId,
    };
  }
  return st;
}
const actorRow = (node: HTMLElement, id: string) =>
  node.querySelector<HTMLElement>(`.actor-team-row[data-actor="${id}"]`);

// VTT-1296
test("the console names each actor's team, and says so of an actor on none or on one it does not hold", () => {
  const st = withActors(stateWith(THREE("n-")), {
    "n-ash": ["Ash", "n-pack"], "n-bo": ["Bo", ""], "n-cy": ["Cy", "n-ghosts"], "n-dee": ["Dee", "n-band"],
  });
  const g = teamsGroup(console_(st).draw());
  const rows = Array.from(g?.querySelectorAll<HTMLElement>(".actor-team-row") ?? []);
  expect(rows.map((r) => [r.dataset["actor"], r.querySelector(".actor-team")?.textContent])).toEqual([
    ["n-ash", "Ash is on The Pack"],
    ["n-bo", "Bo is on no team"],
    ["n-cy", "Cy is on a team"],
    ["n-dee", "Dee is on The Band"],
  ]);
  const choices = Array.from(rows[0]!.querySelectorAll("option"), (o) => [o.value, o.textContent]);
  expect(choices).toEqual([["", "team…"], ["n-band", "The Band"], ["n-watch", "The Watch"], ["n-pack", "The Pack"]]);
  expect(rows.map((r) => r.querySelector<HTMLSelectElement>("select")?.value)).toEqual(["", "", "", ""]);
});

test("Set team on an actor's row sends that actor and the team chosen, and an unchosen team as none", async () => {
  const c = console_(withActors(stateWith(THREE("s-")), { "s-ash": ["Ash", "s-pack"], "s-bo": ["Bo", "s-band"] }));
  let node = c.draw();
  c.set(actorRow(node, "s-bo")!.querySelector("select"), "s-watch");
  actorRow(node, "s-bo")!.querySelector<HTMLButtonElement>('[data-action="set-actor-team"]')!.click();
  await settle();
  node = c.draw();
  actorRow(node, "s-ash")!.querySelector<HTMLButtonElement>('[data-action="set-actor-team"]')!.click();
  await settle();
  expect(c.wire().map((w) => w["setActorTeam"])).toEqual([
    { actorId: "s-bo", teamId: "s-watch" },
    { actorId: "s-ash" },
  ]);
  expect(actorRow(c.draw(), "s-bo")!.querySelector<HTMLSelectElement>("select")!.value).toBe("");
});

test("a refused Set team keeps the team chosen", async () => {
  const c = console_(withActors(stateWith(THREE("r-")), { "r-ash": ["Ash", "r-pack"] }), refused("Ash is already on The Pack."));
  const node = c.draw();
  c.set(actorRow(node, "r-ash")!.querySelector("select"), "r-pack");
  actorRow(node, "r-ash")!.querySelector<HTMLButtonElement>('[data-action="set-actor-team"]')!.click();
  await settle();
  expect(actorRow(c.draw(), "r-ash")!.querySelector<HTMLSelectElement>("select")!.value).toBe("r-pack");
});

// VTT-1266
test("Add actor asks the team, blank at first, and sends the one chosen and none when none is", async () => {
  const c = console_(stateWith(THREE("a-")), refused("Say which team."));
  const node = c.draw();
  const team = node.querySelector<HTMLSelectElement>(".add-actor-team");
  expect(Array.from(team?.querySelectorAll("option") ?? [], (o) => [o.value, o.textContent])).toEqual([
    ["", "team…"], ["a-band", "The Band"], ["a-watch", "The Watch"], ["a-pack", "The Pack"]]);
  expect(team?.value).toBe("");
  c.set(field<HTMLInputElement>(node, "actor-id"), "a-joiner");
  c.set(field<HTMLInputElement>(node, "actor-name"), "Joiner");
  c.set(node.querySelector<HTMLSelectElement>(".actor-kind"), "ACTOR_KIND_NON_PARTY");
  const add = node.querySelector<HTMLButtonElement>('[data-action="add-actor"]')!;
  add.click();
  await settle();
  c.set(team, "a-watch");
  add.click();
  await settle();
  expect(c.wire().map((w) => w["addActor"])).toEqual([
    { actor: { actorId: "a-joiner", name: "Joiner", kind: "ACTOR_KIND_NON_PARTY" } },
    { actor: { actorId: "a-joiner", name: "Joiner", kind: "ACTOR_KIND_NON_PARTY", teamId: "a-watch" } }]);
});

test("Set team on one actor's row does not hold back a press on another's", async () => {
  const c = console_(withActors(stateWith(THREE("b-")), { "b-ash": ["Ash", "b-pack"], "b-bo": ["Bo", "b-band"] }));
  const node = c.draw();
  for (const id of ["b-ash", "b-bo"]) {
    c.set(actorRow(node, id)!.querySelector("select"), "b-watch");
    actorRow(node, id)!.querySelector<HTMLButtonElement>('[data-action="set-actor-team"]')!.click();
  }
  await settle();
  expect(c.wire().map((w) => w["setActorTeam"])).toEqual([
    { actorId: "b-ash", teamId: "b-watch" }, { actorId: "b-bo", teamId: "b-watch" }]);
});

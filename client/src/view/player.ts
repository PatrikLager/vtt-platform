// Keep every rule this panel applies — what its sheet holds, what you can
// afford, what is in reach — in player.ts as a tested pure function; none is
// a security boundary, since the server checks each.

import type { ReplyDraft } from "./question";
import type { Ability, CatalogueEntry, ConditionDef, DerivedValue, Me, FormDef, PlaceDef, Property, SheetPage } from "../metadata";
import type { Actor, State, Token } from "../state";
import {
  affordable, armedAim, armedOffer, controlledActors, offersFor, onOwnTeam, readLine, sheetFor, tokenForActor,
  type Aim, type Offer, type ShownSection, tallyText,
} from "../player";
import { moveToken, useAbility, setViewpoint, speakAs, speakOutOfCharacter, addWhisper } from "../commands";
import type { ClientCommand, CommandResult } from "../../../contract/gen/ts/vtt/v1/commands_pb";
import { doorKey } from "../fold";
import { currentSceneId, doorButtonsFor } from "./doors";
import { blocksMove } from "./terrain";
import { namer, type Namer } from "./naming";

export interface PlayerUIState {
  selectedActorId: string;
  selectedAbilityId: string;
  /** The armed ability's reference, stale while none is armed (VTT-1312). */
  selectedReferenceId?: string;
  /** Whether a DM's or an agent's board click works a door instead of moving a token (SPEC-022). */
  doorsArmed: boolean;
  /** The token the pointer is over, by its target button or by its own element (VTT-1227). */
  pointed?: { tokenId: string; onToken: boolean } | undefined;
  /** The name of the sheet's page the panel shows (VTT-838). */
  page?: string;
  // VTT-522
  sayText?: string;
  /** A line the panel sent is unanswered: Send and Enter send nothing (VTT-523). */
  saying?: boolean;
  reply?: ReplyDraft;
  replied?: ReplyDraft["of"];
}

/** PanelLayout is what the window's newest ruleset answer lays out (VTT-845, VTT-1516, VTT-1055). */
export interface PanelLayout {
  sheet?: SheetPage[] | undefined;
  conditions?: ConditionDef[] | undefined;
  freeUsageName?: string | undefined;
  catalogue?: CatalogueEntry[] | undefined;
  places?: PlaceDef[] | undefined;
  forms?: FormDef[] | undefined;
}

/** A player's switch between the party members the gateway lets them watch (VTT-918). */
export interface Switcher {
  actors: readonly { actorId: string; name: string }[];
  onSwitch: (actorId: string) => void;
}

function el(tag: string, cls?: string, text?: string): HTMLElement {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  // Stryker disable next-line ConditionalExpression: only forced true is equivalent
  // and only while n is empty, yet this hides forced false too: drop the directive
  // before n can hold children when this line runs.
  if (text !== undefined) n.textContent = text;
  return n;
}

export { tokenForActor };

/** actingActor is the actor a board click moves and a door button names (VTT-408, VTT-883). */
export function actingActor(st: State, me: Me, ui: PlayerUIState): string {
  return ui.selectedActorId || (controlledActors(st, me.participantId)[0]?.actorId ?? "");
}

/** drawnActor is the id of the actor the panel draws, "" with none to list (VTT-1196). */
export function drawnActor(
  st: State, me: Me, ui: PlayerUIState, switcher?: Switcher | { actors: readonly { actorId: string }[] },
): string {
  const mine = switcher ? switcher.actors : controlledActors(st, me.participantId);
  return mine.length === 0 ? "" : ui.selectedActorId || mine[0]!.actorId;
}

export function renderPlayerPanel(
  st: State,
  me: Me,
  abilities: Ability[],
  ui: PlayerUIState,
  send: (c: ClientCommand) => Promise<CommandResult>,
  rerender: () => void,
  switcher?: Switcher,
  notify?: (msg: string) => void,
  properties?: Property[],
  layout?: PanelLayout,
  derived?: readonly DerivedValue[],
  confirm?: (question: string) => boolean,
): HTMLElement {
  const names = namer(st, [], me.role === "dm" || me.role === "agent", abilities, properties);
  const wrap = el("section", "player");

  const mine = switcher ? switcher.actors : controlledActors(st, me.participantId);
  if (mine.length === 0) {
    wrap.appendChild(el("p", "empty", "You do not control an actor yet."));
    return wrap;
  }
  const actorId = drawnActor(st, me, ui, switcher);
  const actor = st.Actors[actorId];
  const chip = mine.find((a) => a.actorId === actorId);
  // VTT-836
  if (actor) wrap.appendChild(el("h2", undefined, chip ? chip.name || chip.actorId : actor.name || actorId));

  // --- actor selection ---
  const picker = el("div", "row");
  for (const a of mine) {
    const b = el("button", ui.selectedActorId === a.actorId ? "chip sel" : "chip", a.name || a.actorId);
    b.addEventListener("click", () => {
      if (switcher) {
        switcher.onSwitch(a.actorId);
        return;
      }
      ui.selectedActorId = a.actorId;
      ui.selectedAbilityId = "";
      rerender();
    });
    picker.appendChild(b);
  }
  wrap.appendChild(picker);

  const tokenId = tokenForActor(st, actorId);

  if (!actor) return wrap;
  if (tokenId === "") {
    wrap.appendChild(el("p", "empty", "That actor has no token on the board yet."));
  }

  const pages = sheetFor(actor, st.Conditions[actorId] ?? [], abilities, properties, layout?.conditions, layout?.sheet,
    layout?.catalogue, layout?.places, derived, layout?.forms);
  const page = pages.find((p) => p.name === ui.page) ?? pages[0]!;
  if (pages.length > 1) {
    const tabs = el("div", "tabs");
    for (const p of pages) {
      const b = el("button", p === page ? "tab sel" : "tab", p.name);
      b.addEventListener("click", () => {
        ui.page = p.name;
        rerender();
      });
      tabs.appendChild(b);
    }
    wrap.appendChild(tabs);
  }
  const sheet = el("div", "sheet");
  let offered = false;
  const button = (o: Offer) => {
    offered = true;
    const ab = o.ability;
    const can = affordable(ab, actor, o.referenceId);
    const held = o.entry ? tallyText(actor.references[o.referenceId]!, layout?.catalogue, layout?.forms) : "";
    const b = el("button", armedOffer([o], ui) ? "chip sel" : "chip", offerLabel(o));
    // Show an unaffordable ability disabled, never hide it (VTT-1120).
    (b as HTMLButtonElement).disabled = !can || tokenId === "";
    b.title = buttonTitle(ab.description, costTitle(ab, actor, names, can, held, layout?.freeUsageName));
    b.addEventListener("click", () => {
      ui.selectedAbilityId = armedOffer([o], ui) ? "" : ab.id;
      ui.selectedReferenceId = o.referenceId;
      rerender();
    });
    return b;
  };
  for (const s of page.sections) {
    sheet.appendChild(el("h3", undefined, s.name));
    sheet.appendChild(drawSection(s, button));
  }
  wrap.appendChild(sheet);

  // --- targets, when an ability is armed ---
  const aim = armedAim(st, actorId, abilities, layout?.places, layout?.catalogue, ui, me.role === "player");
  if (aim && tokenId !== "") {
    if (aim.reach !== undefined) {
      wrap.appendChild(el("h3", undefined, `Targets (range ${aim.reach})`));
      // VTT-1234
      if (!ui.doorsArmed) wrap.appendChild(el("p", "hint", "Click a marked token, or a button below."));
      const list = el("div", "row");
      for (const target of aim.tokens) {
        const b = el("button", "chip", names.token(target.ID));
        b.dataset["action"] = "use-ability";
        b.dataset["targetToken"] = target.ID;
        b.addEventListener("click", () => sendAimed(st, me, ui, { aim, target }, confirm, send, rerender));
        list.appendChild(b);
      }
      // Add no empty-state: a list with no button is drawn as it is (SPEC-031).
      wrap.appendChild(list);
    }
  } else if (tokenId !== "") {
    // VTT-1228
    wrap.appendChild(el("p", "hint", `Click the board to move.${offered ? " Choose an ability, then its target." : ""}`));
  }

  // VTT-881 VTT-883 VTT-886
  const doors = doorButtonsFor(st, me, actingActor(st, me, ui));
  if (doors.length > 0) {
    const row = el("div", "row doors");
    for (const d of doors) {
      const b = el("button", "chip", d.label);
      b.dataset["action"] = "work-door";
      b.addEventListener("click", () => void send(d.command()));
      row.appendChild(b);
    }
    wrap.appendChild(row);
  }

  // VTT-532 VTT-540
  if (me.role !== "player") return wrap;
  wrap.appendChild(el("h3", undefined, "Say something"));
  const form = el("div", "say");
  const text = document.createElement("input");
  text.placeholder = "say something, /ooc to step out of character, /dm to whisper to the DM";
  text.className = "text";
  text.dataset["field"] = "say-text";
  text.value = ui.sayText ?? "";
  text.addEventListener("input", () => {
    ui.sayText = text.value;
  });
  const send3 = el("button", "chip", "Send");
  send3.dataset["action"] = "add-narration";
  // VTT-524 VTT-595 VTT-596
  const submit = () => {
    if (ui.saying) return;
    const line = readLine(text.value);
    if (line.kind === "whisper") return void notify?.("Whisper to the DM with /dm text.");
    if (line.kind === "toDM" && line.text === "") return void notify?.("Say what to whisper: /dm text.");
    if (line.text === "") return;
    ui.saying = true;
    const command = line.kind === "toDM" ? addWhisper(line.text, [], actorId)
      : line.kind === "ooc" ? speakOutOfCharacter(line.text)
      : speakAs(line.text, actorId);
    const said = send(command);
    void said
      .then((res) => {
        if (!res.ok) return;
        text.value = "";
        ui.sayText = "";
        rerender();
      }, (e: unknown) => console.error(e))
      .finally(() => {
        ui.saying = false;
      });
  };
  send3.addEventListener("click", submit);
  text.addEventListener("keydown", (e) => {
    if ((e as KeyboardEvent).key === "Enter") submit();
  });
  form.append(text, send3);
  wrap.appendChild(form);

  return wrap;
}

// VTT-1122
function offerLabel(o: Offer): string {
  const name = abilityName(o);
  return o.entry ? `${name} — ${o.entry.name || o.entry.id}` : name;
}

function abilityName(o: Offer): string {
  return o.ability.name || o.ability.id;
}

// VTT-1515
function buttonTitle(description: string | undefined, costLine: string): string {
  return [description ?? "", costLine].filter((part) => part !== "").join("\n");
}

// VTT-1514 VTT-1515 VTT-1516 VTT-1517
function costTitle(
  ab: Ability, actor: Actor, names: Namer, can: boolean, held: string, freeUsageName: string | undefined,
): string {
  const short = can ? "" : " — not enough";
  if (ab.usage.kind === "tally") return `${held}, costs ${ab.usage.cost ?? 1}${short}`;
  const cost = ab.usage.kind === "atWill" ? freeUsageName ?? "" : resourceCost(ab, actor, names) + short;
  return [cost, held].filter((part) => part !== "").join("\n");
}

function resourceCost(ab: Ability, actor: Actor, names: Namer): string {
  const key = ab.usage.resource ?? "";
  const held = actor.resources[key];
  const amount = held ? ` ${held.current}/${held.max}` : "";
  return `${names.resource(key)}${amount}, costs ${ab.usage.cost ?? 0}`;
}

// VTT-839 VTT-842 VTT-1055 VTT-1121 VTT-1194 VTT-1217
function drawSection(s: ShownSection, button: (o: Offer) => HTMLElement): HTMLElement {
  switch (s.kind) {
    case "values": {
      const list = el("div", "values");
      for (const v of s.values) {
        const n = v.parts ? el("span", "value derived") : el("span", "value", `${v.name} ${v.text}`);
        if (v.parts) {
          n.appendChild(el("span", "total", v.text === "" ? v.name : `${v.name} ${v.text}`));
          for (const part of v.parts) n.appendChild(el("span", "part", `${part.name} ${part.text}`));
        }
        if (v.title !== "") n.title = v.title;
        list.appendChild(n);
      }
      return list;
    }
    case "conditions": {
      const list = el("div", "conditions");
      for (const c of s.conditions) {
        const n = el("span", "condition", c.name);
        if (c.title !== "") n.title = c.title;
        list.appendChild(n);
      }
      return list;
    }
    case "abilities": {
      const row = el("div", "row");
      for (const o of s.offers) row.appendChild(button(o));
      return row;
    }
    case "places": {
      const list = el("div", "references");
      for (const r of s.references) {
        // VTT-1075
        const detail = [r.place, r.state, r.tally].filter((part) => part !== "");
        const n = el("span", "reference", detail.length === 0 ? r.name : `${r.name} (${detail.join(", ")})`);
        if (r.title !== "") n.title = r.title;
        list.appendChild(n);
      }
      return list;
    }
  }
}

/** Build the move command for a board click, or null when it is not actionable. */
export function moveCommandFor(
  st: State,
  me: Me,
  ui: PlayerUIState,
  cell: { x: number; y: number },
  abilities: readonly Ability[],
  layout: PanelLayout,
): ClientCommand | null {
  if (controlledActors(st, me.participantId).length === 0) return null;
  const actorId = actingActor(st, me, ui);
  const tokenId = tokenForActor(st, actorId);
  if (tokenId === "") return null;
  // Send no move while a pair is armed: aimedAt reads that click (VTT-1221).
  // Keep a pair the sheet does not hold unarmed (VTT-1162).
  const actor = st.Actors[actorId];
  if (ui.selectedAbilityId !== "" && actor && armedOffer(offersFor(abilities, actor, layout.places, layout.catalogue), ui)) {
    return null;
  }
  return moveToken(tokenId, cell);
}

/** Aimed is one use aimed at a token (VTT-1221). */
export interface Aimed {
  aim: Aim;
  target: Token;
}

export function seenScene(st: State, cell: { x: number; y: number }) {
  const scene = st.Scenes[currentSceneId(st)];
  return scene && (scene.Visible === undefined || scene.Visible[doorKey(cell.x, cell.y)]) ? scene : undefined;
}

function windowAim(
  st: State, me: Me, ui: PlayerUIState, watchable: readonly string[] | undefined, abilities: readonly Ability[], layout: PanelLayout,
): Aim | undefined {
  const switcher = watchable && { actors: watchable.map((actorId) => ({ actorId })) };
  return armedAim(st, drawnActor(st, me, ui, switcher), abilities, layout.places, layout.catalogue, ui, me.role === "player");
}

/** aimableTokens answers the ids of the tokens the board marks as within the armed reach (VTT-1473). */
export function aimableTokens(
  st: State, me: Me, ui: PlayerUIState, watchable: readonly string[] | undefined, abilities: readonly Ability[], layout: PanelLayout,
): ReadonlySet<string> {
  const aim = ui.doorsArmed ? undefined : windowAim(st, me, ui, watchable, abilities, layout);
  return new Set(aim?.tokens.map((t) => t.ID));
}

const TARGET_BUTTON = "[data-target-token]";
const AIMABLE_TOKEN = ".token.aimable";

/** markAim sets the aim mark from ui.pointed; call it after every repaint of root (VTT-1227). */
export function markAim(root: HTMLElement, ui: PlayerUIState): void {
  for (const e of Array.from(root.querySelectorAll(".token.aim, [data-target-token].aim"))) e.classList.remove("aim");
  const pointed = ui.pointed;
  if (!pointed) return;
  const button = Array.from(root.querySelectorAll<HTMLElement>(TARGET_BUTTON))
    .find((b) => b.dataset["targetToken"] === pointed.tokenId);
  const token = Array.from(root.querySelectorAll<HTMLElement>(pointed.onToken ? AIMABLE_TOKEN : ".token"))
    .find((t) => t.dataset["tokenId"] === pointed.tokenId);
  if (!button || (pointed.onToken && !token)) {
    ui.pointed = undefined;
    return;
  }
  button.classList.add("aim");
  token?.classList.add("aim");
}

/** watchAim links a target button and its token under the pointer. Call it once per root (VTT-1227). */
export function watchAim(root: HTMLElement, ui: PlayerUIState): void {
  root.addEventListener("mouseover", (ev) => {
    const over = ev.target as Element;
    const button = over.closest<HTMLElement>(TARGET_BUTTON);
    const token = over.closest<HTMLElement>(".token");
    ui.pointed = button
      ? { tokenId: button.dataset["targetToken"]!, onToken: false }
      : token ? { tokenId: token.dataset["tokenId"]!, onToken: true } : undefined;
    markAim(root, ui);
  });
  root.addEventListener("mouseout", () => {
    ui.pointed = undefined;
    markAim(root, ui);
  });
}

/** aimedAt answers the use a board click aims, watchable a player's alone (VTT-1221, VTT-1222). */
export function aimedAt(
  st: State,
  me: Me,
  ui: PlayerUIState,
  watchable: readonly string[] | undefined,
  cell: { x: number; y: number },
  abilities: readonly Ability[],
  layout: PanelLayout,
): Aimed | null {
  if (ui.doorsArmed || !seenScene(st, cell)) return null;
  const aim = windowAim(st, me, ui, watchable, abilities, layout);
  if (!aim) return null;
  const sceneId = currentSceneId(st);
  const here = aim.tokens.filter((t) => t.SceneID === sceneId && t.X === cell.x && t.Y === cell.y);
  return here.length === 1 ? { aim, target: here[0]! } : null;
}

/**
 * sendAimed sends a use and disarms, a player first asked about another actor of
 * the own team when the ability may be aimed at an enemy (VTT-1310, VTT-1311,
 * VTT-1312). Send every aimed use through it, and hand a player's window a confirm.
 */
export function sendAimed(
  st: State,
  me: Me,
  ui: PlayerUIState,
  aimed: Aimed,
  confirm: ((question: string) => boolean) | undefined,
  send: (c: ClientCommand) => Promise<CommandResult>,
  rerender: () => void,
): void {
  const { aim, target } = aimed;
  const teammate = target.ActorID !== aim.actorId && onOwnTeam(st, aim.actorId, target.ActorID);
  if (me.role === "player" && teammate && aim.offer.ability.aimAt?.includes("enemy")) {
    const name = namer(st, [], false, undefined).token(target.ID);
    if (confirm === undefined || !confirm(`Use ${abilityName(aim.offer)} on ${name}?`)) return;
  }
  void send(useAbility(aim.actorId, aim.offer.ability.id, [target.ActorID], aim.offer.referenceId));
  ui.selectedAbilityId = "";
  rerender();
}

/**
 * A player's board click: nothing unseen (VTT-935) or with a pair armed (VTT-1222);
 * a switch to a listed party member's token there (VTT-1472); nothing on the watched
 * one's own token, nor where blocksMove is true (VTT-936); else a move (VTT-939).
 */
export function playerClickFor(
  st: State,
  me: Me,
  ui: PlayerUIState,
  watchable: readonly string[],
  cell: { x: number; y: number },
  abilities: readonly Ability[],
  layout: PanelLayout,
): ClientCommand | null {
  const sceneId = currentSceneId(st);
  const scene = seenScene(st, cell);
  if (!scene || windowAim(st, me, ui, watchable, abilities, layout)) return null;
  const here = Object.values(st.Tokens)
    .filter((t) => t.SceneID === sceneId && t.X === cell.x && t.Y === cell.y)
    .map((t) => t.ActorID);
  const others = watchable.filter((id) => id !== ui.selectedActorId && here.includes(id)).sort();
  if (others.length > 0) return setViewpoint(others[0]!);
  if (here.includes(ui.selectedActorId) || blocksMove(scene, cell)) return null;
  return moveCommandFor(st, me, ui, cell, abilities, layout);
}

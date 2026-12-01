// Keep every rule this panel applies — what its sheet holds, what you can
// afford, what is in reach — in player.ts as a tested pure function; none is
// a security boundary, since the server checks each.
// Offer every token in range, your own included: the ruleset format has no
// target kind, and the server refuses an illegal use.

import type { Ability, CatalogueEntry, ConditionDef, DerivedValue, Me, PlaceDef, Property, SheetPage } from "../metadata";
import type { Actor, State } from "../state";
import {
  affordable, armedOffer, controlledActors, offersFor, reachOf, readLine, sheetFor, targetableTokens, type Offer, type ShownSection,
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
  /** The armed ability's reference, stale while none is armed (VTT-1123). */
  selectedReferenceId?: string;
  /** Whether a DM's or an agent's board click works a door instead of moving a token (SPEC-022). */
  doorsArmed: boolean;
  /** The name of the sheet's page the panel shows (VTT-838). */
  page?: string;
  // VTT-522
  sayText?: string;
  /** A line the panel sent is unanswered: Send and Enter send nothing (VTT-523). */
  saying?: boolean;
}

/** PanelLayout is what the window's newest ruleset answer lays out (VTT-845, VTT-855, VTT-1055). */
export interface PanelLayout {
  sheet?: SheetPage[] | undefined;
  conditions?: ConditionDef[] | undefined;
  freeUsageName?: string | undefined;
  catalogue?: CatalogueEntry[] | undefined;
  places?: PlaceDef[] | undefined;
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

/** The token this actor currently occupies, if any. */
export function tokenForActor(st: State, actorId: string): string {
  const t = Object.values(st.Tokens).find((tok) => tok.ActorID === actorId);
  return t?.ID ?? "";
}

/** actingActor is the actor a board click moves and a door button names (VTT-408, VTT-883). */
export function actingActor(st: State, me: Me, ui: PlayerUIState): string {
  return ui.selectedActorId || (controlledActors(st, me.participantId)[0]?.actorId ?? "");
}

/** drawnActor is the id of the actor the panel draws, "" with none to list (VTT-1196). */
export function drawnActor(st: State, me: Me, ui: PlayerUIState, switcher?: Switcher): string {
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
    layout?.catalogue, layout?.places, derived);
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
  const button = (o: Offer) => {
    const ab = o.ability;
    const can = affordable(ab, actor);
    const b = el("button", armedOffer([o], ui) ? "chip sel" : "chip", offerLabel(o));
    // Show an unaffordable ability disabled, never hide it (VTT-1120).
    (b as HTMLButtonElement).disabled = !can || tokenId === "";
    b.title = buttonTitle(ab.description, costTitle(ab, actor, names, can, layout?.freeUsageName));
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
  const armed = armedOffer(offersFor(abilities, actor, layout?.places, layout?.catalogue), ui);
  if (armed && tokenId !== "") {
    const reach = reachOf(armed);
    if (reach !== undefined) {
      wrap.appendChild(el("h3", undefined, `Targets (range ${reach})`));
      const list = el("div", "row");
      for (const t of targetableTokens(st, tokenId, reach)) {
        const b = el("button", "chip", names.token(t.ID));
        b.dataset["action"] = "use-ability";
        b.addEventListener("click", () => {
          void send(useAbility(actorId, armed.ability.id, [t.ActorID], armed.referenceId));
          ui.selectedAbilityId = "";
          rerender();
        });
        list.appendChild(b);
      }
      // Add no empty-state: the acting token is always listed, as no reach is
      // negative (compileTargeting, VTT-1094).
      wrap.appendChild(list);
    }
  } else if (tokenId !== "") {
    wrap.appendChild(el("p", "hint", "Click the board to move."));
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
  const name = o.ability.name || o.ability.id;
  return o.entry ? `${name} — ${o.entry.name || o.entry.id}` : name;
}

// VTT-854
function buttonTitle(description: string | undefined, costLine: string): string {
  return [description ?? "", costLine].filter((part) => part !== "").join("\n");
}

// VTT-844 VTT-855
function costTitle(ab: Ability, actor: Actor, names: Namer, can: boolean, freeUsageName: string | undefined): string {
  if (ab.usage.kind !== "resource") return freeUsageName ?? "";
  const key = ab.usage.resource ?? "";
  const held = actor.resources[key];
  const amount = held ? ` ${held.current}/${held.max}` : "";
  return `${names.resource(key)}${amount}, costs ${ab.usage.cost ?? 0}${can ? "" : " — not enough"}`;
}

// VTT-839 VTT-842 VTT-1055 VTT-1121 VTT-1194 VTT-1217
function drawSection(s: ShownSection, button: (o: Offer) => HTMLElement): HTMLElement {
  switch (s.kind) {
    case "values": {
      const list = el("div", "values");
      for (const v of s.values) {
        const n = v.parts ? el("span", "value derived") : el("span", "value", `${v.name} ${v.text}`);
        if (v.parts) {
          n.appendChild(el("span", "total", `${v.name} ${v.text}`));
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
        const detail = [r.place, r.state].filter((part) => part !== "");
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
  // An armed ability means the click is aimed, not a move; targeting is
  // handled by the target buttons so a stray board click cannot fire it. Keep
  // a pair the sheet does not hold unarmed (VTT-1162).
  const actor = st.Actors[actorId];
  if (ui.selectedAbilityId !== "" && actor && armedOffer(offersFor(abilities, actor, layout.places, layout.catalogue), ui)) {
    return null;
  }
  return moveToken(tokenId, cell);
}

/**
 * A player's board click: nothing where a held Visible omits the square (VTT-935);
 * a switch to a listed party member's token there (VTT-940); nothing on the watched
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
  const scene = st.Scenes[sceneId];
  if (!scene || (scene.Visible !== undefined && !scene.Visible[doorKey(cell.x, cell.y)])) return null;
  const here = Object.values(st.Tokens)
    .filter((t) => t.SceneID === sceneId && t.X === cell.x && t.Y === cell.y)
    .map((t) => t.ActorID);
  const others = watchable.filter((id) => id !== ui.selectedActorId && here.includes(id)).sort();
  if (others.length > 0) return setViewpoint(others[0]!);
  if (here.includes(ui.selectedActorId) || blocksMove(scene, cell)) return null;
  return moveCommandFor(st, me, ui, cell, abilities, layout);
}

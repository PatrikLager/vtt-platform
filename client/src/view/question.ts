// The form an open question is replied to in (SPEC-022). The server judges each
// reply again: nothing here is a security boundary.

import type { Ability, CatalogueEntry, FormDef, Me, PlaceDef } from "../metadata";
import type { State, Token } from "../state";
import type { ClientCommand, CommandResult } from "../../../contract/gen/ts/vtt/v1/commands_pb";
import { Question_Kind, type Question, type Question_Item, type UseAsked } from "../../../contract/gen/ts/vtt/v1/events_pb";
import { breakOffUse, replyToQuestion } from "../commands";
import { onOwnTeam, tallyText, tokenForActor } from "../player";
import { currentSceneId } from "./doors";
import { namer } from "./naming";
import { seenScene, type PlayerUIState } from "./player";

/** ReplyDraft is what is chosen and written for the one question `of` names, across repaints. */
export interface ReplyDraft {
  of: string;
  chosen: Set<string>;
  text: string;
}

/** Asking is what the form of an open question is drawn from and replies through. */
export interface Asking {
  st: State;
  me: Me;
  ui: PlayerUIState;
  abilities: readonly Ability[];
  catalogue?: readonly CatalogueEntry[] | undefined;
  places?: readonly PlaceDef[] | undefined;
  forms?: readonly FormDef[] | undefined;
  send: (c: ClientCommand) => Promise<CommandResult>;
  rerender: () => void;
  notify: (msg: string) => void;
  confirm: (question: string) => boolean;
}

type Open = UseAsked & { question: Question };
type Reply = Omit<Parameters<typeof replyToQuestion>[1], "ordinal" | "$typeName">;

function el(tag: string, cls?: string, text?: string): HTMLElement {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text !== undefined) n.textContent = text;
  return n;
}

const leads = (me: Me): boolean => me.role === "dm" || me.role === "agent";

/** questionFor answers the open question this window may reply to (VTT-1459, VTT-1460). */
export function questionFor(st: State, me: Me, ui: PlayerUIState): Open | undefined {
  const open = st.Waiting;
  if (!open?.question) return undefined;
  const asked = open.question.askedActorId;
  const watched = me.role === "player" && asked !== "" && asked === ui.selectedActorId;
  return leads(me) || watched ? (open as Open) : undefined;
}

/** offeredTokens answers the ids of the tokens the board marks for an open question, undefined with none to mark. */
export function offeredTokens(st: State, me: Me, ui: PlayerUIState): ReadonlySet<string> | undefined {
  const q = ui.doorsArmed ? undefined : questionFor(st, me, ui)?.question;
  if (q?.kind !== Question_Kind.TARGET) return undefined;
  return new Set(Object.values(st.Tokens).filter((t) => q.targetIds.includes(t.ActorID)).map((t) => t.ID));
}

/** offeredAt answers the one offered token a board click lands on. */
export function offeredAt(st: State, me: Me, ui: PlayerUIState, cell: { x: number; y: number }): Token | undefined {
  const offered = offeredTokens(st, me, ui);
  if (!offered || !seenScene(st, cell)) return undefined;
  const here = Object.values(st.Tokens)
    .filter((t) => offered.has(t.ID) && t.SceneID === currentSceneId(st) && t.X === cell.x && t.Y === cell.y);
  return here.length === 1 ? here[0] : undefined;
}

function reply(a: Asking, open: Open, given: Reply): void {
  const of = keyOf(open);
  if (a.ui.replied === of) return;
  a.ui.replied = of;
  const again = () => {
    if (a.ui.replied === of) delete a.ui.replied;
  };
  void a.send(replyToQuestion(open.useId, { ordinal: open.question.ordinal, ...given }))
    .then((res) => {
      if (!res.ok) again();
    }, (e: unknown) => {
      again();
      console.error(e);
    });
}

/** replyWith replies with the actor of an offered token. Send every chosen target through chooseTarget. */
export function replyWith(a: Asking, token: Token): void {
  const open = questionFor(a.st, a.me, a.ui);
  if (open) chooseTarget(a, open, token.ActorID);
}

// Ask a player first about another of the own team, as sendAimed does (VTT-1310).
function chooseTarget(a: Asking, open: Open, targetId: string): void {
  const asked = open.question.askedActorId;
  const teammate = targetId !== asked && onOwnTeam(a.st, asked, targetId);
  if (a.ui.replied === keyOf(open)) return;
  if (a.me.role === "player" && teammate && open.question.aimsAtEnemy) {
    if (!a.confirm(`Choose ${nameTarget(a, targetId)}?`)) return;
  }
  reply(a, open, { targetId });
}

// Link the token the board draws: an actor may hold one on another scene too.
function tokenHere(st: State, actorId: string): string {
  const here = Object.values(st.Tokens).find((t) => t.ActorID === actorId && t.SceneID === currentSceneId(st));
  return here?.ID ?? tokenForActor(st, actorId);
}

function nameTarget(a: Asking, actorId: string): string {
  const names = namer(a.st, [], leads(a.me), a.abilities);
  const tokenId = tokenHere(a.st, actorId);
  return tokenId === "" ? names.actor(actorId) : names.token(tokenId);
}

function nameItem(a: Asking, q: Question, i: Question_Item): string {
  const place = a.places?.find((p) => p.key === i.place)?.name || i.place;
  const own = q.sheetActorId === q.askedActorId ? a.st.Actors[q.sheetActorId]?.references[i.referenceId] : undefined;
  const tally = own ? tallyText(own, a.catalogue, a.forms) : "";
  return `${i.name} (${[place, tally].filter((part) => part !== "").join(", ")})`;
}

const keyOf = (open: Open): string => JSON.stringify([open.useId, open.question.ordinal]);

// Keep a draft for its own question alone: the next one starts empty.
function draftOf(ui: PlayerUIState, open: Open): ReplyDraft {
  const of = keyOf(open);
  if (ui.reply?.of !== of) ui.reply = { of, chosen: new Set(), text: "" };
  return ui.reply;
}

function button(label: string, action: string, press: () => void): HTMLButtonElement {
  const b = el("button", "chip", label) as HTMLButtonElement;
  b.dataset["action"] = action;
  b.addEventListener("click", press);
  return b;
}

function row(...nodes: HTMLElement[]): HTMLElement {
  const r = el("div", "row");
  r.append(...nodes);
  return r;
}

/** renderQuestion draws the open question and a way to reply to it, for a window that may (VTT-1459, VTT-1460). */
export function renderQuestion(a: Asking): HTMLElement | undefined {
  const open = questionFor(a.st, a.me, a.ui);
  if (!open) return undefined;
  const q = open.question;
  const names = namer(a.st, [], leads(a.me), a.abilities);
  const abilityId = open.soFar?.abilityId ?? "";
  const ability = names.knowsAbility(abilityId) ? names.ability(abilityId) : "an ability";
  const user = names.actor(open.soFar?.actorId);

  const wrap = el("section", "question");
  wrap.appendChild(el("h3", undefined, `${user} uses ${ability}`));
  if (leads(a.me)) {
    wrap.appendChild(el("p", "hint", `Asked of ${q.askedActorId === "" ? "the DM" : names.actor(q.askedActorId)}.`));
  }
  if (q.aboutTargetId !== "") wrap.appendChild(el("p", "hint", `About ${nameTarget(a, q.aboutTargetId)}.`));
  wrap.appendChild(el("p", "wording", q.wording));
  wrap.append(...form(a, open));
  if (leads(a.me)) {
    wrap.appendChild(row(button("Break off", "break-off-use", () => {
      if (a.confirm(`Break off ${ability}, used by ${user}? Nothing comes of it.`)) void a.send(breakOffUse(open.useId));
    })));
  }
  return wrap;
}

function form(a: Asking, open: Open): HTMLElement[] {
  const q = open.question;
  const draft = draftOf(a.ui, open);
  switch (q.kind) {
    case Question_Kind.ONE:
    case Question_Kind.RULING:
      return [row(...q.options.map((o) => button(o.name, "reply", () => reply(a, open, { option: o.label }))))];
    case Question_Kind.SEVERAL:
      return several(a, open, draft);
    case Question_Kind.NUMBER: {
      const low = q.atLeast?.value ?? 0, high = q.atMost?.value ?? 0;
      const box = document.createElement("input");
      box.type = "number";
      box.min = String(low);
      box.max = String(high);
      written(box, "reply-number", draft);
      const send = button("Reply", "reply", () => {
        const number = Number(box.value);
        if (box.value.trim() === "" || !Number.isInteger(number) || number < low || number > high) {
          return a.notify(`Choose a number from ${low} to ${high}.`);
        }
        reply(a, open, { number });
      });
      return [el("p", "hint", `From ${low} to ${high}.`), row(box, send)];
    }
    case Question_Kind.TARGET:
      return [row(...q.targetIds.map((id) => {
        const b = button(nameTarget(a, id), "reply", () => chooseTarget(a, open, id));
        const tokenId = tokenHere(a.st, id);
        if (tokenId !== "") b.dataset["targetToken"] = tokenId;
        return b;
      }))];
    case Question_Kind.TEXT: {
      const box = document.createElement("textarea");
      written(box, "reply-text", draft);
      return [row(box, button("Reply", "reply", () => reply(a, open, { text: box.value })))];
    }
    case Question_Kind.ITEM:
      return [row(...q.items.map((i) => button(nameItem(a, q, i), "reply", () => reply(a, open, { referenceId: i.referenceId }))))];
    case Question_Kind.UNSPECIFIED:
      return [];
  }
}

function written(box: HTMLInputElement | HTMLTextAreaElement, field: string, draft: ReplyDraft): void {
  box.dataset["field"] = field;
  box.value = draft.text;
  box.addEventListener("input", () => {
    draft.text = box.value;
  });
}

function several(a: Asking, open: Open, draft: ReplyDraft): HTMLElement[] {
  const q = open.question;
  const spent = q.options.reduce((sum, o) => sum + (draft.chosen.has(o.label) ? o.cost?.value ?? 0 : 0), 0);
  const choices = q.options.map((o) => {
    const b = button(o.cost ? `${o.name} (${o.cost.value})` : o.name, "choose", () => {
      if (!draft.chosen.delete(o.label)) draft.chosen.add(o.label);
      a.rerender();
    });
    b.classList.toggle("sel", draft.chosen.has(o.label));
    return b;
  });
  const send = button("Reply", "reply", () => {
    reply(a, open, { options: q.options.map((o) => o.label).filter((label) => draft.chosen.has(label)) });
  });
  send.disabled = q.budget !== undefined && draft.chosen.size > 0 && spent > q.budget.value;
  const sum = q.budget ? [el("p", "hint", `${spent} of ${q.budget.value} spent.`)] : [];
  return [row(...choices), ...sum, row(send)];
}

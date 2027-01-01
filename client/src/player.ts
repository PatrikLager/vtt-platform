// Player-side rules: what you control, are offered, can afford and can reach.
//
// These decide what the UI OFFERS. The server decides what is allowed — every
// one of these checks is mirrored by an authoritative one behind the wire, and
// none of them is a security boundary. Their job is to keep a player from
// firing commands that will bounce, not to enforce anything.

import type { Actor, ActorCondition, State, Token } from "./state";
import type {
  Ability, CatalogueEntry, ConditionDef, DerivedValue, Me, FormDef, PlaceDef, Property, Relation, SheetPage, SheetUsage,
} from "./metadata";
import type { Point } from "./commands";

/** The actors this participant controls. */
export function controlledActors(st: State, participantId: string): Actor[] {
  // An empty participantId matches nothing: an uncontrolled actor has an EMPTY
  // control set, and an empty id must never be treated as a member of it, or
  // an unidentified viewer would appear to control every NPC on the board.
  // Mirrors gateway/authz.go's controls(), which makes the same refusal.
  if (participantId === "") return [];
  return Object.values(st.Actors)
    // MEMBERSHIP, not equality with the mirror. controllerId holds only
    // controllerIds[0], so comparing against it hid a SHARED character from
    // its second controller entirely — while the gateway (T3) would happily
    // let that same player move it. The client refused to show a character
    // the server had already authorised.
    .filter((a) => a.controllerIds.includes(participantId))
    .sort((a, b) => (a.actorId < b.actorId ? -1 : a.actorId > b.actorId ? 1 : 0));
}

/** Offer is one ability the panel offers, through one reference (VTT-1120). */
export interface Offer {
  ability: Ability;
  /** The reference whose entry is the item, or "" for an ability naming none. */
  referenceId: string;
  /** That reference's entry in the window's catalogue, absent with no item. */
  entry?: CatalogueEntry;
}

/** offersFor answers what the panel offers actor, by its references (VTT-1120). */
export function offersFor(
  abilities: readonly Ability[],
  actor: Actor,
  places: readonly PlaceDef[] | undefined,
  catalogue: readonly CatalogueEntry[] | undefined,
): Offer[] {
  const ids = Object.keys(actor.references).sort();
  const held = (a: Ability) => ids.some((id) => {
    const r = actor.references[id]!;
    return r.entryId === a.id && holdsAbilities(places, r.place);
  });
  return abilities.filter(held).flatMap((ability): Offer[] => {
    const item = ability.item;
    if (!item) return [{ ability, referenceId: "" }];
    return ids.flatMap((referenceId): Offer[] => {
      const r = actor.references[referenceId]!;
      const entry = catalogue?.find((e) => e.id === r.entryId);
      if (r.place !== item.place || entry?.form !== item.form) return [];
      return [{ ability, referenceId, entry }];
    });
  });
}

/** armedOffer answers the offer a selection arms, if any (VTT-1312, VTT-1162). */
export function armedOffer(
  offers: readonly Offer[],
  selection: { selectedAbilityId: string; selectedReferenceId?: string | undefined },
): Offer | undefined {
  return offers.find((o) => o.ability.id === selection.selectedAbilityId
    && o.referenceId === (selection.selectedReferenceId ?? ""));
}

/** holdsAbilities answers whether the window's places mark key as holding abilities (VTT-1120, VTT-1140). */
export function holdsAbilities(places: readonly PlaceDef[] | undefined, key: string): boolean {
  return places?.some((p) => p.key === key && p.abilities) === true;
}

/** tallyOf answers what the form of an entry calls the tally its items keep, if they keep one (VTT-1509). */
export function tallyOf(
  entryId: string, catalogue: readonly CatalogueEntry[] | undefined, forms: readonly FormDef[] | undefined,
): string | undefined {
  const form = catalogue?.find((e) => e.id === entryId)?.form;
  return forms?.find((f) => f.key === form)?.tally?.name;
}

/** tallyText writes a reference's tally under its form's name, "" for one that keeps none (VTT-1509). */
export function tallyText(
  r: { entryId: string; tally?: number | undefined },
  catalogue: readonly CatalogueEntry[] | undefined, forms: readonly FormDef[] | undefined,
): string {
  return r.tally === undefined ? "" : `${tallyOf(r.entryId, catalogue, forms) || "tally"} ${r.tally}`;
}

/** reachOf answers how far o aims, or undefined with no reach (VTT-1313). */
export function reachOf(o: Offer): number | undefined {
  const key = o.ability.rangeFrom;
  if (key === undefined) return o.ability.range;
  const v = o.entry?.values[key];
  return typeof v === "number" ? v : undefined;
}

/** ShownValue is one value as the sheet shows it: named, written and titled, with its parts when it has them (VTT-1194, VTT-1426). */
export interface ShownValue {
  key: string;
  name: string;
  text: string;
  title: string;
  parts?: { name: string; text: string }[];
}

/** ShownCondition is one condition as the sheet shows it. */
export interface ShownCondition {
  id: string;
  name: string;
  title: string;
}

/** ShownReference is one reference as the sheet shows it: its entry named, its state, its entry's description. */
export interface ShownReference {
  id: string;
  name: string;
  /** The place named, in a section listing more than one place, else "" (VTT-1075). */
  place: string;
  state: string;
  tally: string;
  title: string;
}

/** ShownSection is one section of the sheet with what it shows the character. */
export type ShownSection =
  | { name: string; kind: "values"; values: ShownValue[] }
  | { name: string; kind: "conditions"; conditions: ShownCondition[] }
  | { name: string; kind: "abilities"; offers: Offer[] }
  | { name: string; kind: "places"; references: ShownReference[] };

/** ShownPage is one page of the sheet as the panel draws it. */
export interface ShownPage {
  name: string;
  sections: ShownSection[];
}

// VTT-1217
function shownValue(actor: Actor, key: string, type: "number" | "resource", properties: readonly Property[]): ShownValue | undefined {
  const held = type === "number" ? actor.attributes[key] : actor.resources[key];
  if (held === undefined) return undefined;
  const text = typeof held === "number" ? String(held) : `${held.current}/${held.max}`;
  const p = properties.find((x) => x.key === key && x.type === type);
  return { key, name: p?.name || key, text, title: p?.description ?? "" };
}

// VTT-1194 VTT-1195
function derivedValue(p: Property, derived: readonly DerivedValue[] | undefined): ShownValue | undefined {
  const v = derived?.find((x) => x.key === p.key);
  if (p.type !== "derived" || v === undefined || !("total" in v)) return undefined;
  const parts = v.parts.map((part) => ({ name: part.name, text: String(part.value) }));
  return { key: p.key, name: p.name || p.key, text: String(v.total), title: p.description, parts };
}

function inOrder(listed: readonly string[], held: Record<string, unknown>): string[] {
  const keys = Object.keys(held);
  return [...listed.filter((k) => keys.includes(k)), ...keys.filter((k) => !listed.includes(k)).sort()];
}

// VTT-1426
function categoryValue(actor: Actor, key: string, properties: readonly Property[]): ShownValue | undefined {
  const word = actor.categories[key];
  if (word === undefined) return undefined;
  const p = properties.find((x) => x.key === key);
  const text = p?.values?.find((v) => v.key === word)?.name || word;
  return { key, name: p?.name || key, text, title: p?.description ?? "" };
}

// VTT-1426
function perValueNumber(actor: Actor, key: string, properties: readonly Property[]): ShownValue | undefined {
  const held = actor.perValue[key];
  if (held === undefined) return undefined;
  const p = properties.find((x) => x.key === key);
  const values = properties.find((x) => x.key === p?.per)?.values ?? [];
  const parts = inOrder(values.map((v) => v.key), held).map((word) => ({
    name: values.find((v) => v.key === word)?.name || word, text: String(held[word]),
  }));
  return { key, name: p?.name || key, text: "", title: p?.description ?? "", parts };
}

function namedValues(
  actor: Actor, key: string, properties: readonly Property[], derived: readonly DerivedValue[] | undefined,
): ShownValue[] {
  const computed = properties.filter((p) => p.key === key).map((p) => derivedValue(p, derived));
  return [
    shownValue(actor, key, "number", properties), shownValue(actor, key, "resource", properties),
    categoryValue(actor, key, properties), perValueNumber(actor, key, properties), ...computed,
  ].filter((v): v is ShownValue => v !== undefined);
}

function usageShows(u: SheetUsage, a: Ability): boolean {
  switch (u.kind) {
    case "atWill":
    case "tally":
      return a.usage.kind === u.kind;
    case "resource":
      return a.usage.kind === "resource" && a.usage.resource === u.resource;
  }
}

function shows(s: ShownSection): boolean {
  switch (s.kind) {
    case "values":
      return s.values.length > 0;
    case "conditions":
      return s.conditions.length > 0;
    case "abilities":
      return s.offers.length > 0;
    case "places":
      return s.references.length > 0;
  }
}

/**
 * sheetFor is the character's sheet as the panel draws it: the declared pages
 * and sections in order, each left out when empty, or with none declared the
 * default page (VTT-839, VTT-842, VTT-1055, VTT-1121, VTT-1194, VTT-1217, VTT-1218).
 */
export function sheetFor(
  actor: Actor,
  conditions: readonly ActorCondition[],
  abilities: Ability[],
  properties: readonly Property[] | undefined,
  conditionDefs: readonly ConditionDef[] | undefined,
  sheet: readonly SheetPage[] | undefined,
  catalogue?: readonly CatalogueEntry[],
  places?: readonly PlaceDef[],
  derived?: readonly DerivedValue[],
  forms?: readonly FormDef[],
): ShownPage[] {
  const props = properties ?? [];
  const shownConditions = conditions.map((c): ShownCondition => {
    const d = conditionDefs?.find((x) => x.id === c.ID);
    return { id: c.ID, name: d?.name || c.ID, title: d?.description ?? "" };
  });
  const offers = offersFor(abilities, actor, places, catalogue);
  const referenceIds = Object.keys(actor.references).sort();
  const placeName = (key: string) => places?.find((p) => p.key === key)?.name || key;
  const heldIn = (keys: readonly string[]): ShownReference[] =>
    keys.flatMap((key) => referenceIds.filter((id) => actor.references[id]!.place === key).map((id): ShownReference => {
      const r = actor.references[id]!;
      const e = catalogue?.find((x) => x.id === r.entryId);
      const place = keys.length > 1 ? placeName(key) : "";
      return { id, name: e?.name || r.entryId, place, state: r.state, tally: tallyText(r, catalogue, forms), title: e?.description ?? "" };
    }));

  if (!sheet || sheet.length === 0) {
    const values: ShownValue[] = [];
    for (const p of props) {
      const v = p.type === "number" || p.type === "resource" ? shownValue(actor, p.key, p.type, props) : undefined;
      if (v) values.push(v);
    }
    for (const key of [...new Set([...Object.keys(actor.attributes), ...Object.keys(actor.resources)])].sort()) {
      for (const type of ["number", "resource"] as const) {
        if (props.some((p) => p.key === key && p.type === type)) continue;
        const v = shownValue(actor, key, type, props);
        if (v) values.push(v);
      }
    }
    const keys = props.map((p) => p.key);
    for (const key of inOrder(keys, actor.categories)) values.push(categoryValue(actor, key, props)!);
    for (const key of inOrder(keys, actor.perValue)) values.push(perValueNumber(actor, key, props)!);
    for (const p of props) {
      const v = derivedValue(p, derived);
      if (v) values.push(v);
    }
    const sections: ShownSection[] = [
      { name: "Values", kind: "values", values },
      { name: "Conditions", kind: "conditions", conditions: shownConditions },
      { name: "Abilities", kind: "abilities", offers },
    ];
    const holding = new Set(referenceIds.map((id) => actor.references[id]!.place).filter((key) => !holdsAbilities(places, key)));
    const declared = (places ?? []).map((p) => p.key).filter((key) => holding.has(key));
    const undeclared = [...holding].filter((key) => !declared.includes(key)).sort();
    for (const key of [...declared, ...undeclared]) {
      sections.push({ name: placeName(key), kind: "places", references: heldIn([key]) });
    }
    return [{ name: "", sections: sections.filter(shows) }];
  }

  return sheet.map((page) => ({
    name: page.name,
    sections: page.sections.map((s): ShownSection => {
      switch (s.kind) {
        case "values":
          return { name: s.name, kind: "values", values: s.values.flatMap((k) => namedValues(actor, k, props, derived)) };
        case "conditions":
          return { name: s.name, kind: "conditions", conditions: shownConditions };
        case "abilities":
          return { name: s.name, kind: "abilities", offers: offers.filter((o) => s.abilities.some((u) => usageShows(u, o.ability))) };
        case "places":
          return { name: s.name, kind: "places", references: heldIn(s.places) };
      }
    }).filter(shows),
  }));
}

/** Whether actor can currently pay for ability, used through the reference named. */
export function affordable(ability: Ability, actor: Actor, referenceId = ""): boolean {
  if (ability.usage.kind === "atWill") return true;
  if (ability.usage.kind === "tally") return (actor.references[referenceId]?.tally ?? 0) >= (ability.usage.cost ?? 1);
  const name = ability.usage.resource ?? "";
  const res = actor.resources[name];
  // A resource the actor does not have is NOT free — treating it as zero-cost
  // would offer an ability the server is certain to reject.
  if (!res) return false;
  return res.current - (res.min ?? 0) >= (ability.usage.cost ?? 0);
}

/**
 * Chebyshev distance, which is what Targeting.Range means in the ruleset
 * format: a diagonal step costs the same as an orthogonal one. Euclidean or
 * Manhattan here would grey out legal targets or offer illegal ones.
 */
export function withinRange(from: Point, to: Point, range: number): boolean {
  return Math.max(Math.abs(from.x - to.x), Math.abs(from.y - to.y)) <= range;
}

/** Tokens a given acting token could legally aim at within reach. */
export function targetableTokens(st: State, actingTokenId: string, reach: number): Token[] {
  const from = st.Tokens[actingTokenId];
  // A missing acting token is a transient state — the board re-renders on
  // every event, and a token can vanish between a click and its handler.
  if (!from) return [];
  return Object.values(st.Tokens)
    .filter((t) => t.SceneID === from.SceneID)
    .filter((t) => withinRange({ x: from.X, y: from.Y }, { x: t.X, y: t.Y }, reach))
    .sort((a, b) => (a.ID < b.ID ? -1 : a.ID > b.ID ? 1 : 0));
}

/** The token this actor currently occupies, if any. */
export function tokenForActor(st: State, actorId: string): string {
  const t = Object.values(st.Tokens).find((tok) => tok.ActorID === actorId);
  return t?.ID ?? "";
}

/** Aim is the pair armed for an actor, its reach and the tokens it reaches (VTT-1313, VTT-1221). */
export interface Aim {
  actorId: string;
  offer: Offer;
  reach: number | undefined;
  tokens: Token[];
}

/** onOwnTeam: the acting actor, or one the window holds on its team (VTT-1309). */
export function onOwnTeam(st: State, actingId: string, targetActorId: string): boolean {
  if (actingId === targetActorId) return true;
  const team = st.Actors[actingId]?.teamId;
  return !!team && st.Actors[targetActorId]?.teamId === team;
}

/** mayAim mirrors the server's check of a player's use (VTT-1309). */
export function mayAim(aimAt: readonly Relation[] | undefined, own: boolean): boolean {
  if (aimAt === undefined) return true;
  return own ? aimAt.includes("own_team") : aimAt.some((r) => r !== "own_team");
}

/** armedAim answers the offer selection arms for actorId and the tokens it reaches, if it arms one (VTT-1221). */
export function armedAim(
  st: State,
  actorId: string,
  abilities: readonly Ability[],
  places: readonly PlaceDef[] | undefined,
  catalogue: readonly CatalogueEntry[] | undefined,
  selection: { selectedAbilityId: string; selectedReferenceId?: string | undefined },
  ownTeamAlone: boolean,
): Aim | undefined {
  const actor = st.Actors[actorId];
  const offer = actor && armedOffer(offersFor(abilities, actor, places, catalogue), selection);
  if (!offer) return undefined;
  const reach = reachOf(offer);
  const inReach = reach === undefined ? [] : targetableTokens(st, tokenForActor(st, actorId), reach);
  const tokens = ownTeamAlone
    ? inReach.filter((t) => mayAim(offer.ability.aimAt, onOwnTeam(st, actorId, t.ActorID)))
    : inReach;
  return { actorId, offer, reach, tokens };
}

/**
 * The actors a viewer may issue commands as.
 *
 * A player is limited to what they control. A DM or agent may act as ANY
 * actor (client spec §4) — voicing an NPC is the normal case, and filtering
 * to "controlled" would leave a DM able to run nothing at all, since NPCs
 * deliberately have no controller.
 *
 * A spectator acts as nobody. That is a UI affordance, not a defence: the
 * server refuses their commands regardless.
 */
export function actableActors(st: State, me: Me): Actor[] {
  const all = Object.values(st.Actors).sort((a, b) =>
    a.actorId < b.actorId ? -1 : a.actorId > b.actorId ? 1 : 0,
  );
  switch (me.role) {
    case "dm":
    case "agent":
      return all;
    case "player":
      return controlledActors(st, me.participantId);
    default:
      return [];
  }
}

/** Line is a Say line as readLine reads it. */
export type Line =
  | { kind: "say"; text: string }
  | { kind: "ooc"; text: string }
  | { kind: "whisper"; name: string; text: string }
  | { kind: "toDM"; text: string };

/**
 * readLine reads a Say line: /ooc out of character (VTT-501); /w or /whisper,
 * /dm, /gm or /togm in any case a whisper (VTT-668, VTT-599).
 */
export function readLine(raw: string): Line {
  const t = raw.trim();
  if (/^\/ooc(\s|$)/.test(t)) return { kind: "ooc", text: t.slice(4).trim() };
  const dm = /^\/(?:dm|gm|togm)(?:\s+|$)(.*)$/is.exec(t);
  if (dm) return { kind: "toDM", text: dm[1]!.trim() };
  const w = /^\/(?:w|whisper)(?:\s+|$)(.*)$/is.exec(t);
  if (!w) return { kind: "say", text: t };
  const rest = w[1]!;
  if (rest.startsWith('"')) {
    const close = rest.indexOf('"', 1);
    if (close < 0) return { kind: "whisper", name: rest.slice(1).trim(), text: "" };
    return { kind: "whisper", name: rest.slice(1, close).trim(), text: rest.slice(close + 1).trim() };
  }
  const [, name, text] = /^(\S*)\s*(.*)$/s.exec(rest)!;
  return { kind: "whisper", name: name!, text: text!.trim() };
}

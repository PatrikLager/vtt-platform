// Typed wrappers over the gateway's read-only metadata routes.
//
// Auth is a Bearer HEADER, matching internal/gateway/metadata.go: a token in
// a query string leaks into access logs, Referer headers and browser history.
// The WebSocket route uses ?token= only because a browser cannot set headers
// on a handshake.

export interface Ability {
  id: string;
  name: string;
  description?: string;
  range?: number;
  rangeFrom?: string;
  maxTargets: number;
  usage: { kind: "atWill" | "resource" | "tally"; resource?: string; cost?: number };
  item?: { place: string; form: string };
  aimAt?: Relation[];
}

export type Relation = "own_team" | "allied" | "neutral" | "enemy";

export interface ConditionDef {
  id: string;
  name: string;
  description: string;
}

/** Part is one part of a derived property, as the ruleset wrote it (VTT-1190). */
export interface Part {
  name: string;
  expression: string;
}

/** CategoryValue is one value of a category property, in the ruleset's words (VTT-1425). */
export interface CategoryValue {
  key: string;
  name: string;
}

/**
 * Property is one property in the ruleset's words: a derived one with its
 * parts, a category with its values in order, and a number written per value
 * with the category's key (VTT-619, VTT-1190, VTT-1425).
 */
export interface Property {
  key: string;
  type: "number" | "resource" | "derived" | "category";
  name: string;
  description: string;
  parts?: Part[];
  ordered?: boolean;
  values?: CategoryValue[];
  per?: string;
}

/** DerivedValue is one derived property's value for an actor: a total with its parts, or why it is absent (VTT-1191). */
export type DerivedValue =
  | { key: string; total: number; parts: { name: string; value: number }[] }
  | { key: string; why: string; missing?: string; noMaximum?: boolean; fault?: string };

/** SheetUsage picks the abilities a sheet's section shows (VTT-831). */
export type SheetUsage = { kind: "atWill" } | { kind: "tally" } | { kind: "resource"; resource: string };

/** SheetSection is one section of a ruleset's sheet, by what it shows (VTT-831, VTT-1053). */
export type SheetSection =
  | { name: string; kind: "values"; values: string[] }
  | { name: string; kind: "conditions" }
  | { name: string; kind: "abilities"; abilities: SheetUsage[] }
  | { name: string; kind: "places"; places: string[] };

/** SheetPage is one page of a ruleset's sheet (VTT-831). */
export interface SheetPage {
  name: string;
  sections: SheetSection[];
}

/** FormDef is one form a ruleset declares, in its words, with the tally its items keep, if any (VTT-1004, VTT-1512). */
export interface FormDef {
  key: string;
  name: string;
  description: string;
  properties: string[];
  tally?: { name: string; description: string };
}

/** CatalogueEntry is one entry, what it holds after what it extends (VTT-1005, VTT-1425). */
export interface CatalogueEntry {
  id: string;
  name: string;
  description: string;
  form: string;
  values: Record<string, number>;
  categories: Record<string, string>;
  perValue: Record<string, Record<string, number>>;
}

/** ChartDef is one chart a ruleset declares, its rows only for whoever may
 *  read them (VTT-1425, VTT-1433, VTT-1434). */
export interface ChartDef {
  id: string;
  name: string;
  description: string;
  visibility?: "seen" | "dm";
  keys?: { name: string; number?: boolean; category?: string; words?: string[] }[];
  answer?: { word: boolean; numbers: string[] };
  rows?: Record<string, unknown>[];
}

/** PlaceDef is one place a ruleset declares on a sheet, in its words (VTT-1052, VTT-1099, VTT-1512). */
export interface PlaceDef {
  key: string;
  name: string;
  description: string;
  forms: string[];
  abilities: boolean;
  copies: boolean;
  states: string[];
  othersMayChoose?: boolean;
}

export interface RulesetMeta {
  id: string;
  name: string;
  abilities: Ability[];
  conditions: ConditionDef[];
  resources: string[];
  properties: Property[];
  sheet: SheetPage[];
  forms: FormDef[];
  catalogue: CatalogueEntry[];
  places: PlaceDef[];
  charts: ChartDef[];
  freeUsageName?: string;
}

/** Who this token makes you: the participant id every control check is a
 *  membership test against, and the role that decides which panels render.
 *
 *  NOT what you control. This interface carried a `controls: string[]` until
 *  2026-08-24, mirroring a server field fed by a SQLite column no grant ever
 *  wrote — so it could report a character the log had never given you. The
 *  client never read it: controlledActors (player.ts) filters the folded
 *  st.Actors on controllerIds, which is the log talking. */
export interface Me {
  participantId: string;
  name: string;
  role: "dm" | "player" | "agent" | "spectator";
}

export interface AdventureMeta {
  id: string;
  name: string;
}

/** One entry from GET /api/maps (metadata.go's mapMetaJSON): a standalone map
 *  the campaign's own maps/ has loaded and validated.
 *
 *  IT CARRIED A `pack?: PackRef` UNTIL 2026-09-05 — id, display name, cell size
 *  — and by then the field had been unreachable for two tasks. Task 5 of
 *  2026-09-02-art-is-a-flat-library deleted mapdef.Map.Pack and made a map file
 *  declaring one a refusal (that plan's design spec §7), so handleMaps had
 *  nothing to look a pack up by and dropped its packRefJSON; Task 7 deleted the
 *  route the id was for. The TypeScript went on compiling with the field always
 *  undefined and app.ts's loadMapPacks went on iterating and finding nothing,
 *  which is why client/test/art-assets.test.ts now carries the absence test the
 *  removal should have had. */
export interface MapMeta {
  id: string;
  name: string;
  gridWidth: number;
  gridHeight: number;
  /** This map's grid resolution, ALREADY RESOLVED by the server: the map file's
   *  own cell_px when it declared one, and the campaign's default otherwise. See
   *  MapsResponse below for why nothing here reads it yet. */
  cellPx: number;
}

/** GET /api/maps in full: the list, plus the campaign's DEFAULT grid resolution.
 *
 *  cellPx appears TWICE and the two answer different questions. Here, at the top
 *  level, it is the campaign's default — what the next map that declares nothing
 *  will draw at, from campaign/campaign.json, which is optional and defaults to
 *  64. On each MapMeta it is that map's own resolved value.
 *
 *  IT WAS CAMPAIGN-LEVEL AND ONLY THAT until 2026-09-05, when Patrik moved it
 *  per-map from how MapTool solves the same problem (grid size lives on the
 *  Zone, not the campaign). Design spec §6's original argument — "a grid is
 *  uniform... One number per campaign says that plainly" — is true of one MAP
 *  and false of a campaign: grid size is exactly what differs between an art set
 *  drawn at 64 and one drawn at 128.
 *
 *  NOTHING IN THIS CLIENT READS IT, AND THAT IS NOT AN OVERSIGHT — it is the
 *  same state the old pack.cellPx was in, declared and never consumed, and this
 *  paragraph exists so the next reader does not "restore" a reader that never
 *  existed. view/spectator.ts's CELL = 44 is the only cell size the renderer
 *  uses, and it is a SCREEN size: how large a square is drawn. cellPx is a
 *  SOURCE size: how large the picture is. drawImage scales one to the other
 *  whatever they are, so art at any resolution already draws correctly, and
 *  wiring cellPx into a draw call would change pixels for no requirement. An
 *  earlier comment here claimed the renderer read it "to draw at the right
 *  scale"; that was false and was corrected in review on 2026-09-04.
 *
 *  WHERE THE NUMBER DOES BIND is `vtt art install` (cmd/vtt/art.go's
 *  warnOffGrid), which warns when an installed picture is not a whole number of
 *  cell_px squares — with the operator holding the file, which is the only place
 *  anyone can act on it. It is declared here because the server sends it and a
 *  response type that hid a field would be lying about the wire, not because
 *  anything here has a use for it yet. */
export interface MapsResponse {
  maps: MapMeta[];
  cellPx: number;
}

async function getJSON<T>(base: string, path: string, token: string, signal?: AbortSignal): Promise<T | null> {
  const resp = await fetch(base + path, {
    headers: { Authorization: `Bearer ${token}` },
    signal: signal ?? null,
  });
  switch (resp.status) {
    case 200:
      return (await resp.json()) as T;
    case 404:
      // Ordinary absence, not a failure: "there is no guide" is a state the
      // UI renders as an empty panel.
      return null;
    case 401:
      throw new Error("metadata: unauthorized — the token is unknown or revoked");
    case 403:
      // Deliberately distinct from 404. A DM debugging an empty panel needs
      // to know whether the content is missing or merely not theirs to read.
      throw new Error("metadata: forbidden — this role may not read that");
    default:
      throw new Error(`metadata: ${path} returned ${resp.status}`);
  }
}

export async function fetchMe(base: string, token: string): Promise<Me> {
  const me = await getJSON<Me>(base, "/api/me", token);
  if (!me) throw new Error("metadata: /api/me is unavailable");
  return me;
}

export async function fetchRuleset(base: string, token: string): Promise<RulesetMeta> {
  const rs = await getJSON<RulesetMeta>(base, "/api/ruleset", token);
  // The server answers 200 with empty collections when nothing is loaded, so
  // a null here would mean the route is missing entirely.
  if (!rs) throw new Error("metadata: /api/ruleset is unavailable");
  return rs;
}

export async function fetchAdventures(base: string, token: string): Promise<AdventureMeta[]> {
  const body = await getJSON<{ adventures: AdventureMeta[] }>(base, "/api/adventures", token);
  return body?.adventures ?? [];
}

/**
 * fetchMaps lists every standalone map the campaign has loaded (GET /api/maps),
 * for the DM console's map picker.
 *
 * IT USED TO BE HOW THE CLIENT LEARNED WHERE ART LIVED, and it is not any more.
 * The wire carries no container on a live Scene — SceneCreated resolves art
 * names into facts at compile time and stops there — so this list was the only
 * place a client could learn a map's pack id, and app.ts loaded every configured
 * map's pack from it. There are no containers now: a Tile.Art is a filename stem
 * in one flat directory and view/art-assets.ts asks for it directly, off the
 * folded scene, with no listing involved. This route is back to being a listing.
 *
 * A 404 (no maps installed) degrades to an empty list, matching fetchAdventures'
 * own posture, rather than surfacing as an error the DM console has no route
 * naming maps to explain.
 */
export async function fetchMaps(base: string, token: string): Promise<MapMeta[]> {
  const body = await getJSON<MapsResponse>(base, "/api/maps", token);
  return body?.maps ?? [];
}

/** DERIVED_READ_LIMIT_MS is how long a read of /api/derived may take before it is a failed read. */
export const DERIVED_READ_LIMIT_MS = 10_000;

function wellFormed(v: unknown): v is DerivedValue {
  const d = v as { key?: unknown; total?: unknown; parts?: unknown; why?: unknown };
  if (typeof d.key !== "string") return false;
  if (!("total" in d)) return typeof d.why === "string";
  return Number.isFinite(d.total) && Array.isArray(d.parts) && d.parts.every((part: unknown) => {
    const one = part as { name?: unknown; value?: unknown };
    return typeof one.name === "string" && Number.isFinite(one.value);
  });
}

/**
 * fetchDerived reads actorId's derived values, or null for a read that failed,
 * outlasted its limit, answers for another actor or is malformed (VTT-1197).
 */
export async function fetchDerived(base: string, token: string, actorId: string): Promise<DerivedValue[] | null> {
  try {
    const path = `/api/derived?actor=${encodeURIComponent(actorId)}`;
    const limit = AbortSignal.timeout(DERIVED_READ_LIMIT_MS);
    const body = (await getJSON<{ actor?: unknown; derived?: unknown }>(base, path, token, limit))!;
    if (body.actor !== actorId || !Array.isArray(body.derived)) return null;
    return body.derived.every(wellFormed) ? body.derived : null;
  } catch {
    return null;
  }
}

export async function fetchRulesetGuide(base: string, token: string): Promise<string | null> {
  const body = await getJSON<{ guide: string }>(base, "/api/ruleset/guide", token);
  return body?.guide ?? null;
}

export async function fetchAdventureGuide(
  base: string,
  token: string,
  id: string,
): Promise<string | null> {
  const body = await getJSON<{ guide: string }>(
    base,
    `/api/adventures/${encodeURIComponent(id)}/guide`,
    token,
  );
  return body?.guide ?? null;
}

/** The shared join link and whether the door is open (spec §2). */
export interface JoinLink {
  open: boolean;
  secret: string;
}

/** One person at the table, with what they are allowed to do (spec §3.1). */
export interface Roster {
  participantId: string;
  name: string;
  role: "dm" | "player" | "agent" | "spectator";
}

/**
 * Read the join link. DM/agent only — the secret admits ANYBODY who holds it.
 *
 * null on any failure, matching the other fetches here: a console that cannot
 * read the link degrades to one without a sharing panel, which is better than
 * a blank page. The caller distinguishes "not loaded yet" from "you are not a
 * DM" by whether it asked at all.
 */
export async function fetchJoinLink(base: string, token: string): Promise<JoinLink | null> {
  return await getJSON<JoinLink>(base, "/api/join-link", token);
}

/**
 * Read the table's roster: who exists, and what each of them may do. Never
 * derive it from presence, which carries no role: the server answers each role
 * from the log, and a grant or a revocation moves it (VTT-890).
 */
export async function fetchParticipants(base: string, token: string): Promise<Roster[] | null> {
  // null on failure rather than [], because the two mean different things and
  // the caller renders them differently. List() always contains at least the
  // caller, so an EMPTY roster cannot happen — an empty array would therefore
  // be a failure wearing the costume of an ordinary answer, and the console
  // would quietly drop its "Who may do what" panel with nothing said.
  return await getJSON<Roster[]>(base, "/api/participants", token);
}

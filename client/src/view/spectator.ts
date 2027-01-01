// Deliberately thin. Everything with a decision in it — which cell a click
// lands on, how narration groups with the events it describes — lives in
// grid.ts and feed.ts, where it is unit-tested without a browser. What is
// here is DOM assembly, which is the part a screenshot verifies better than
// an assertion could.

import type { State } from "../state";
import type { Participant } from "../session";
import {
  AbilityUsed_Operand_Kind, AbilityUsed_Operand_Scope, ActorKind, NoteVisibility,
  type AbilityUsed, type AbilityUsed_Lookup, type AbilityUsed_Operand, type AbilityUsed_Reading, type AbilityUsed_Roll,
  type Envelope, type Given, type ResourceChanged, type UseAsked,
} from "../../../contract/gen/ts/vtt/v1/events_pb";
import type { Ability, CatalogueEntry, ChartDef, ConditionDef, FormDef, PlaceDef, Property } from "../metadata";
import { buildFeed, type FeedEntry } from "./feed";
import { cellFromPoint, tokensOnScene, type Geometry, type TokenDisc } from "./grid";
import { STANCE_WORDS, namer, type Namer } from "./naming";
import { fitCamera, worldFromScreen, type Camera } from "./camera";
import { planFog, planGrid, planScene } from "./scene-plan";
import { paint, shadeFog, strokeGrid, type ImageMap } from "./canvas";
import { replaceKeepingFocus } from "./focus";

export const CELL = 44;

// THE PANE FOLLOWS THE WINDOW, and these two numbers are only what it falls
// back to when nothing can be measured (2026-09-05).
//
// THEY WERE THE WHOLE ANSWER, and the reason is worth keeping because the
// obvious "fix" is to go back to it. Before backlog T1/#19 the board was
// gridWidth*CELL px tall — 1408 for a 32x32 scene — so the page GREW WITH THE
// MAP and the controls sat ~1450px down it, below every laptop fold. Fixing
// that with a constant made a 200x200 outdoor map and a 10x10 room lay out
// identically, which was right, and made the board ignore a 27-inch display,
// which was not.
//
// THE THIRD OPTION IS THE ONE TAKEN HERE: the size follows the CONTAINER —
// neither the scene nor a constant. style.css gives .grid a width of 100% and a
// height bounded by the VIEWPORT (never by the scene), so the board grows with
// the window and can never push the controls down the page again; this file
// then measures what the stylesheet actually produced. The camera (fitCamera)
// keeps doing what it always did: make the whole scene visible inside whichever
// axis binds.
export const DEFAULT_PANE_W = 640;
export const DEFAULT_PANE_H = 480;

/**
 * paneSize is the board's drawing size in CSS pixels: what the container was
 * measured at, or the documented fallback.
 *
 * A MEASUREMENT OF ZERO IS NOT A SIZE. An element that is not in the document,
 * not laid out yet, or hidden reports 0 for both — and happy-dom reports 0 for
 * EVERY element, which is what keeps this whole suite's geometry deterministic
 * (spectator-view.test.ts's own note). Taking a 0 literally would divide by zero
 * inside fitCamera and turn every coordinate on the board into NaN.
 *
 * ALL OR NOTHING ACROSS THE TWO AXES, deliberately: a half-measured element is
 * a laid-out-but-hidden one, and a pane 1000 wide and 0 tall is the same
 * division by zero wearing one good number.
 */
export function paneSize(container: HTMLElement | null): { w: number; h: number } {
  const w = container?.clientWidth ?? 0;
  const h = container?.clientHeight ?? 0;
  if (w > 0 && h > 0) return { w, h };
  return { w: DEFAULT_PANE_W, h: DEFAULT_PANE_H };
}

// The default when app.ts has not (yet, or ever) supplied one: extras.images
// is optional (a spectator view built directly in a test, say, rarely has art
// to load), and an empty map keeps the canvas honestly blank rather than
// inventing a picture — canvas.ts's paint() already skips an unresolved key
// rather than throwing (see its own test).
//
// TWO THINGS POPULATE A REAL ONE, and app.ts merges both into extras.images:
// view/pack-assets.ts's loadStandardPackImages, from the client's own bundle at
// "/std-pack/...", and view/art-assets.ts's loadArtImages, from the campaign's
// flat art/ directory. This comment named a single per-pack route until
// 2026-09-05; 2026-09-02-art-is-a-flat-library deleted the pack and split the
// answer in two.
const NO_IMAGES: ImageMap = {};

/**
 * boardCamera is the ONE fit renderGrid uses -- for the canvas terrain, for
 * token discs, and for click resolution alike. Exported so a test can derive
 * the exact expected transform (via this, not a hand-copied viewport pair)
 * rather than duplicating the fit arithmetic and risking silent drift from
 * whatever this function actually computes.
 *
 * THE VIEWPORT IS A PARAMETER since 2026-09-05, because the pane follows the
 * window. It DEFAULTS to the documented fallback so every existing caller —
 * and every geometry assertion in spectator-view.test.ts — keeps deriving the
 * same numbers it always did.
 */
export function boardCamera(
  width: number,
  height: number,
  viewW: number = DEFAULT_PANE_W,
  viewH: number = DEFAULT_PANE_H,
): Camera {
  return fitCamera(width, height, CELL, viewW, viewH);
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

const signed = (n: number): string => (n > 0 ? `+${n}` : String(n));

// What a use asked and what it came to; a change that states neither says nothing.
function changeOf(c: ResourceChanged, names: Namer): string {
  if (c.changed === undefined) return "";
  const asked = c.changed === c.delta ? "" : ` of ${signed(c.delta)} asked`;
  const tie = c.bufferOf !== "" ? `, taken for ${names.resource(c.bufferOf)}`
    : c.spilledFrom !== "" ? `, spilled from ${names.resource(c.spilledFrom)}` : "";
  return ` (${signed(c.changed)}${asked}${tie})`;
}

/** describe is a short, human label for an event, naming as names does (VTT-476). */
export function describe(e: Envelope, names: Namer): string {
  const p = e.payload;
  switch (p.case) {
    case "sessionStarted":
      return `session started — ${p.value.name}`;
    case "sessionEnded":
      return "session ended";
    case "sceneCreated":
      return `scene "${p.value.name}"`;
    case "actorAdded":
      return p.value.actor?.kind === ActorKind.PARTY_MEMBER
        ? `${names.actor(p.value.actor.actorId)} is in the party`
        : `${names.actor(p.value.actor?.actorId)} comes into sight`;
    case "tokenPlaced":
      return `${names.token(p.value.tokenId)} is at ${square(p.value.position)}`;
    case "tokenMoved":
      return because(`${names.token(p.value.tokenId)} moved to ${square(p.value.to)}`, p.value.reason);
    case "tokenRemoved":
      return `${names.token(p.value.tokenId)} taken off the board`;
    case "tokenHidden":
      return `${names.token(p.value.tokenId)} went out of sight`;
    case "tokenDescribed":
      return `${names.token(p.value.tokenId)} described`;
    case "actorRemoved":
      return `${names.actor(p.value.actorId)} left`;
    case "conditionApplied":
      return `${names.actor(p.value.actorId)} gained ${names.condition(p.value.conditionId)}`;
    case "conditionRemoved":
      return `${names.actor(p.value.actorId)} lost ${names.condition(p.value.conditionId)}`;
    case "resourceChanged":
      return `${names.actor(p.value.actorId)} ${names.resource(p.value.resource)} → ${p.value.newValue}${changeOf(p.value, names)}`;
    case "abilityUsed":
      return abilityLine(p.value, names);
    case "resourceAdded":
      return `${names.actor(p.value.actorId)} now has ${names.resource(p.value.resource)} at ${p.value.value?.current ?? 0}`;
    case "resourceRemoved":
      return `${names.actor(p.value.actorId)} no longer has ${names.resource(p.value.resource)}`;
    case "referenceAdded": {
      const r = p.value.reference;
      const what = r ? `${names.entry(r.entryId)} in ${names.place(r.place)}${stateOf(r.state)}${tallyOn(names.tally(r.entryId, r.tally))}` : p.value.referenceId;
      return `${names.actor(p.value.actorId)} now holds ${what}`;
    }
    case "referenceRemoved": {
      const h = names.held(e);
      const what = h ? `${names.entry(h.entryId)} in ${names.place(h.place)}` : p.value.referenceId;
      return `${names.actor(p.value.actorId)} no longer holds ${what}`;
    }
    case "referenceChanged": {
      const h = names.held(e);
      const what = h ? names.entry(h.entryId) : p.value.referenceId;
      return `${names.actor(p.value.actorId)}'s ${what} is now in ${names.place(p.value.place)}${stateOf(p.value.state)}${tallyOn(names.tally(h?.entryId ?? "", p.value.tally))}`;
    }
    case "actorControlGranted":
      return `control of ${names.actor(p.value.actorId)} given`;
    case "actorControlRevoked":
      return `control of ${names.actor(p.value.actorId)} taken back`;
    case "doorOpened":
      return `${door(p.value.actorId, "opened", names)} at ${square(p.value.at)}`;
    case "doorClosed":
      return `${door(p.value.actorId, "closed", names)} at ${square(p.value.at)}`;
    case "sceneSeen":
      return "the view changed";
    case "narrationAdded": {
      const text = p.value.outOfCharacter ? `(( ${p.value.text} ))` : p.value.text;
      return p.value.as === "" ? text : `${p.value.as}: ${text}`;
    }
    case "whisperAdded": {
      const w = p.value;
      if (w.fromActorId !== "") return `${names.actor(w.fromActorId)} whispers to the DM: ${w.text}`;
      return `The DM whispers to ${w.toActorIds.map((id) => names.actor(id)).join(", ")}: ${w.text}`;
    }
    case "noteUpserted":
      return `note "${p.value.key}" updated`;
    case "noteDeleted":
      return `note "${p.value.key}" withdrawn`;
    case "useAsked":
      return askedLine(p.value, names);
    case "useReplied":
      return repliedLine(p.value.given, names);
    case "useBrokenOff":
      return "the ability was broken off";
    case "questionClosed":
      return "the question is closed";
    case "attackRolled":
      return `roll ${p.value.total}`;
    case "adventureLoaded":
      return `adventure ${p.value.adventureId} loaded`;
    case "rulesetNamed":
      return `rules: ${p.value.name}, version ${p.value.version}`;
    case "teamAdded":
      return `team ${p.value.name} added`;
    case "stanceChanged":
      return `${names.team(p.value.teamA)} and ${names.team(p.value.teamB)} are now ${STANCE_WORDS[p.value.stance]}`;
    case "actorTeamChanged":
      return p.value.teamId === ""
        ? `${names.actor(p.value.actorId)} left the team`
        : `${names.actor(p.value.actorId)} is now on ${names.team(p.value.teamId)}`;
    case undefined:
      return "something happened";
  }
}

// Name no square here: describe keeps it for the Events panel (VTT-871, VTT-872).
function tell(e: Envelope, names: Namer): string {
  const p = e.payload;
  switch (p.case) {
    case "doorOpened":
      return door(p.value.actorId, "opened", names);
    case "doorClosed":
      return door(p.value.actorId, "closed", names);
    default:
      return describe(e, names);
  }
}

function stateOf(state: string): string {
  return state === "" ? "" : ` (${state})`;
}

function tallyOn(tally: string): string {
  return tally === "" ? "" : `, ${tally}`;
}

function door(actorId: string, verb: "opened" | "closed", names: Namer): string {
  return actorId === "" ? `a door ${verb}` : `${names.actor(actorId)} ${verb} a door`;
}

// Read outcomes, never outcome_summary (VTT-1232). VTT-1230.
function abilityLine(u: AbilityUsed, names: Namer): string {
  const what = names.knowsAbility(u.abilityId) ? names.ability(u.abilityId) : "an ability";
  const head = `${names.actor(u.actorId)} used ${what}`;
  if (u.outcomes.length === 0) return `${head} on ${u.targetIds.map((id) => names.actor(id)).join(", ")}`;
  return head + u.outcomes.map((o) => ` on ${names.actor(o.targetId)}: ${o.result}, rolled ${o.total}`).join(";");
}

function askedLine(a: UseAsked, names: Namer): string {
  const u = a.soFar, q = a.question;
  const who = q === undefined || q.askedActorId === "" ? "the DM" : names.actor(q.askedActorId);
  const asked = `${who} is asked: ${q?.wording ?? ""}`;
  return u === undefined || a.given.length > 0 ? asked : `${abilityLine(u, names)} — ${asked}`;
}

// Name nothing for a reply that holds nothing: a target the log does not see
// was cut from it, or no option was chosen.
function repliedLine(g: Given | undefined, names: Namer): string {
  const given = [
    ...(g?.chosenNames ?? []),
    ...(g?.number === undefined ? [] : [String(g.number)]),
    ...(g?.targetId === undefined ? [] : [names.actor(g.targetId)]),
    ...(g?.text === undefined ? [] : [g.text]),
  ];
  return given.length === 0 ? "a reply was given" : `the reply: ${given.join(", ")}`;
}

const SCOPES: Record<number, string> = {
  [AbilityUsed_Operand_Scope.CASTER]: "caster.",
  [AbilityUsed_Operand_Scope.TARGET]: "target.",
  [AbilityUsed_Operand_Scope.ITEM]: "item.",
};
const SIGILS: Record<number, string> = {
  [AbilityUsed_Operand_Kind.CURRENT]: "#",
  [AbilityUsed_Operand_Kind.MAXIMUM]: "^",
  [AbilityUsed_Operand_Kind.CATEGORY]: "~",
};

// Keep a read as its ruleset's expression writes it.
function operandText(o: AbilityUsed_Operand): string {
  const parts = o.parts.map((p) => `${p.name} ${p.value}`).join(", ");
  const category = o.kind === AbilityUsed_Operand_Kind.CATEGORY;
  const index = category || o.word === "" ? "" : `[${o.word}]`;
  const read = `${SIGILS[o.kind] ?? "@"}${SCOPES[o.scope] ?? ""}${o.key}${index} ${category ? o.word : o.value}`;
  return parts === "" ? read : `${read} (${parts})`;
}

function readingText(reading: AbilityUsed_Reading): string {
  const said = `${reading.expression} = ${reading.value}`;
  const read = reading.operands.map(operandText).join(", ");
  return read === "" ? said : `${said} (${read})`;
}

// Write a roll's readings after its dice and operands (VTT-1400).
function rollLine(r: AbilityUsed_Roll, names: Namer): string {
  const made = [...r.results.map((v, i) => `d${r.sides[i]} ${v}`), ...r.operands.map(operandText)];
  const dice = made.length === 0 ? "" : ` [${made.join("; ")}]`;
  const read = r.readings.length === 0 ? "" : ` {${r.readings.map(readingText).join("; ")}}`;
  return `${names.actor(r.targetId)}: ${r.expression} = ${r.total}${dice}${read}`;
}

// Name no target for a lookup outside a lap: it holds none (VTT-1427).
function lookupLine(l: AbilityUsed_Lookup, names: Namer): string {
  const keys = l.keys.map((k) => `${k.name} ${k.word === "" ? k.number : k.word}`);
  const word = l.word === "" ? [] : [l.word];
  const answer = [...word, ...l.numbers.map((n) => `${n.name} ${n.value}`)];
  const said = `${names.chart(l.chart)}: ${keys.join(", ")} = ${answer.join(", ")}`;
  return l.targetId === "" ? said : `${names.actor(l.targetId)}: ${said}`;
}

/** useBreakdown is what the Events panel writes after a use's line (VTT-1249, VTT-1427). */
export function useBreakdown(u: AbilityUsed, names: Namer): string {
  const through = u.entryId === "" ? [] : [`through ${names.entry(u.entryId)}`];
  return [
    ...through,
    ...u.rolls.map((r) => rollLine(r, names)),
    ...u.lookups.map((l) => lookupLine(l, names)),
    ...u.compared.map((r) => `vs ${rollLine(r, names)}`),
  ].map((part) => ` | ${part}`).join("");
}

function square(at: { x: number; y: number } | undefined): string {
  return `${at?.x ?? 0},${at?.y ?? 0}`;
}

function renderGrid(
  st: State,
  sceneId: string,
  images: ImageMap,
  // Whether the door tool is armed (Task 4, spec §8) — shown on the board
  // itself, not only in whichever panel armed it, so a DM who arms doors,
  // walks away and comes back can still see why their clicks have stopped
  // moving tokens. NO DEFAULT, deliberately: renderGrid is module-private
  // with exactly one call site (renderSpectator's own, below), which always
  // passes a value, so a default here would be dead code no test could ever
  // reach through it — a `= false` here survived as an unadjudicated
  // Stryker mutant for exactly that reason (fix round 1). Do not re-add
  // one; there is no second caller for it to serve. Placed ahead of the two
  // optional/defaulted parameters below it: TypeScript refuses a required
  // parameter after an optional one.
  doorsArmed: boolean,
  // The board's drawing size in CSS pixels, measured by renderSpectator from
  // the PREVIOUS frame's board (see its own comment) or falling back to the
  // documented default. A parameter rather than a measurement taken here,
  // because at this point the element this function builds is not in the
  // document and has no size to read.
  pane: { w: number; h: number },
  names: Namer,
  pinned: string | undefined,
  onCardPin: (tokenId: string) => void,
  aimable: ReadonlySet<string>,
  onCell?: (c: { x: number; y: number }) => void,
  // TEST-ONLY SEAM (review finding C4, 2026-08-16): how this function
  // obtains a 2D context. Defaults to the real canvas.getContext, which is
  // what every production call site gets — app.ts never passes
  // extras.getContext, and there is no reason it ever should; a real
  // browser's canvas always answers "2d" with a context. The override
  // exists because happy-dom's canvas.getContext ALWAYS returns null (this
  // file's own comment on `ctx` below), so nothing past that call — the
  // actual paint()/strokeGrid() wiring, including their relative order —
  // was reachable by the suite before this seam existed. Kept minimal
  // deliberately: one optional function parameter, not a restructuring of
  // the drawing layer (spectator.ts's thinness is the design, not an
  // oversight to fix).
  getContext: (canvas: HTMLCanvasElement) => CanvasRenderingContext2D | null = (c) => c.getContext("2d"),
): HTMLElement {
  const scene = st.Scenes[sceneId];
  const wrap = el("section", "board");
  if (!scene) {
    wrap.appendChild(el("p", "empty", "No scene yet."));
    return wrap;
  }
  wrap.appendChild(el("h2", undefined, scene.Name));
  // A LEGIBLE LABEL, beside the class below on the canvas container: the
  // class is what a stylesheet hooks (a border, a cursor), and is not
  // itself something a returning DM reads off the page — the label is the
  // part that actually answers "why did my click just do nothing" (spec §8).
  if (doorsArmed) {
    wrap.appendChild(el("p", "armed-label", "Doors armed — click a door to open or close it."));
  }

  const geom: Geometry = { cell: CELL, width: scene.GridWidth, height: scene.GridHeight };
  // Computed BEFORE anything below reads it (fix round: this used to run
  // after the backgroundSize assignment, which is what let backgroundSize
  // hardcode CELL instead of CELL * cam.scale unnoticed for as long as
  // nothing was drawn on the canvas to visibly disagree with it -- see the
  // backgroundSize assignment's own comment).
  const cam = boardCamera(scene.GridWidth, scene.GridHeight, pane.w, pane.h);

  const board = el("div", "grid");
  // NO inline width/height keyed to the SCENE (T1/#19, see DEFAULT_PANE_W
  // above) -- the pane's size comes from style.css, which keys it to the
  // WINDOW. That distinction is the whole of that backlog item: a board sized
  // by its map grows the page, a board sized by its container does not.
  //
  // NO CSS BACKGROUND LATTICE EITHER: strokeGrid draws the grid on the canvas
  // below, through the camera. A CSS tiling cannot be made to agree with it,
  // because it tiles the whole pane from the PANE's origin while the canvas
  // grid starts at the camera's OFFSET and spans only the SCENE. Those line up
  // only when the offset is a whole multiple of the step -- true for the 10x9
  // demo map by coincidence, false for a 32x32 one. It also ruled the
  // letterboxed margin, drawing squares outside the map that the server would
  // refuse to move a token onto.
  board.dataset["sceneId"] = sceneId;
  // THE CANVAS CONTAINER carries the class, not `wrap` (the outer section):
  // this div is what directly wraps the `<canvas>` a click lands on, so a
  // stylesheet styling "the board itself" (a border, a cursor change) hooks
  // here rather than on the section that also holds the scene name heading.
  if (doorsArmed) board.classList.add("armed");

  const canvas = document.createElement("canvas");
  // TWO SIZES, AND THEY ARE NOT THE SAME NUMBER. The BACKING STORE is in device
  // pixels (CSS pixels times devicePixelRatio) and the CSS box stays in CSS
  // pixels, or every line strokeGrid draws is resampled and the board is soft on
  // any retina display. The context is then scaled by the same ratio below, so
  // every planner goes on emitting CSS-pixel coordinates and none of them has to
  // know a display ratio exists.
  //
  // Rounded, because a fractional backing store is not a thing a canvas has, and
  // devicePixelRatio is 1.5 on plenty of Windows laptops.
  const dpr = globalThis.devicePixelRatio || 1;
  canvas.width = Math.round(pane.w * dpr);
  canvas.height = Math.round(pane.h * dpr);
  canvas.style.width = `${pane.w}px`;
  canvas.style.height = `${pane.h}px`;
  board.appendChild(canvas);

  // Fit the WHOLE scene into the pane (spec §7: "always start seeing the
  // whole map"), turn that into draw instructions (Task 8, pure and fully
  // tested), and hand them to Task 9's thin drawImage loop. ctx is null under
  // happy-dom -- canvas.ts's header comment explains why -- but never in a
  // real browser, which always returns one for "2d". getContext is the
  // TEST-ONLY seam above; production always uses its default, the real
  // canvas.getContext.
  const ctx = getContext(canvas);
  if (ctx) {
    // ONE scale for the whole frame, before anything is drawn: from here down
    // every coordinate is a CSS pixel, which is what the planners emit and what
    // the click path (worldFromScreen, below) reads back out of a
    // getBoundingClientRect. Without it a dpr-2 backing store draws the entire
    // board into its own top-left quarter.
    ctx.scale(dpr, dpr);
    const ops = planScene(st, sceneId, cam, CELL, pane.w, pane.h);
    paint(ctx, ops, images);
    // THEN the fog, over the terrain it dims and under the lattice that
    // divides it (spec §6.1's order: terrain, fog, grid). Drawn before the
    // terrain it would be painted over and remembered ground would look lit;
    // drawn after the grid it would dim the lattice too, making a room you
    // remember harder to count for no gain.
    shadeFog(ctx, planFog(st, sceneId, cam, CELL, pane.w, pane.h));
    // AFTER the tiles, deliberately: the lattice divides the terrain, so it
    // belongs on top of it. Drawn first, every tile would paint over it and the
    // board would be uncountable again — which is exactly what happened to the
    // old CSS background-size lattice the moment canvas terrain arrived.
    strokeGrid(ctx, planGrid(st, sceneId, cam, CELL, pane.w, pane.h));
  }

  if (onCell) {
    board.style.cursor = "crosshair";
    board.addEventListener("click", (ev) => {
      // Offset from the board's own box, so the cell is right regardless of
      // where the board sits in the page or how far it is scrolled -- THEN
      // through worldFromScreen (Task 8, algebraically exact inverse of the
      // same cam the canvas terrain draws through), so a click resolves to
      // the square under the cursor at any scale/offset, not just at the
      // scale-1/offset-0 case where skipping this step is invisible.
      const r = board.getBoundingClientRect();
      const world = worldFromScreen(ev.clientX - r.left, ev.clientY - r.top, cam);
      // VTT-934
      const cell = cellFromPoint(world.x, world.y, geom);
      if (cell) onCell(cell);
    });
  }

  // scene.Visible, NOT a set derived here: the seam is grid.ts's, and this
  // call site's only job is to hand it the one this seat was actually sent.
  // Undefined (the DM's stream, which carries no sceneSeen) draws every token;
  // see Scene.Visible in state.ts on why that is not the same as an empty set.
  for (const d of tokensOnScene(st, sceneId, scene.Visible, names)) {
    board.appendChild(renderDisc(d, cam, scene, names.dm, pinned, onCardPin, aimable.has(d.tokenId)));
  }
  wrap.appendChild(board);
  return wrap;
}

/**
 * renderDisc positions and SIZES a token disc through the SAME camera the
 * canvas terrain and click resolution use -- both, because a token scaled in
 * position but not in size would float free of its own square at any scale
 * but 1 (fix round 1 finding: this drew at raw `x * CELL`, invisible only
 * because nothing yet on the canvas gave it anything to visibly disagree
 * with).
 *
 * The disc's INNER content is scaled too (Task 10 cosmetic fix), by the same
 * cam.scale: style.css's 30px/8px/5px figures are the scale-1 defaults, and
 * were the ONLY sizes anything drew at before a camera existed at all. Once
 * fitCamera can shrink a token well below 44px (goblin-ambush's 32x32 fits
 * at ~15px per cell), the 30px initial circle overflowed its own now-smaller
 * box -- invisible until there was real art on the canvas to judge it
 * against, same story as the backgroundSize fix above. Scaling the CHIP and
 * DOT sizes too, not just the initial, for the same reason: nothing about a
 * token's content should be the one part of the board immune to the camera
 * that governs everything else on it.
 */
function renderDisc(
  d: TokenDisc,
  cam: Camera,
  scene: { GridWidth: number; GridHeight: number },
  dm: boolean,
  pinned: string | undefined,
  onCardPin: (tokenId: string) => void,
  aimable: boolean,
): HTMLElement {
  const t = el("div", "token");
  const size = CELL * cam.scale;
  const scale = cam.scale;
  t.style.left = `${d.x * CELL * cam.scale + cam.offsetX}px`;
  t.style.top = `${d.y * CELL * cam.scale + cam.offsetY}px`;
  t.style.width = `${size}px`;
  t.style.height = `${size}px`;
  t.title = d.name;
  t.dataset["tokenId"] = d.tokenId;
  if (d.tokenId === pinned) t.classList.add("pinned");
  // VTT-1473
  if (aimable) t.classList.add("aimable");
  // Open the card toward the board's middle: .grid clips what crosses its edge.
  if (d.x * 2 >= scene.GridWidth) t.classList.add("card-left");
  if (d.y * 2 >= scene.GridHeight) t.classList.add("card-up");
  t.addEventListener("contextmenu", (ev) => {
    ev.preventDefault();
    onCardPin(d.tokenId);
  });

  const initial = el("span", "initial", d.initial);
  initial.style.width = `${30 * scale}px`;
  initial.style.height = `${30 * scale}px`;
  initial.style.fontSize = `${16 * scale}px`;
  t.appendChild(initial);

  // Draw what tokensOnScene hands this disc; it decides which window gets chips.
  if (d.resources.length > 0) {
    const chips = el("div", "chips");
    for (const r of d.resources) {
      const chip = el("span", "chip", `${r.current}/${r.max}`);
      chip.title = r.label; // the NAME on hover, never abbreviated on the face
      chip.style.fontSize = `${8 * scale}px`;
      chips.appendChild(chip);
    }
    t.appendChild(chips);
  }
  if (d.conditions.length > 0) {
    const dots = el("div", "dots");
    for (const c of d.conditions) {
      const dot = el("span", "dot");
      dot.title = c.label;
      dot.style.width = `${5 * scale}px`;
      dot.style.height = `${5 * scale}px`;
      dots.appendChild(dot);
    }
    t.appendChild(dots);
  }
  t.appendChild(renderCard(d, dm));
  return t;
}

// Show the GM's texts in a DM's or an agent's window alone (VTT-483).
function renderCard(d: TokenDisc, dm: boolean): HTMLElement {
  const card = el("div", "token-card");
  card.appendChild(el("p", "card-name", d.name));
  if (dm) card.appendChild(el("p", "card-shown", `players see: ${d.shown}`));
  if (d.notes !== "") card.appendChild(el("p", "card-notes", d.notes));
  if (dm && d.gmNotes !== "") card.appendChild(el("p", "card-gm-notes", d.gmNotes));
  return card;
}

function noPin(): void {}

const NO_TOKENS: ReadonlySet<string> = new Set();

function renderFeed(entries: FeedEntry[], names: Namer): HTMLElement {
  const wrap = el("section", "feed");
  wrap.appendChild(el("h2", undefined, "Story"));
  if (entries.length === 0) {
    wrap.appendChild(el("p", "empty", "Nothing has happened yet."));
    return wrap;
  }
  for (const entry of entries) {
    const item = el("article", "beat");
    for (const n of entry.narrations) {
      const line = el("p", n.ooc ? "ooc" : n.as ? "speech" : "narration");
      if (n.as) line.appendChild(el("span", "speaker", `${n.as}: `));
      line.appendChild(document.createTextNode(n.ooc ? `(( ${n.text} ))` : n.text));
      item.appendChild(line);
    }
    for (const e of entry.events) {
      const cls = e.payload.case === "whisperAdded" ? "whisper" : "mechanical";
      item.appendChild(el("p", cls, tell(e, names)));
    }
    wrap.appendChild(item);
  }
  return wrap;
}

function renderNotes(st: State): HTMLElement {
  const wrap = el("section", "notes");
  wrap.appendChild(el("h2", undefined, "Notes"));
  const keys = Object.keys(st.Notes).sort();
  if (keys.length === 0) {
    wrap.appendChild(el("p", "empty", "No notes."));
    return wrap;
  }
  for (const k of keys) {
    const n = st.Notes[k]!;
    const item = el("article", "note");
    const heading = el("h3", undefined, n.Title || k);
    if (n.Visibility !== NoteVisibility.PUBLIC) {
      item.classList.add("secret");
      heading.appendChild(el("span", "secret-tag", "DM only"));
    }
    item.appendChild(heading);
    item.appendChild(el("p", undefined, n.Text));
    wrap.appendChild(item);
  }
  return wrap;
}

function renderTicker(log: Envelope[], names: Namer): HTMLElement {
  const wrap = el("section", "ticker");
  wrap.appendChild(el("h2", undefined, "Events"));
  // Keep it bounded: an all-night session is thousands of events.
  for (const e of log.slice(-40).reverse()) {
    const more = e.payload.case === "abilityUsed" ? useBreakdown(e.payload.value, names)
      : e.payload.case === "useAsked" && e.payload.value.soFar ? useBreakdown(e.payload.value.soFar, names) : "";
    wrap.appendChild(el("p", "tick", describe(e, names) + more));
  }
  return wrap;
}

/**
 * The perch: the party members the gateway lets this window watch, and
 * the one the last ViewpointChanged named, "" for nobody (VTT-403, VTT-917).
 */
export interface PerchControl {
  actors: readonly { actorId: string; name: string }[];
  current: string;
  onPerch: (actorId: string) => void;
}

function renderPerch(perch: PerchControl): HTMLElement {
  const wrap = el("section", "perch");
  wrap.appendChild(el("h2", undefined, "Whose eyes"));

  // Sort by label, ties on the id: two arms, since the gateway's set holds one
  // entry per actor id (tools/ts-mutation-equivalents.txt).
  const party = [...perch.actors];
  party.sort((a, b) =>
    label(a, a.actorId) === label(b, b.actorId)
      ? (a.actorId < b.actorId ? -1 : 1)
      : (label(a, a.actorId) < label(b, b.actorId) ? -1 : 1),
  );

  const watched = perch.actors.find((a) => a.actorId === perch.current);
  wrap.appendChild(el("p", "perched-on", `Perched on: ${label(watched, perch.current)}`));

  // OFFERED AT ANY SIZE, INCLUDING NONE. A control that vanished when the
  // party list was empty would make "nobody has a character yet" look
  // identical to "the perch is broken", which is the reading a watcher
  // reaches for the moment their board is blank.
  if (party.length === 0) {
    wrap.appendChild(el("p", "empty", "No party members yet."));
  }
  for (const a of party) {
    const btn = document.createElement("button");
    btn.className = a.actorId === perch.current ? "shoulder on" : "shoulder";
    btn.textContent = label(a, a.actorId);
    btn.addEventListener("click", () => perch.onPerch(a.actorId));
    wrap.appendChild(btn);
  }

  // THE EMPTY ID IS AN OPTION, not the absence of one. "Naming no actor is how
  // a bird LEAVES a shoulder without immediately sitting on another"
  // (internal/gateway/viewpoint.go). It sends, like every other choice here.
  const off = document.createElement("button");
  off.className = perch.current === "" ? "unperch on" : "unperch";
  off.textContent = "No shoulder";
  off.addEventListener("click", () => perch.onPerch(""));
  wrap.appendChild(off);

  return wrap;
}

/**
 * How one shoulder reads: the set's name, its id when that name is empty or
 * the set does not name it, and "nobody" for the empty id (VTT-404). Keep the
 * id apart from "nobody": a shoulder the set no longer names is not a choice.
 */
function label(a: { name: string } | undefined, id: string): string {
  if (id === "") return "nobody";
  return a?.name || id;
}

function renderStatus(st: State, status: string, extras: ViewExtras): HTMLElement {
  const open = st.Sessions.find((s) => s.EndSeq === 0);
  const wrap = el("header", "status");
  wrap.appendChild(el("span", "conn", status));
  wrap.appendChild(
    el("span", "session", open ? `session: ${open.Name}` : `sessions: ${st.Sessions.length}`),
  );

  // Shown at ANY size, including one. Hiding a single-entry list would make
  // "nobody else is here" indistinguishable from "presence is broken", which
  // is the reading a player reaches for the moment they are unexpectedly
  // alone.
  const who = el("span", "present");
  for (const p of extras.participants ?? []) {
    who.appendChild(el("span", "participant", p.displayName));
  }
  wrap.appendChild(who);

  // MANUAL reconnect (spec §3.4). No timer and no backoff: the server cannot
  // know when someone's network came back, so a guess either hammers a dead
  // link or rejoins a session the person has left. Offered ONLY when the
  // connection is actually closed — a button present on a healthy session
  // just drops it for no reason.
  if (extras.removed) {
    wrap.appendChild(el("span", "removed",
      "You were removed from this table. To join again, open the link your DM sent you."));
  } else if (status === "closed" && extras.onReconnect) {
    const btn = document.createElement("button");
    btn.className = "reconnect";
    btn.textContent = "Reconnect";
    btn.addEventListener("click", extras.onReconnect);
    wrap.appendChild(btn);
  }
  return wrap;
}

/** Replace root's contents with the spectator view. */
export interface ViewExtras {
  // `| undefined` is explicit rather than relying on `?` alone:
  // exactOptionalPropertyTypes distinguishes "absent" from "present and
  // undefined", and callers build this object with conditional expressions
  // that produce the latter.
  /** Player panel, when the role has one. */
  panel?: HTMLElement | undefined;
  /** DM console, for dm and agent roles only. */
  console?: HTMLElement | undefined;
  /** Whether to draw the Events panel: for dm and agent roles only (VTT-445). */
  ticker?: boolean | undefined;
  /** Board click handler, when the viewer may act. */
  onCell?: ((c: { x: number; y: number }) => void) | undefined;
  /** Transient message from the last command. */
  toast?: string | undefined;
  /** Who is currently at the table (T5). */
  participants?: Participant[] | undefined;
  /** Redial, offered only while the connection is closed. */
  onReconnect?: (() => void) | undefined;
  /** The participant was removed: say so in place of Reconnect (VTT-572, VTT-573). */
  removed?: boolean | undefined;
  /** The perch, for a window that chooses a shoulder by it (SPEC-022, VTT-917). */
  perch?: PerchControl | undefined;
  /**
   * Real pack art, resolved by pack-assets.ts and loaded by app.ts (Task
   * 10) — keyed exactly as canvas.ts's paint() expects. Omitted (or not yet
   * resolved) draws NO_IMAGES, which is not a failure: paint() skips an
   * unresolved key rather than throwing, so a scene renders with whatever
   * art has loaded so far.
   */
  images?: ImageMap | undefined;
  /**
   * TEST-ONLY SEAM (review finding C4, 2026-08-16): overrides how renderGrid
   * obtains its 2D context. Never set by app.ts — see renderGrid's own doc
   * comment on the parameter this threads into for the full reasoning.
   */
  getContext?: ((canvas: HTMLCanvasElement) => CanvasRenderingContext2D | null) | undefined;
  /** Whether this board shows the DM console's door tool armed. */
  doorsArmed?: boolean | undefined;
  /** Whether the window names and shows as a DM's or an agent's does (VTT-484). */
  dm?: boolean | undefined;
  abilities?: Ability[] | undefined;
  properties?: Property[] | undefined;
  conditions?: ConditionDef[] | undefined;
  /** The ruleset's catalogue and places, which name a reference in the Events panel (VTT-1030). */
  catalogue?: CatalogueEntry[] | undefined;
  places?: PlaceDef[] | undefined;
  forms?: FormDef[] | undefined;
  /** The ruleset's charts, which name a lookup in the Events panel (VTT-1427). */
  charts?: ChartDef[] | undefined;
  /** The token whose card a right-click pinned (VTT-474). */
  pinnedCard?: string | undefined;
  /** Pin or unpin a token's card, on a right-click on its disc (VTT-474). */
  onCardPin?: ((tokenId: string) => void) | undefined;
  /** The ids of the tokens the board marks (VTT-1473). */
  aimable?: ReadonlySet<string> | undefined;
}

export function renderSpectator(
  root: HTMLElement,
  st: State,
  log: Envelope[],
  status: string,
  extras: ViewExtras = {},
): void {
  // The active scene is the most recently created one: there is no
  // "current scene" on the wire yet, and picking the newest matches what a
  // DM just made. A scene selector belongs with the DM console (T8).
  const sceneId = Object.keys(st.Scenes).sort().at(-1) ?? "";

  // MEASURED FROM THE PREVIOUS FRAME'S BOARD, which is the only element in the
  // document with the board's real size at this moment: the tree is rebuilt
  // wholesale on every paint, so the one this call is about to create has not
  // been laid out yet and reports nothing.
  //
  // IT IS NOT A FRAME BEHIND. .grid is fluid (style.css), so by the time a
  // resize triggers a repaint the browser has already re-laid-out the OLD
  // element to the NEW size — the measurement is current, and the first frame of
  // all falls back to the documented default.
  const pane = paneSize(root.querySelector<HTMLElement>(".grid"));
  const names = namer(st, log, extras.dm ?? false, extras.abilities, extras.properties, extras.conditions,
    extras.catalogue, extras.places, extras.charts, extras.forms);

  const nodes: HTMLElement[] = [
    renderStatus(st, status, extras),
    renderGrid(st, sceneId, extras.images ?? NO_IMAGES, extras.doorsArmed ?? false, pane, names,
      extras.pinnedCard, extras.onCardPin ?? noPin, extras.aimable ?? NO_TOKENS, extras.onCell, extras.getContext),
    renderFeed(buildFeed(log), names),
    renderNotes(st),
  ];
  if (extras.ticker) nodes.push(renderTicker(log, names));
  // Never draw the perch with a panel or console: #app:has(.perch) names neither.
  if (extras.perch) nodes.push(renderPerch(extras.perch));
  if (extras.panel) nodes.push(extras.panel);
  if (extras.console) nodes.push(extras.console);
  if (extras.toast) {
    const t = el("div", "toast", extras.toast);
    nodes.push(t);
  }
  replaceKeepingFocus(root, ...nodes);
}

function because(label: string, reason: string): string {
  return reason === "" ? label : `${label} — ${reason}`;
}

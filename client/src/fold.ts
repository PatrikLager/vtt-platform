// The TypeScript fold — a mirror of internal/engine/apply.go's Apply.
//
// "Mirror" is load-bearing: parity includes REJECTING what Go rejects. A fold
// that quietly tolerates a malformed event would diverge from the server's
// own view of history and show a player a state the log does not support.
//
// IT MIRRORS GO'S MAPS, NOT ONLY GO'S LOGIC, and that is a claim about the
// data structure rather than the code. Every map below — st.Scenes, st.Actors,
// st.Tokens, st.Conditions, st.Notes, and the per-scene and per-actor maps
// this file builds — is a PROTOTYPE-LESS dictionary (state.ts's emptyMap, whose
// comment owns the reasoning). `{}` inherits from Object.prototype and a Go
// map inherits from nothing, so on an object literal a lookup of "toString" or
// "hasOwnProperty" finds a function and answers "yes, it is in the map" for
// something no writer ever put there, and an assignment keyed "__proto__"
// re-parents the map instead of storing an entry.
//
// Read that before writing a lookup or an assignment against any of them. The
// guards in this file are all written as if a lookup could only find what a
// writer put there — including the duplicate guards below, which read
// TRUTHINESS where Go reads presence and agree with it only because every
// value stored here is a fresh object and no fresh object is falsy. That is
// true now. It is true because of emptyMap, and it was false before it.

import type { DescField, DescMessage } from "@bufbuild/protobuf";

// ActorKind is imported as a VALUE, not just a type: the grant arm below
// compares against ACTOR_KIND_UNSPECIFIED, and `v.kind !== 0` would state the
// same rule in a form no reader can check against the contract.
import { ActorKind, NoteVisibility, Stance, UseAskedSchema, type Envelope } from "../../contract/gen/ts/vtt/v1/events_pb";
import {
  FoldError,
  emptyMap,
  newState,
  type Actor,
  type Reference,
  type Resource,
  type Scene,
  type SceneObject,
  type State,
  type Team,
  type Tile,
} from "./state";

/**
 * fold applies envelopes in order and returns the folded state. Keep it one
 * pass: the log only goes forward, so no later envelope cancels an earlier.
 */
export function fold(envelopes: Envelope[]): State {
  const st = newState();
  for (const env of envelopes) apply(st, env);
  return st;
}

function apply(st: State, env: Envelope): void {
  const seq = Number(env.sequence);
  const p = env.payload;

  switch (p.case) {
    case "sessionStarted": {
      if (st.Sessions.some((s) => s.EndSeq === 0)) {
        throw new FoldError(`session already open at sequence ${seq}`);
      }
      checkLen("session name", p.value.name, 0, 256);
      checkLen("session id", env.sessionId, 1, 128);
      // ID comes from the ENVELOPE, not the payload.
      st.Sessions.push({ ID: env.sessionId, Name: p.value.name, StartSeq: seq, EndSeq: 0 });
      return;
    }
    case "sessionEnded": {
      const open = st.Sessions.find((s) => s.EndSeq === 0);
      if (!open) throw new FoldError(`session ended with none open at sequence ${seq}`);
      open.EndSeq = seq;
      return;
    }
    case "sceneCreated": {
      const v = p.value;
      checkLen("scene id", v.sceneId, 1, 128);
      if (st.Scenes[v.sceneId]) throw new FoldError(`duplicate scene "${v.sceneId}"`);
      checkLen("scene name", v.name, 0, 256);
      const objectIds = new Set<string>();
      for (const o of v.objects) {
        checkLen("object id", o.objectId, 1, 128);
        if (objectIds.has(o.objectId)) throw new FoldError(`duplicate object "${o.objectId}" in scene "${v.sceneId}"`);
        objectIds.add(o.objectId);
      }
      // Translate the wire terrain into engine-shaped Tile/SceneObject,
      // mirroring apply.go's SceneCreated arm. tiles/objects may be empty —
      // a terrain-free scene is legal (Patrik's ruling 2026-08-13) — but
      // protobuf-es always materialises a map field as {} and a repeated
      // field as [] (never undefined; see copyActor's comment below for the
      // same guarantee on a repeated field), so no `?? {}` is needed here.
      const tiles = emptyMap<Tile>();
      for (const [k, t] of Object.entries(v.tiles)) {
        tiles[k] = { Kind: t.kind, Material: t.material, Art: t.art };
      }
      const objects: SceneObject[] = v.objects.map((o) => ({
        ObjectID: o.objectId,
        Kind: o.kind,
        X: o.at?.x ?? 0,
        Y: o.at?.y ?? 0,
        Width: o.width,
        Height: o.height,
        RotationDegrees: o.rotationDegrees,
        BlocksSight: o.blocksSight,
        BlocksMove: o.blocksMove,
        Art: o.art,
      }));
      st.Scenes[v.sceneId] = {
        ID: v.sceneId,
        Name: v.name,
        GridWidth: v.gridWidth,
        GridHeight: v.gridHeight,
        Tiles: tiles,
        Objects: objects,
        // Doors start CLOSED, mirroring apply.go's SceneCreated arm: a door
        // whose state was never recorded is shut — the fail-closed
        // direction (a door wrongly shut is a puzzle, a door wrongly open
        // is an ambush that does not happen). Initialised as a real empty
        // object, not left absent, so doorOpened/doorClosed below never
        // need their lazy-init guard for a scene built HERE.
        OpenDoors: emptyMap<boolean>(),
        // Explored starts empty too, mirroring apply.go's SceneCreated arm
        // (which leaves it nil — Go's zero value for "nothing"). A real empty
        // map here rather than nil, for the same reason OpenDoors is one:
        // TypeScript has no implicit "absent means empty" read, so sceneSeen
        // below can always write into it without its own lazy-init guard.
        Explored: emptyMap<boolean>(),
      };
      return;
    }
    case "doorOpened": {
      const v = p.value;
      const sc = st.Scenes[v.sceneId];
      if (!sc) throw new FoldError(`door opened in unknown scene "${v.sceneId}"`);
      if (!v.at) throw new FoldError(`door opened without position`);
      if (v.actorId !== "" && !st.Actors[v.actorId]) throw new FoldError(`door opened names unknown actor "${v.actorId}"`);
      ensureOpenDoors(sc)[doorKey(v.at.x, v.at.y)] = true;
      return;
    }
    case "doorClosed": {
      const v = p.value;
      const sc = st.Scenes[v.sceneId];
      if (!sc) throw new FoldError(`door closed in unknown scene "${v.sceneId}"`);
      if (!v.at) throw new FoldError(`door closed without position`);
      if (v.actorId !== "" && !st.Actors[v.actorId]) throw new FoldError(`door closed names unknown actor "${v.actorId}"`);
      // delete rather than set-false: restores the "never toggled" state
      // exactly, matching apply.go's DoorClosed arm — a door that is closed
      // either because it was just shut or because it was never touched
      // reads identically.
      delete ensureOpenDoors(sc)[doorKey(v.at.x, v.at.y)];
      return;
    }
    case "actorAdded": {
      const a = p.value.actor;
      if (!a || a.actorId === "") throw new FoldError("actor added with no actor or empty id");
      checkLen("actor id", a.actorId, 0, 128);
      if (st.Actors[a.actorId]) throw new FoldError(`duplicate actor "${a.actorId}"`);
      // CREATION DOES NOT CONFER CONTROL (visibility spec §5.1, Patrik's
      // ruling 2026-08-24), and this is the strict mirror of internal/engine's
      // ActorAdded arm — same rule, same two spellings, same refusal rather
      // than a silent drop. Read that arm for why: an actor created with a
      // controller and no kind was a party member with nobody having said so,
      // which is the archer leak through a second door.
      if (a.controllerId !== "" || a.controllerIds.length > 0) {
        throw new FoldError(
          `actor "${a.actorId}" added with a controller — creating an actor does not hand it ` +
            `to anyone; control is conferred by actor control granted, which also declares ` +
            `what the actor is`,
        );
      }
      checkLen("actor name", a.name, 0, 256);
      checkLen("module id", a.moduleId, 0, 128);
      checkKeys("resource name", a.resources);
      checkKeys("attribute name", a.attributes);
      // Keep these four in internal/engine's order (VTT-1421).
      checkKeys("category name", a.categories);
      checkWords("category value", Object.values(a.categories));
      checkKeys("per-value name", a.perValue);
      checkWords("per-value word", Object.values(a.perValue).flatMap((held) => Object.keys(held.numbers)));
      if (Object.hasOwn(a.references, "")) {
        throw new FoldError(`actor_added: actor "${a.actorId}" holds a reference with an empty id`);
      }
      st.Actors[a.actorId] = copyActor(a);
      return;
    }
    case "actorControlGranted": {
      const v = p.value;
      const a = requireControlTarget(st, v.actorId, v.participantId, "actor control granted");
      // The strict mirror of internal/engine's ActorControlGranted arm, down
      // to the ORDER: the grant declares what the actor is (visibility spec
      // §5.1) and it does so BEFORE the idempotent early return, because
      // idempotency is a rule about the control set and returning first would
      // swallow a standing change stated in the same event.
      //
      // CONDITIONAL, matching Go: a grant that says nothing says nothing, not
      // UNSPECIFIED. Clearing a declared kind on replay is a SILENT DEMOTION —
      // since §5.1's migration rule was deleted (2026-08-24) an absent kind is
      // not a party member, so the character drops off its own party's roster.
      if (v.kind !== ActorKind.UNSPECIFIED) a.kind = v.kind;
      if (a.controllerIds.includes(v.participantId)) return; // idempotent
      Object.assign(a, mirrorControl([...a.controllerIds, v.participantId]));
      return;
    }
    case "actorControlRevoked": {
      const v = p.value;
      const a = requireControlTarget(st, v.actorId, v.participantId, "actor control revoked");
      // Kind is untouched here, mirroring Go: a player leaving the table does
      // not turn their character into a monster (spec §5.1's second rule).
      Object.assign(a, mirrorControl(a.controllerIds.filter((id) => id !== v.participantId)));
      return;
    }
    case "resourceAdded": {
      const v = p.value;
      checkLen("resource name", v.resource, 1, 128);
      if (!v.value) throw new FoldError("resource added with no value");
      const a = st.Actors[v.actorId];
      if (!a) throw new FoldError(`resource added to unknown actor "${v.actorId}"`);
      if (a.resources[v.resource] !== undefined) {
        throw new FoldError(`resource "${v.resource}" already held by actor "${v.actorId}"`);
      }
      a.resources = withResources(a.resources, v.resource, heldResource(v.value));
      return;
    }
    case "resourceRemoved": {
      const v = p.value;
      const a = st.Actors[v.actorId];
      if (!a) throw new FoldError(`resource removed from unknown actor "${v.actorId}"`);
      if (a.resources[v.resource] === undefined) {
        throw new FoldError(`resource "${v.resource}" not held by actor "${v.actorId}"`);
      }
      a.resources = withResources(a.resources, v.resource, undefined);
      return;
    }
    // Refuse in engine.Apply's order and words, less their "engine: " prefix;
    // an id is quoted as written where Go's %q escapes (VTT-1024, VTT-1025,
    // VTT-1497).
    case "referenceAdded": {
      const v = p.value;
      if (v.referenceId === "") throw new FoldError("reference_added requires a reference id");
      const r = v.reference;
      if (!r) throw new FoldError("reference_added requires a reference");
      const a = st.Actors[v.actorId];
      if (!a) throw new FoldError(`reference_added names unknown actor "${v.actorId}"`);
      if (a.references[v.referenceId] !== undefined) {
        throw new FoldError(`actor "${v.actorId}" already holds reference "${v.referenceId}"`);
      }
      a.references = withReferences(a.references, v.referenceId, { entryId: r.entryId, place: r.place, state: r.state, tally: r.tally });
      return;
    }
    case "referenceRemoved": {
      const v = p.value;
      const a = st.Actors[v.actorId];
      if (!a) throw new FoldError(`reference_removed names unknown actor "${v.actorId}"`);
      if (a.references[v.referenceId] === undefined) {
        throw new FoldError(`actor "${v.actorId}" does not hold reference "${v.referenceId}"`);
      }
      a.references = withReferences(a.references, v.referenceId, undefined);
      return;
    }
    case "referenceChanged": {
      const v = p.value;
      const a = st.Actors[v.actorId];
      if (!a) throw new FoldError(`reference_changed names unknown actor "${v.actorId}"`);
      const was = a.references[v.referenceId];
      if (was === undefined) {
        throw new FoldError(`actor "${v.actorId}" does not hold reference "${v.referenceId}"`);
      }
      a.references = withReferences(a.references, v.referenceId, { entryId: was.entryId, place: v.place, state: v.state, tally: v.tally });
      return;
    }
    case "tokenPlaced": {
      const v = p.value;
      // Error ORDER matters: Go checks the id, duplicate, scene, actor, position.
      checkLen("token id", v.tokenId, 1, 128);
      if (st.Tokens[v.tokenId]) throw new FoldError(`duplicate token "${v.tokenId}"`);
      if (!st.Scenes[v.sceneId]) throw new FoldError(`token placed on unknown scene "${v.sceneId}"`);
      if (!st.Actors[v.actorId]) throw new FoldError(`token placed for unknown actor "${v.actorId}"`);
      if (!v.position) throw new FoldError(`token "${v.tokenId}" placed with no position`);
      st.Tokens[v.tokenId] = {
        ID: v.tokenId,
        SceneID: v.sceneId,
        ActorID: v.actorId,
        X: v.position.x,
        Y: v.position.y,
        Name: v.name,
        Notes: v.notes,
        GMName: v.gmName,
        GMNotes: v.gmNotes,
      };
      return;
    }
    case "tokenMoved": {
      const v = p.value;
      const tok = st.Tokens[v.tokenId];
      if (!tok) throw new FoldError(`unknown token "${v.tokenId}" moved`);
      if (!v.to) throw new FoldError(`token "${v.tokenId}" moved with no destination`);
      checkLen("move reason", v.reason, 0, 256);
      checkLen("move scene id", v.sceneId, 1, 128);
      tok.X = v.to.x;
      tok.Y = v.to.y;
      return;
    }
    case "tokenDescribed": {
      const v = p.value;
      const tok = st.Tokens[v.tokenId];
      if (!tok) throw new FoldError(`unknown token "${v.tokenId}" described`);
      tok.Name = v.name;
      tok.Notes = v.notes;
      tok.GMName = v.gmName;
      tok.GMNotes = v.gmNotes;
      return;
    }
    case "tokenRemoved": {
      // Keep this apart from tokenHidden below: remove_token and remove_actor's
      // batch make this in the world's log, while tokenHidden is a character
      // log's own entry for a token leaving one viewer's sight (SPEC-016). Word
      // the refusal as tokenMoved's, "removed" for "moved", as apply.go does.
      const v = p.value;
      if (!st.Tokens[v.tokenId]) throw new FoldError(`unknown token "${v.tokenId}" removed`);
      delete st.Tokens[v.tokenId];
      return;
    }
    case "actorRemoved": {
      // Remove the actor and never its tokens: remove_actor's batch takes them
      // off first (SPEC-017). Refuse a removal that would leave one standing,
      // mirroring internal/engine's ActorRemoved arm guard for guard.
      const v = p.value;
      const a = st.Actors[v.actorId];
      if (!a) throw new FoldError(`unknown actor "${v.actorId}" removed`);
      // The first token in id order, so the message reads the same way twice —
      // mirroring the Go arm, which sorts for the same reason.
      const standing = Object.keys(st.Tokens)
        .filter((id) => st.Tokens[id]!.ActorID === v.actorId)
        .sort()[0];
      if (standing !== undefined) {
        throw new FoldError(
          `actor "${v.actorId}" still has token "${standing}" on the board — ` +
            `a token cannot outlive its actor`,
        );
      }
      delete st.Actors[v.actorId];
      // AND ITS CONDITIONS, which is a CONSEQUENCE of the actor leaving and
      // not a second cascade — st.Conditions is keyed by actor id and holds
      // facts ABOUT the actor, exactly as its controllerIds do. Mirrors Go's
      // `delete(st.Conditions, ...)`; leaving them behind would make the first
      // conditionApplied on a later actor with the same id a duplicate, which
      // both folds refuse.
      delete st.Conditions[v.actorId];
      return;
    }
    case "tokenHidden": {
      // Never refuse a token already gone: the projection may re-send a hide,
      // and a FoldError recurs on every later fold of this log, freezing the
      // folded state. Mirror apply.go's TokenHidden case.
      delete st.Tokens[p.value.tokenId];
      return;
    }
    case "sceneSeen": {
      const v = p.value;
      const sc = st.Scenes[v.sceneId];
      if (!sc) throw new FoldError(`scene seen for unknown scene "${v.sceneId}"`);
      // sceneCreated above always sets Tiles, Objects and Explored on any
      // Scene built through the fold, but Scene marks all three optional
      // (state.ts) to let bare test literals elsewhere keep compiling — so
      // this arm defaults defensively before writing, the same guard shape
      // ensureOpenDoors below uses for doorOpened/doorClosed.
      if (!sc.Tiles) sc.Tiles = emptyMap<Tile>();
      if (!sc.Explored) sc.Explored = emptyMap<boolean>();
      if (!sc.Objects) sc.Objects = [];
      // TWO FIELDS, TWO SOURCES, and they are no longer the same set. Visible
      // comes from v.visible — the server's own sight answer, which owes
      // nothing to terrain — and is REPLACED wholesale, because sceneSeen
      // carries the whole current visible set every time (spec §5). Explored
      // keeps unioning TILE keys: it is terrain remembered, and a square with
      // no terrain has nothing to remember and nothing to fog.
      //
      // It read `sc.Visible[key] = true` inside the tile loop until 2026-08-22,
      // which made "visible" mean "visible AND declares terrain" and hid a
      // player's own token on a scene with no tiles. The list becomes a set
      // here rather than on the wire because a set has no second axis (see the
      // field's own comment in events.proto).
      //
      // EMPTY IS NOT UNDEFINED. A sceneSeen with no visible squares is the
      // projection reporting a scene gone dark, and it must leave `{}` rather
      // than the `undefined` that means no projection ever arrived (state.ts's
      // Scene.Visible on why those differ). Mirrors internal/engine/apply.go's
      // SceneSeen arm.
      sc.Visible = emptyMap<boolean>();
      for (const sq of v.visible) sc.Visible[sq] = true;
      for (const [key, ref] of Object.entries(v.tiles)) {
        sc.Tiles[key] = { Kind: ref.kind, Material: ref.material, Art: ref.art };
        sc.Explored[key] = true;
      }
      for (const o of v.objects) {
        const i = sc.Objects.findIndex((e) => e.ObjectID === o.objectId);
        const got = {
          ObjectID: o.objectId, Kind: o.kind,
          X: o.at?.x ?? 0, Y: o.at?.y ?? 0,
          Width: o.width, Height: o.height,
          RotationDegrees: o.rotationDegrees,
          BlocksSight: o.blocksSight, BlocksMove: o.blocksMove, Art: o.art,
        };
        if (i >= 0) sc.Objects[i] = got; else sc.Objects.push(got);
      }
      return;
    }
    case "conditionApplied": {
      const v = p.value;
      checkLen("condition id", v.conditionId, 1, 128);
      if (!st.Actors[v.actorId]) {
        throw new FoldError(`condition applied to unknown actor "${v.actorId}"`);
      }
      const list = st.Conditions[v.actorId] ?? [];
      if (list.some((c) => c.ID === v.conditionId)) {
        throw new FoldError(`duplicate condition "${v.conditionId}" on actor "${v.actorId}"`);
      }
      // Append order is preserved and never sorted.
      list.push({ ID: v.conditionId, Source: v.source, AppliedSeq: seq });
      st.Conditions[v.actorId] = list;
      return;
    }
    case "conditionRemoved": {
      const v = p.value;
      if (!st.Actors[v.actorId]) {
        throw new FoldError(`condition removed from unknown actor "${v.actorId}"`);
      }
      const list = st.Conditions[v.actorId] ?? [];
      const idx = list.findIndex((c) => c.ID === v.conditionId);
      if (idx < 0) {
        throw new FoldError(`condition "${v.conditionId}" not present on actor "${v.actorId}"`);
      }
      list.splice(idx, 1); // first match only
      // The key is RETAINED even when the slice empties — Go keeps it, and an
      // absent key vs an empty slice is visible in the dump.
      st.Conditions[v.actorId] = list;
      return;
    }
    case "noteUpserted": {
      const v = p.value;
      checkLen("note key", v.key, 1, 128);
      checkLen("note title", v.title, 0, 256);
      checkLen("note text", v.text, 1, 8192);
      st.Notes[v.key] = { Title: v.title, Text: v.text, UpdatedSeq: seq, Visibility: v.visibility };
      return;
    }
    case "noteDeleted": {
      const v = p.value;
      if (!st.Notes[v.key]) throw new FoldError(`note "${v.key}" deleted but not present`);
      delete st.Notes[v.key];
      return;
    }
    case "resourceChanged": {
      const v = p.value;
      const actor = st.Actors[v.actorId];
      if (!actor) throw new FoldError(`resource changed on unknown actor "${v.actorId}"`);
      const res = actor.resources?.[v.resource];
      if (!res) {
        throw new FoldError(
          `resource changed for unknown resource "${v.resource}" on actor "${v.actorId}"`,
        );
      }
      // Go computes in int64 so int32 cannot wrap before the clamp; JS numbers
      // are exact across this range.
      let computed = res.current + v.delta;
      const min = res.min ?? 0;
      if (computed < min) computed = min;
      if (res.max > 0 && computed > res.max) computed = res.max; // max <= 0 = unlimited
      if (computed !== v.newValue) {
        throw new FoldError(
          `resource "${v.resource}" on actor "${v.actorId}": event new_value ${v.newValue} ` +
            `does not match computed ${computed}`,
        );
      }
      if (v.changed !== undefined && v.changed !== computed - res.current) {
        throw new FoldError(
          `resource "${v.resource}" on actor "${v.actorId}": event changed ${v.changed} ` +
            `does not match computed ${computed - res.current}`,
        );
      }
      // The bounds are carried over from state, never taken from the event.
      actor.resources[v.resource] = { current: computed, max: res.max, min: res.min };
      return;
    }
    case "narrationAdded": {
      // Validates but does not mutate: narration lives in the log, and the
      // folded state has no field for it. A malformed one still fails the
      // fold, because the server would never have accepted it.
      const v = p.value;
      checkLen("narration text", v.text, 1, 8192);
      checkLen("narration as", v.as, 0, 256);
      if (v.anchorFromSeq !== 0n || v.anchorToSeq !== 0n) {
        if (v.anchorFromSeq <= 0n || v.anchorToSeq <= 0n) {
          throw new FoldError("narration anchor requires both ends set");
        }
        if (v.anchorFromSeq > v.anchorToSeq) {
          throw new FoldError("narration anchor_from_seq must not exceed anchor_to_seq");
        }
        if (v.anchorToSeq >= env.sequence) {
          throw new FoldError("narration anchor must point backwards");
        }
      }
      return;
    }
    case "whisperAdded": {
      const v = p.value;
      checkLen("whisper text", v.text, 1, 8192);
      const named = v.fromActorId === "" ? v.toActorIds : [...v.toActorIds, v.fromActorId];
      for (const id of named) {
        if (!st.Actors[id]) throw new FoldError(`whisper names unknown actor "${id}"`);
      }
      return;
    }
    case "adventureLoaded":
      checkLen("adventure id", p.value.adventureId, 1, 128);
      checkLen("adventure name", p.value.name, 0, 256);
      return;
    case "rulesetNamed":
      checkLen("ruleset id", p.value.rulesetId, 1, 128);
      checkLen("ruleset version", p.value.version, 1, 128);
      checkLen("ruleset name", p.value.name, 1, 256);
      st.RulesetID = p.value.rulesetId;
      st.RulesetVersion = p.value.version;
      st.RulesetName = p.value.name;
      return;
    case "abilityUsed":
      checkLen("ability id", p.value.abilityId, 1, 128);
      return;
    case "useAsked": {
      const v = p.value;
      checkLen("use id", v.useId, 1, 128);
      checkLen("ability id", v.soFar?.abilityId ?? "", 1, 128);
      checkLen("question", v.question?.wording ?? "", 1, 256);
      for (const o of v.question?.options ?? []) {
        checkLen("option label", o.label, 0, 128);
        checkLen("option name", o.name, 0, 256);
      }
      if (st.Waiting) throw new FoldError(`use "${v.useId}" asks while use "${st.Waiting.useId}" waits`);
      st.Waiting = v;
      return;
    }
    case "useReplied": {
      const g = p.value.given;
      checkLen("reply text", g?.text ?? "", 0, 8192);
      const open = st.Waiting?.question?.ordinal;
      if (st.Waiting && (g?.ordinal ?? 0) !== open) throw new FoldError(`reply to question ${g?.ordinal} while question ${open} is open`);
      closeQuestion(st, p.value.useId);
      return;
    }
    case "useBrokenOff":
    case "questionClosed":
      closeQuestion(st, p.value.useId);
      return;
    case "teamAdded": {
      const v = p.value;
      const teams = st.Teams ?? emptyMap<Team>();
      checkLen("team id", v.teamId, 1, 128);
      checkLen("team name", v.name, 1, 256);
      if (teams[v.teamId]) throw new FoldError(`team "${v.teamId}" is already held`);
      const stances = emptyMap<Stance>();
      for (const s of v.stances) {
        if (!teams[s.teamId]) throw new FoldError(`team "${v.teamId}" names a stance toward team "${s.teamId}", which is not held`);
        if (stances[s.teamId] !== undefined) throw new FoldError(`team "${v.teamId}" names team "${s.teamId}" twice`);
        if (!isStance(s.stance)) throw new FoldError(`team "${v.teamId}" names no stance toward team "${s.teamId}"`);
        stances[s.teamId] = s.stance;
      }
      for (const other of Object.keys(teams)) {
        if (stances[other] === undefined) throw new FoldError(`team "${v.teamId}" has no stance toward team "${other}"`);
      }
      for (const [other, s] of Object.entries(stances)) teams[other]!.Stances[v.teamId] = s;
      teams[v.teamId] = { Name: v.name, Stances: stances };
      st.Teams = teams;
      return;
    }
    case "stanceChanged": {
      const v = p.value;
      const a = st.Teams?.[v.teamA], b = st.Teams?.[v.teamB];
      if (!a) throw new FoldError(`stance changed for team "${v.teamA}", which is not held`);
      if (!b) throw new FoldError(`stance changed for team "${v.teamB}", which is not held`);
      if (v.teamA === v.teamB) throw new FoldError(`stance changed for team "${v.teamA}" toward itself`);
      if (!isStance(v.stance)) throw new FoldError(`stance changed for teams "${v.teamA}" and "${v.teamB}" names no stance`);
      a.Stances[v.teamB] = v.stance;
      b.Stances[v.teamA] = v.stance;
      return;
    }
    case "actorTeamChanged": {
      // Refuse nothing of the team: a player's log names teams it does not
      // hold (SPEC-030).
      const a = st.Actors[p.value.actorId];
      if (!a) throw new FoldError(`team changed for unknown actor "${p.value.actorId}"`);
      a.teamId = p.value.teamId;
      return;
    }
    // Recorded on the log, no effect on folded state; an unknown variant is
    // skipped, as the server's own replay skips it.
    case "attackRolled":
    default:
      return;
  }
}

/**
 * doorKey matches Go's gridKey: "x,y", column then row, comma-separated
 * (maps-as-geometry spec §4.1) — SceneCreated's Tiles map and OpenDoors are
 * both keyed this way, so this fold and apply.go's have to agree on it.
 *
 * Exported so view/doors.ts's doorCommandFor can read a folded scene's
 * Tiles/OpenDoors the same way this fold writes them, rather than inventing
 * a second key format that could drift from this one.
 */
export function doorKey(x: number, y: number): string {
  return `${x},${y}`;
}

/**
 * ensureOpenDoors is the TS analogue of apply.go's fix-round-2 nil-map
 * guard. OpenDoors is optional on Scene ONLY to let bare Scene literals
 * elsewhere in this test suite keep compiling (see state.ts's comment on
 * Scene) — fold's own sceneCreated arm above always sets it, but a Scene
 * built some other way might not have it, and writing straight into a
 * missing property throws instead of erroring cleanly. Go's equivalent bug
 * was a nil-map panic in the fold; this is the same shape of mistake,
 * caught here before it needed its own fix round.
 */
function ensureOpenDoors(sc: Scene): Record<string, boolean> {
  if (!sc.OpenDoors) sc.OpenDoors = emptyMap<boolean>();
  return sc.OpenDoors;
}

/** requireControlTarget mirrors internal/engine's controlTarget (SPEC-018). */
function requireControlTarget(st: State, actorId: string, participantId: string, what: string): Actor {
  if (participantId === "") throw new FoldError(`${what} requires a participant id`);
  checkLen("participant id", participantId, 0, 128);
  const a = st.Actors[actorId];
  if (!a) throw new FoldError(`${what} names unknown actor "${actorId}"`);
  return a;
}

function checkKeys(what: string, m: Record<string, unknown>): void {
  checkWords(what, Object.keys(m));
}

function checkWords(what: string, words: readonly string[]): void {
  if (words.includes("")) checkLen(what, "", 1, 128);
  for (const w of words) checkLen(what, w, 0, 128);
}

// Refuse a use that is not the open one.
function closeQuestion(st: State, useId: string): void {
  if (st.Waiting?.useId !== useId) throw new FoldError(`use "${useId}" does not wait`);
  delete st.Waiting;
}

function isStance(s: Stance): boolean {
  return s === Stance.ENEMY || s === Stance.NEUTRAL || s === Stance.ALLIED;
}

function checkLen(what: string, s: string, min: number, max: number): void {
  const n = new TextEncoder().encode(s).length; // BYTE length, as Go measures
  if (n < min) throw new FoldError(`${what} is shorter than ${min} bytes`);
  if (n > max) throw new FoldError(`${what} exceeds ${max} bytes`);
}

function heldResource(r: { current: number; max: number; min: number }): Resource {
  return { current: r.current, max: r.max, min: r.min === 0 ? undefined : r.min };
}

// Return a fresh map, never write the held one: a caller may hold it.
function withResources(
  held: Record<string, Resource>, name: string, value: Resource | undefined,
): Record<string, Resource> {
  const out = emptyMap<Resource>();
  for (const [k, r] of Object.entries(held)) {
    if (k !== name) out[k] = r;
  }
  if (value !== undefined) out[name] = value;
  return out;
}

// Return a fresh map, never write the held one, as withResources does.
function withReferences(
  held: Record<string, Reference>, id: string, value: Reference | undefined,
): Record<string, Reference> {
  const out = emptyMap<Reference>();
  for (const [k, r] of Object.entries(held)) {
    if (k !== id) out[k] = r;
  }
  if (value !== undefined) out[id] = value;
  return out;
}

function copyActor(a: {
  actorId: string;
  name: string;
  moduleId: string;
  attributes: Record<string, number>;
  resources: Record<string, { current: number; max: number; min: number }>;
  controllerId: string;
  controllerIds: string[];
  kind: ActorKind;
  references: Record<string, Reference>;
  teamId: string;
  categories: Record<string, string>;
  perValue: Record<string, { numbers: Record<string, number> }>;
}): Actor {
  const resources = emptyMap<Resource>();
  for (const [k, v] of Object.entries(a.resources ?? {})) {
    resources[k] = heldResource(v);
  }
  const references = emptyMap<Reference>();
  for (const [k, r] of Object.entries(a.references)) {
    references[k] = { entryId: r.entryId, place: r.place, state: r.state, tally: r.tally };
  }
  const perValue = emptyMap<Record<string, number>>();
  for (const [k, held] of Object.entries(a.perValue)) {
    perValue[k] = Object.assign(emptyMap<number>(), held.numbers);
  }
  return {
    actorId: a.actorId,
    name: a.name,
    moduleId: a.moduleId,
    attributes: Object.assign(emptyMap<number>(), a.attributes),
    resources,
    references,
    teamId: a.teamId,
    categories: Object.assign(emptyMap<string>(), a.categories),
    perValue,
    // VERBATIM, and no migration here — the strict mirror of internal/engine's
    // Apply, which gets this for free from proto.Clone. "Absent + a controller
    // means a party member" (visibility spec §5.1) is a READER's rule: applying
    // it here would make state say something the log never said, and the dump
    // this fold is byte-compared against is a rendering of the log.
    kind: a.kind,
    // ALWAYS EMPTY, and mirrorControl is still called rather than the pair
    // being written out as literals: it is the one place the "controllerId is
    // controllerIds[0]" rule lives, and a fold that spelled the empty case out
    // by hand would be a second statement of it that could drift.
    //
    // The branch that used to sit here — seed the set from controllerId, strip
    // empty ids — is gone with the seeding it existed for: the actorAdded arm
    // above now REFUSES an actor that declares either field, so by the time
    // copyActor runs there is nothing to seed and nothing to strip.
    ...mirrorControl([]),
  };
}

/**
 * mirrorControl derives controllerId from the set, matching internal/engine's
 * fold exactly: controllerIds[0] when non-empty, "" when empty.
 *
 * Both folds must agree byte-for-byte — scenarios/goldens is compared against
 * BOTH (client/test/fold-parity.test.ts and internal/harness's
 * TestFoldGoldenCorpus), which is the keystone this project rests on. A
 * divergence here is not a display bug; it is the two implementations
 * disagreeing about who controls a character.
 */
function mirrorControl(ids: string[]): { controllerId: string; controllerIds: string[] } {
  const first = ids[0];
  return { controllerId: first ?? "", controllerIds: ids };
}

/**
 * foldToDumpJSON renders the fold as cmd/vtt's writeDump does a world seat's,
 * byte for byte: keep the top level in sorted key order and each struct in its
 * Go field order, as Go's encoder emits them.
 */
export function foldToDumpJSON(envelopes: Envelope[]): string {
  const st = fold(envelopes);
  let head = 0;
  for (const e of envelopes) if (Number(e.sequence) > head) head = Number(e.sequence);

  // Top level: Go marshals a map, so keys are SORTED.
  const out: Record<string, unknown> = {
    Actors: sortedMap(st.Actors, actorJSON),
    Conditions: sortedMap(st.Conditions, (cs) => cs.map((c) => ({ ...c }))),
    Notes: sortedMap(st.Notes, (n) => {
      const note: Record<string, unknown> = { Title: n.Title, Text: n.Text, UpdatedSeq: n.UpdatedSeq };
      if (n.Visibility !== NoteVisibility.UNSPECIFIED) note["Visibility"] = n.Visibility;
      return note;
    }),
    // Keep these three optional in State: encode drops an undefined key as
    // engine.State's `json:",omitempty"` drops "" (VTT-987).
    RulesetID: st.RulesetID,
    RulesetName: st.RulesetName,
    RulesetVersion: st.RulesetVersion,
    Scenes: sortedMap(st.Scenes, (s) => {
      // `?? {}` / `?? []` are the same defaulting state.ts's comment on
      // Scene calls for: these fields are optional only to let bare test
      // fixtures compile, but a real fold always sets them, so this is
      // belt-and-braces rather than a path any golden actually exercises.
      const scene: Record<string, unknown> = {
        ID: s.ID,
        Name: s.Name,
        GridWidth: s.GridWidth,
        GridHeight: s.GridHeight,
        Tiles: sortedMap(s.Tiles ?? {}, (t) => ({ Kind: t.Kind, Material: t.Material, Art: t.Art })),
        Objects: (s.Objects ?? []).map((o) => ({
          ObjectID: o.ObjectID,
          Kind: o.Kind,
          X: o.X,
          Y: o.Y,
          Width: o.Width,
          Height: o.Height,
          RotationDegrees: o.RotationDegrees,
          BlocksSight: o.BlocksSight,
          BlocksMove: o.BlocksMove,
          Art: o.Art,
        })),
        OpenDoors: sortedMap(s.OpenDoors ?? {}, (v) => v),
      };
      // Keep Explored's key omitted when empty, as Go's `json:",omitempty"` on
      // Scene.Explored (state.go) does: every scenarios/goldens/*/state.json
      // comes from a log with no sceneSeen, so an unconditional key fails
      // client/test/fold-parity.test.ts. A populated one comes only from a
      // character log (SPEC-016).
      const explored = s.Explored ?? {};
      if (Object.keys(explored).length > 0) {
        scene.Explored = sortedMap(explored, (v) => v);
      }
      // Keep Visible's key omitted when empty, as Go's `json:",omitempty"` on
      // Scene.Visible does and Explored above does. A world log carries no
      // sceneSeen, so scenarios/goldens/ holds this field absent; a populated
      // one comes only from a character log (SPEC-016).
      const visible = s.Visible ?? {};
      if (Object.keys(visible).length > 0) {
        scene.Visible = sortedMap(visible, (v) => v);
      }
      return scene;
    }),
    // A Go nil slice marshals as null, not [].
    Sessions: st.Sessions.length === 0 ? null : st.Sessions.map((s) => ({
      ID: s.ID,
      Name: s.Name,
      StartSeq: s.StartSeq,
      EndSeq: s.EndSeq,
    })),
    // Keep Teams optional in State, as the three ruleset keys are.
    Teams: st.Teams && sortedMap(st.Teams, (t) => ({ Name: t.Name, Stances: sortedMap(t.Stances, (s) => s) })),
    Tokens: sortedMap(st.Tokens, (t) => {
      const tok: Record<string, unknown> = { ID: t.ID, SceneID: t.SceneID, ActorID: t.ActorID, X: t.X, Y: t.Y };
      if (t.Name) tok["Name"] = t.Name;
      if (t.Notes) tok["Notes"] = t.Notes;
      if (t.GMName) tok["GMName"] = t.GMName;
      if (t.GMNotes) tok["GMNotes"] = t.GMNotes;
      return tok;
    }),
    Waiting: st.Waiting && messageJSON(UseAskedSchema, st.Waiting as unknown as Record<string, unknown>),
    headSequence: head,
  };
  return encode(out, "").replace(/[<>&\u2028\u2029]/g, goEscape) + "\n";
}

// Match encoding/json: < > & by its HTML escaping, U+2028 and U+2029 always.
function goEscape(c: string): string {
  return "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0");
}

// Never build a map's dump as an object: an object writes integer-like keys
// first, and Go writes every key in the byte order of its UTF-8 (VTT-1028).
class Sorted {
  constructor(readonly entries: readonly (readonly [string, unknown])[]) {}
}

function sortedMap<T, U>(m: Record<string, T>, f: (v: T) => U): Sorted {
  return new Sorted(Object.keys(m).sort(byUTF8).map((k) => [k, f(m[k]!)] as const));
}

/** byUTF8 orders two strings by their code points, as Go orders their UTF-8 bytes. */
function byUTF8(a: string, b: string): number {
  for (let i = 0; i < a.length && i < b.length;) {
    const x = a.codePointAt(i)!;
    const y = b.codePointAt(i)!;
    if (x !== y) return x < y ? -1 : 1;
    i++;
  }
  return a.length - b.length;
}

/** encode writes a value the dump holds as JSON.stringify(v, null, 2) does, a Sorted in order. */
function encode(v: unknown, pad: string): string {
  const inner = pad + "  ";
  const field = ([k, x]: readonly [string, unknown]) => `${JSON.stringify(k)}: ${encode(x, inner)}`;
  if (v instanceof Sorted) return block("{", "}", v.entries.map(field), pad);
  if (Array.isArray(v)) return block("[", "]", v.map((x) => encode(x, inner)), pad);
  if (v !== null && typeof v === "object") {
    return block("{", "}", Object.entries(v).filter(([, x]) => x !== undefined).map(field), pad);
  }
  return JSON.stringify(v);
}

function block(open: string, close: string, items: string[], pad: string): string {
  return items.length === 0 ? open + close : `${open}\n${pad}  ${items.join(`,\n${pad}  `)}\n${pad}${close}`;
}

/**
 * messageJSON writes a message that holds no map, no oneof and no 64-bit number
 * as Go's encoding/json writes its generated struct.
 */
function messageJSON(schema: DescMessage, m: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const f of schema.fields) out[f.name] = fieldJSON(f, m[f.localName]);
  return out;
}

// Answer undefined for what Go's omitempty leaves out: encode drops it.
function fieldJSON(f: DescField, v: unknown): unknown {
  const one = (x: unknown) => (f.message ? messageJSON(f.message, x as Record<string, unknown>) : x);
  if (Array.isArray(v)) return v.length === 0 ? undefined : v.map(one);
  const unset = f.proto.proto3Optional ? v === undefined : !v;
  return unset ? undefined : one(v);
}

/** Actor as Go's encoding/json emits it: snake_case, omitempty, field order. */
function actorJSON(a: Actor): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  if (a.actorId !== "") out["actor_id"] = a.actorId;
  if (a.name !== "") out["name"] = a.name;
  if (a.moduleId !== "") out["module_id"] = a.moduleId;
  if (Object.keys(a.attributes).length > 0) out["attributes"] = sortedMap(a.attributes, (v) => v);
  if (Object.keys(a.resources).length > 0) {
    out["resources"] = sortedMap(a.resources, (r) => {
      const o: Record<string, number> = {};
      if (r.current !== 0) o["current"] = r.current; // omitempty
      if (r.max !== 0) o["max"] = r.max;
      if (r.min !== undefined) o["min"] = r.min;
      return o;
    });
  }
  if (a.controllerId !== "") out["controller_id"] = a.controllerId;
  if (a.controllerIds.length > 0) out["controller_ids"] = a.controllerIds;
  // Kind is a NUMBER, not the enum name: `vtt state dump` marshals the
  // protobuf-generated Actor with encoding/json, which prints an int32 enum
  // as its integer. Each is omitted when zero or empty, as `omitempty` does.
  if (a.kind !== 0) out["kind"] = a.kind;
  if (Object.keys(a.references).length > 0) {
    out["references"] = sortedMap(a.references, (r) => {
      const o: Record<string, string | number> = {};
      if (r.entryId !== "") o["entry_id"] = r.entryId;
      if (r.place !== "") o["place"] = r.place;
      if (r.state !== "") o["state"] = r.state;
      if (r.tally !== undefined) o["tally"] = r.tally;
      return o;
    });
  }
  if (a.teamId !== "") out["team_id"] = a.teamId;
  if (Object.keys(a.categories).length > 0) out["categories"] = sortedMap(a.categories, (v) => v);
  if (Object.keys(a.perValue).length > 0) {
    out["per_value"] = sortedMap(a.perValue, (held) => {
      const o: Record<string, unknown> = {};
      if (Object.keys(held).length > 0) o["numbers"] = sortedMap(held, (v) => v);
      return o;
    });
  }
  return out;
}

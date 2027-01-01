// Build commands through the generated types: protojson writes int64 fields
// as strings and omits empty scalars, as the server's fixtures do. A builder
// client/test/commands.test.ts checks against a contract/testdata fixture
// holds the server's shape; one it checks against its own literal holds only
// its own.

import { create, type MessageInitShape } from "@bufbuild/protobuf";
import {
  ClientCommandSchema,
  JoinDoor,
  type ClientCommand,
} from "../../contract/gen/ts/vtt/v1/commands_pb";
import { ActorKind, ActorSchema, type GivenSchema, type NoteVisibility, type Stance } from "../../contract/gen/ts/vtt/v1/events_pb";
import { fromJson } from "@bufbuild/protobuf";

export interface Point {
  x: number;
  y: number;
}

let counter = 0;

/**
 * A per-send unique request id. Correlation depends on uniqueness: Wire keys
 * its pending map by this, so a duplicate would resolve the wrong caller's
 * promise. crypto.randomUUID where available, with a monotonic counter as the
 * fallback so a non-browser embedder still gets distinct ids.
 */
function requestId(): string {
  const rand =
    typeof crypto !== "undefined" && "randomUUID" in crypto
      ? crypto.randomUUID()
      : `${Date.now().toString(36)}-${(counter++).toString(36)}`;
  return `req-${rand}`;
}

export function moveToken(tokenId: string, to: Point, reason?: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: {
      case: "moveToken",
      value: { tokenId, to, ...(reason ? { reason } : {}) },
    },
  });
}

export function useAbility(
  actorId: string,
  abilityId: string,
  targetIds: string[],
  referenceId: string,
): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "useAbility", value: { actorId, abilityId, targetIds, referenceId } },
  });
}

/** replyToQuestion gives the open question of the use useId its reply (VTT-1459, VTT-1460). */
export function replyToQuestion(useId: string, given: MessageInitShape<typeof GivenSchema>): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "replyToQuestion", value: { useId, given } },
  });
}

/** breakOffUse ends the use useId while it waits (VTT-1450). */
export function breakOffUse(useId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "breakOffUse", value: { useId } },
  });
}

/** speakAs builds a player's line in character, as the party member actorId (VTT-500). */
export function speakAs(text: string, actorId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "addNarration", value: { text, actorId } },
  });
}

/** addWhisper builds the DM's whisper to party members, or a player's to the DM from one (VTT-587). */
export function addWhisper(text: string, toActorIds: readonly string[], fromActorId?: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "addWhisper", value: { text, toActorIds: [...toActorIds], ...(fromActorId ? { fromActorId } : {}) } },
  });
}

/** speakOutOfCharacter builds a line out of character, carrying `as` when given (VTT-501). */
export function speakOutOfCharacter(text: string, as?: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "addNarration", value: { text, outOfCharacter: true, ...(as ? { as } : {}) } },
  });
}

/**
 * addNarration builds a story entry. `as` is the in-character speaker and is
 * omitted when empty; anchor is a BACKWARD-pointing inclusive range naming
 * the events this narration describes.
 */
export function addNarration(
  text: string,
  as?: string,
  anchor?: [number, number],
): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: {
      case: "addNarration",
      value: {
        text,
        ...(as ? { as } : {}),
        ...(anchor ? { anchorFromSeq: BigInt(anchor[0]), anchorToSeq: BigInt(anchor[1]) } : {}),
      },
    },
  });
}

export function upsertNote(key: string, title: string, text: string, visibility: NoteVisibility): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "upsertNote", value: { key, title, text, visibility } },
  });
}


// --- DM commands ------------------------------------------------------------

export function startSession(name: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "startSession", value: { name } },
  });
}

export function endSession(): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "endSession", value: {} },
  });
}

export function placeToken(
  tokenId: string,
  sceneId: string,
  actorId: string,
  position: Point,
): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    // `position` is always set, even at 0,0: protojson omits empty MESSAGES
    // as well as empty scalars, and a place with no position is rejected.
    command: { case: "placeToken", value: { tokenId, sceneId, actorId, position } },
  });
}

/** Rewrite a placed token's four texts at once; an empty one is cleared (VTT-479). */
export function describeToken(
  tokenId: string,
  name: string,
  notes: string,
  gmName: string,
  gmNotes: string,
): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "describeToken", value: { tokenId, name, notes, gmName, gmNotes } },
  });
}

/**
 * Take a token off the board, for good (retraction-leaves spec §5.1: "takes
 * a piece off the board"). NOT the same thing as a token going out of sight —
 * that is a viewer-side TokenHidden the server projects; this appends a real
 * TokenRemoved that removes the piece for everyone, permanently. DM/agent
 * only (see internal/gateway/authz.go's commandRoles "remove_token" row).
 */
export function removeToken(tokenId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "removeToken", value: { tokenId } },
  });
}

/**
 * Take an actor out of the world, for good (retraction-leaves spec §5.2),
 * along with every token it has on the board.
 *
 * ONE COMMAND, A WHOLE BATCH. The server answers this with an ordered batch —
 * a TokenRemoved per token of the actor, in token-id order, then the
 * ActorRemoved — appended or rejected as one (internal/gateway's
 * handleRemoveActor). It is not a convenience: both folds refuse a token whose
 * actor is unknown, so an ActorRemoved on its own would leave a world whose own
 * INTRODUCTIONS no longer fold — the server would synthesize a tokenPlaced
 * naming an actor no path can introduce, and this module's fold would throw on
 * it for the rest of the session.
 *
 * NOT revokeActorControl. That hands a character back and is reversible; this
 * removes it from the world for everyone, and nothing un-removes it. DM/agent
 * only (see internal/gateway/authz.go's commandRoles "remove_actor" row).
 */
export function removeActor(actorId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "removeActor", value: { actorId } },
  });
}

export function loadAdventure(adventureId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "loadAdventure", value: { adventureId } },
  });
}

export function deleteNote(key: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "deleteNote", value: { key } },
  });
}

export function removeCondition(actorId: string, conditionId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "removeCondition", value: { actorId, conditionId } },
  });
}

/** Add a reference to an entry, in a place and a state there, to an actor's sheet (SPEC-028). */
export function addReference(
  actorId: string, referenceId: string, entryId: string, place: string, state: string,
  resources: Record<string, { current: number; max: number }> = {}, tally?: number,
): ClientCommand {
  const reference = { entryId, place, state, ...(tally === undefined ? {} : { tally }) };
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "addReference", value: { actorId, referenceId, reference, resources } },
  });
}

/** Set a reference's place, state and tally whole, keeping its entry (SPEC-028). Leave the tally out only where it keeps none. */
export function changeReference(actorId: string, referenceId: string, place: string, state: string, tally?: number): ClientCommand {
  const value = { actorId, referenceId, place, state, ...(tally === undefined ? {} : { tally }) };
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "changeReference", value },
  });
}

/** Take a reference off an actor's sheet (SPEC-028). */
export function removeReference(actorId: string, referenceId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "removeReference", value: { actorId, referenceId } },
  });
}

/** Add a team, with its stance toward each team the campaign holds (SPEC-030). */
export function addTeam(teamId: string, name: string, stances: { teamId: string; stance: Stance }[]): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "addTeam", value: { teamId, name, stances } },
  });
}

/** Set the stance two teams have (SPEC-030). */
export function setStance(teamA: string, teamB: string, stance: Stance): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "setStance", value: { teamA, teamB, stance } },
  });
}

/** Put an actor on a team (SPEC-030). */
export function setActorTeam(actorId: string, teamId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "setActorTeam", value: { actorId, teamId } },
  });
}

/**
 * parseActorJSON turns a DM's pasted actor into an addActor command.
 *
 * Returns an Error rather than throwing: the DM is typing into a box, and a
 * thrown exception blanks the console while a returned error can be shown
 * beside what they are editing.
 *
 * Validation is deliberately STRICT — fromJson rejects unknown fields — for
 * the same reason the server's decoder is. Silently dropping a misspelled key
 * would let a DM believe they set something they did not, and they would only
 * discover it mid-session when the actor behaved wrongly.
 */
export function parseActorJSON(raw: string): ClientCommand | Error {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch (e) {
    return new Error(`not valid JSON: ${e instanceof Error ? e.message : String(e)}`);
  }
  try {
    const actor = fromJson(ActorSchema, parsed as never);
    // The server requires an id and rejects the actor without one. Saying so
    // here names the field; the server's rejection would not.
    if (actor.actorId === "") {
      return new Error('actor is missing "actorId", which the server requires');
    }
    // A CONTROLLER IS ANSWERED FIRST, in the server's own order (gateway
    // validateAddActor), and matching it is the whole point of checking here at
    // all. "Creation does not confer control" is a misunderstanding of the
    // model rather than a forgotten field: a DM told to add a kind first would
    // add one and paste the same forbidden shape again. Answering in the other
    // order costs exactly the round trip this check exists to save.
    if (actor.controllerId !== "" || actor.controllerIds.length > 0) {
      return new Error(
        'actor declares a controller, which creating it may not do: control is conferred ' +
          "by grant_actor_control, which also says what the actor is. Paste the actor with " +
          "no controller, then grant it",
      );
    }
    // And it requires the actor to say WHAT IT IS (visibility spec §5.1,
    // actor-kind Task 7). An omitted enum arrives here as UNSPECIFIED, which
    // is indistinguishable from a DM who typed the word — which is precisely
    // why the server refuses both. The two values are named because this
    // message is the only place the DM finds out what to type.
    if (actor.kind === ActorKind.UNSPECIFIED) {
      return new Error(
        'actor is missing "kind", which the server requires: ' +
          '"ACTOR_KIND_PARTY_MEMBER" for a character the party knows about, ' +
          '"ACTOR_KIND_NON_PARTY" for a creature they must discover',
      );
    }
    const valueless = valuelessCurrent(parsed);
    if (valueless !== null) {
      return new Error(
        `actor "${actor.actorId}": resources.${valueless}.current must be a number, 0 included; ` +
          "a resource gives its current",
      );
    }
    return create(ClientCommandSchema, {
      requestId: requestId(),
      command: { case: "addActor", value: { actor } },
    });
  } catch (e) {
    return new Error(`not a valid actor: ${e instanceof Error ? e.message : String(e)}`);
  }
}

// Read the paste as written, never fromJson's actor: fromJson reads a current
// written null or left out as 0, which is a value (VTT-672).
function valuelessCurrent(parsed: unknown): string | null {
  const resources = (parsed as { resources?: unknown }).resources;
  if (typeof resources !== "object" || resources === null) return null;
  const pools = resources as Record<string, unknown>;
  for (const key of Object.keys(pools).sort()) {
    const current = (pools[key] as { current?: unknown }).current;
    if (current === undefined || current === null) return key;
  }
  return null;
}

/**
 * addActor from an already-built actor object (the form path).
 *
 * IT TAKES NO CONTROLLER, and that is the rule rather than an omission
 * (visibility spec §5.1, Patrik's ruling 2026-08-24). Creating an actor makes
 * a character; a grant gives it a controller AND a standing, together, always.
 * This builder used to take an optional `controllerId`, and a DM who typed one
 * into the console created a PARTY MEMBER — no kind stated, no refusal
 * anywhere on the path, the whole cloned Actor on every player's roster.
 *
 * The server refuses a controller here now, so restoring the parameter would
 * produce a bounced command rather than a leak; it is gone anyway, because a
 * builder that can express a refused shape is a trap for its next caller.
 *
 * IT TAKES A KIND, and the same reasoning runs the other way. `kind` is a
 * REQUIRED PARAMETER, exactly as grantActorControl's is: the server refuses an
 * add_actor that states none (gateway validateAddActor), so making it optional
 * here would move the omission from the wire into this file, where nothing
 * checks it — the caller would get a bounced command instead of a type error.
 * Every caller must ASK, which is what dm.ts's kind selector is.
 */
export function addActor(actorId: string, name: string, kind: ActorKind, teamId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "addActor", value: { actor: { actorId, name, kind, teamId } } },
  });
}

/**
 * Hand control of an actor to a participant (spec §5.3, dm/agent only), SAYING
 * what that actor is (visibility spec §5.1).
 *
 * Additive: the server ADDS to controller_ids rather than replacing, so
 * granting does not take the character away from whoever already holds it.
 * That is what makes a character shareable, and it is why there is no
 * "transfer" builder — a transfer is a grant and a revoke, two decisions.
 *
 * `kind` is a REQUIRED PARAMETER, not an optional one with a default, and
 * that is the whole point: the server refuses a grant that states no kind,
 * because an omitted value cannot be told from a deliberate one. Making it
 * optional here would move the omission from the wire into this file, where
 * nothing checks it — the caller would get a bounced command instead of a
 * type error. Every caller must ASK, which is what dm.ts's kind selector is.
 */
export function grantActorControl(
  actorId: string,
  participantId: string,
  kind: ActorKind,
): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "grantActorControl", value: { actorId, participantId, kind } },
  });
}

/** Take one participant's control of an actor away (spec §5.3). */
export function revokeActorControl(actorId: string, participantId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "revokeActorControl", value: { actorId, participantId } },
  });
}

/**
 * Open or close the table's shared join link (joining-a-table spec §2).
 *
 * The boolean is this function's ARGUMENT, never the wire's. protojson omits
 * zero values, so a `bool open` field would carry CLOSED as an absent field
 * and make "shut the door" indistinguishable from a client that forgot to say
 * — which is why the contract carries an enum the server refuses to guess at.
 */
export function setJoinDoor(open: boolean): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: {
      case: "setJoinDoor",
      value: { door: open ? JoinDoor.OPEN : JoinDoor.CLOSED },
    },
  });
}

/**
 * OpenDoor and CloseDoor work a door in a wall, never the join door that
 * setJoinDoor and the console's "Open the door" buttons work. They carry a
 * scene, a square and the opener, empty for none (VTT-876, VTT-883).
 */
export function openDoor(sceneId: string, at: Point, actorId = ""): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "openDoor", value: { sceneId, at, actorId } },
  });
}

export function closeDoor(sceneId: string, at: Point, actorId = ""): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "closeDoor", value: { sceneId, at, actorId } },
  });
}

/**
 * LoadMap brings one standalone map into the campaign as a whole ordered
 * batch — a SceneCreated plus one TokenPlaced per declared placement — and is
 * rejected atomically if a placement names an actor that does not exist yet.
 * So a refusal means nothing loaded, and the caller may say so plainly.
 */
export function loadMap(mapId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "loadMap", value: { mapId } },
  });
}

/**
 * Name the character log this connection is to be sent, from its first entry;
 * it appends nothing (SPEC-007, SPEC-015). Never turn an empty id into "no
 * command": "" is how a spectator watches nobody, and protojson omits it, so
 * the set_viewpoint arm's presence is the whole of its meaning.
 */
export function setViewpoint(actorId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "setViewpoint", value: { actorId } },
  });
}

/** Replace the join link's secret, locking out a link that has leaked. */
export function rotateJoinLink(): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "rotateJoinLink", value: {} },
  });
}

/** Make a player a spectator: the server revokes every actor they control (VTT-896). */
export function promoteParticipant(participantId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "promoteParticipant", value: { participantId, role: "spectator" } },
  });
}

/** Remove a participant from the table for good (SPEC-009). */
export function removeParticipant(participantId: string): ClientCommand {
  return create(ClientCommandSchema, {
    requestId: requestId(),
    command: { case: "removeParticipant", value: { participantId } },
  });
}

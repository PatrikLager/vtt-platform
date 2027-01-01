// Command toolgen derives MCP tool definitions from the contract's protobuf
// descriptors. proto3 `optional` fields (synthetic oneofs) are omitted from
// each tool's `required` list — this is the contract's optionality annotation
// (ADR-007). Output is committed at contract/gen/tools/tools.json and covered
// by the drift gate.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
)

// fieldOverride is manifest-level authoring guidance for one proto message
// type's generated JSON Schema, applied wherever that message type is
// reached during schemaFor's recursion (keyed by message full name, not by
// nesting path — see toolSpec.overrides and schemaForWithOverrides).
// requiredOverride, when non-nil, REPLACES the derived `required` list
// (proto3's own optionality annotation — ADR-007's synthetic-oneof rule —
// otherwise decides it) entirely; fieldDocs adds a per-property JSON
// Schema "description" for fields named in it. Both exist for exactly the
// case proto3 itself cannot express: a field that is technically
// non-optional on the wire but almost always meant to be omitted by an LLM
// caller, who will otherwise fabricate a value rather than send nothing —
// the add_actor fix (final review Fix 2) is the first user.
type fieldOverride struct {
	requiredOverride []string
	fieldDocs        map[string]string
}

// resourceOverride documents a vtt.v1.Resource wherever a tool takes one: its max
// may be left out for none, so only current is required.
var resourceOverride = fieldOverride{
	requiredOverride: []string{"current"},
	fieldDocs: map[string]string{
		"current": "REQUIRED; the resource's present value, 0 included.",
		"max":     "Optional; the resource's maximum. Left out or 0, it has none.",
		"min":     "Optional; the value the resource stops at going down, below 0 for one that may fall below 0. Left out, it is 0.",
	},
}

// referenceOverride documents a vtt.v1.Reference wherever a tool takes one: a
// place may name no state, so only the entry and the place are required.
var referenceOverride = fieldOverride{
	requiredOverride: []string{"entryId", "place"},
	fieldDocs: map[string]string{
		"entryId": "REQUIRED; the id of the catalogue entry the reference names (get_ruleset's catalogue). With no ruleset served it is not read.",
		"place":   "REQUIRED; the key of the place on the sheet that holds the entry (get_ruleset's places). With no ruleset served it is not read.",
		"state":   "Optional; the reference's state in its place, one of the states that place names (get_ruleset's places). Leave it out where the place names none.",
		"tally":   "The item's own number, 0 included, such as what a thing that runs out has left. REQUIRED when the entry's form keeps a tally (get_ruleset's forms), and refused when it does not, below 0, and on a reference to an ability: leave it out there. With no ruleset served it is not judged.",
	},
}

type toolSpec struct {
	message     string
	name        string
	description string
	descriptor  protoreflect.MessageDescriptor
	// overrides maps a proto message full name (e.g. "vtt.v1.Actor") to
	// authoring guidance for that message's generated schema — nil for
	// every tool that needs none. See fieldOverride's doc comment.
	overrides map[protoreflect.FullName]fieldOverride
}

var manifest = []toolSpec{
	{
		message:     "vtt.v1.MoveTokenRequest",
		name:        "move_token",
		description: "Move a token to a new grid position on its scene.",
		descriptor:  (&vttv1.MoveTokenRequest{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.MoveTokenRequest": {
				fieldDocs: map[string]string{
					"reason": "Optional; why the token moved, recorded with the move in the log. Only the DM and the agent read it: no player or spectator is sent it. At most 256 bytes of UTF-8; a longer reason refuses the whole move.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.AddActor",
		name:        "add_actor",
		description: "Add an actor to the campaign.",
		descriptor:  (&vttv1.AddActor{}).ProtoReflect().Descriptor(),
		// Override the required list: none of Actor's fields is proto3
		// `optional`, and a caller made to supply all of them fabricates the
		// ones it cannot know. Keep actorId, kind and teamId required: the
		// server refuses the command without each (validateAddActor).
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.Actor": {
				requiredOverride: []string{"actorId", "kind", "teamId"},
				fieldDocs: map[string]string{
					"teamId":        "REQUIRED. The id of the team this actor is on, one the campaign holds (get_state's Teams; add_team adds one). There is no default: an actor naming no team, or one the campaign does not hold, refuses the whole command. Only set_actor_team changes it afterwards.",
					"actorId":       "The new actor's id. Never reuse the id of an actor this campaign has had, even one since removed: a character log is named by its actor's id, so an actor added under a used id continues the earlier actor's log, if it had one, once it is a party member. At most 128 bytes of UTF-8; a longer id refuses the whole command.",
					"name":          "Optional display label for the actor. At most 256 bytes of UTF-8; a longer name refuses the whole command.",
					"controllerId":  "DO NOT SET. This command creates an actor; it does not hand it to anyone, and a request that sets this field is REFUSED whatever else it contains. Control is conferred by grant_actor_control, which also says whether the actor is a party member or a monster. Add the actor first, then grant it — two calls, always.",
					"controllerIds": "DO NOT SET. Refused, exactly as controllerId is, and for the same reason: control is conferred by grant_actor_control after creation, never here.",
					"kind":          "REQUIRED. What this actor IS, which decides whether the whole party is told it exists. Set ACTOR_KIND_PARTY_MEMBER for a player's character, ACTOR_KIND_NON_PARTY for every monster, NPC and creature the party must DISCOVER by seeing it. There is no default and omitting it is REFUSED, because an unstated kind cannot be told from a deliberate one — if you are inventing a creature you already know which it is, so say so. Kind is not about who controls the actor: a character whose player is away is still a party member, and a monster you run yourself is still a monster. grant_actor_control states it again every time it grants control, and a creature a player is to run for a while is made a party member there, whatever it was added as.",
					"moduleId":      "Optional; omit unless a rule module instructs otherwise — moduleData is opaque. At most 128 bytes of UTF-8; a longer one refuses the whole command.",
					"attributes":    "The actor's numbers, each under a key the served ruleset declares as a number property stating no per (get_ruleset lists them); a sheet holds only the properties this actor has. With a ruleset served, a key it does not declare, one it declares as a resource, or one it declares as a number written per value of a category (perValue holds those), refuses the whole command, and so does a key a catalogue form lists (get_ruleset's forms), whose value is its entries' and never a sheet's. A derived property's value is computed and is never set on a sheet: with a ruleset served, a key it declares as derived refuses the whole command (get_derived_values reads an actor's). At most 128 bytes of UTF-8 per name, and no empty name; either refuses the whole command.",
					"categories":    "Optional. The actor's categories, each under a key the served ruleset declares as a category property and holding the key of one of the values that property lists (get_ruleset lists both); a sheet holds only the properties this actor has. With a ruleset served, a key it does not declare, one it declares as another type, a word that is none of the property's values, or a key a catalogue form lists (get_ruleset's forms), whose value is its entries' and never a sheet's, refuses the whole command. At most 128 bytes of UTF-8 per key and per value, and neither empty; either refuses the whole command.",
					"perValue":      "Optional. The actor's numbers written per value of a category, each under a key the served ruleset declares as a number property stating that category with per (get_ruleset lists them), and holding one number for every value of the category; a sheet holds only the properties this actor has, and holds such a property here and never as one number under attributes. With a ruleset served, a key it does not declare, one that states no per, a word that is no value of the category, a value of the category left without a number, or a key a catalogue form lists (get_ruleset's forms), refuses the whole command. At most 128 bytes of UTF-8 per key and per value's key, and neither empty; either refuses the whole command.",
					"resources":     "The actor's resources, each under a key the served ruleset declares as a resource property (get_ruleset lists them), each giving its current, 0 included, its max if it has one and its min if it may fall below 0 or stops above it; a sheet holds only the properties this actor has. A resource whose current is null or left out refuses the whole command, and with a ruleset served so does a key it does not declare, or one it declares as a number; with a ruleset served, so does a resource some ability of the ruleset spends while no ability the actor holds by reference spends it. A derived property's value is computed and is never set on a sheet: with a ruleset served, a key it declares as derived refuses the whole command (get_derived_values reads an actor's). At most 128 bytes of UTF-8 per name, and no empty name; either refuses the whole command.",
					"moduleData":    "Optional; omit unless a rule module instructs otherwise — moduleData is opaque.",
					"references":    "Optional. The sheet's references to catalogue entries and abilities, each under a reference id you give it, which is the sheet's own: two sheets may use one id. Each names its entry by the entry's id in the served ruleset's catalogue, the place on the sheet that holds it, and its state there (get_ruleset lists the catalogue and the places). A sheet holds an ability as a reference in a place that holds abilities (get_ruleset's places), naming the ability by its id in the served ruleset as its entryId. use_ability refuses an actor any ability its sheet holds by no reference, so an actor holding none can use none until one is added; add_reference and remove_reference change them in play. With a ruleset served, a reference refuses the whole command when it names an entry the catalogue does not hold, a place the ruleset does not declare, or an entry of a form its place does not hold, or, in a place that holds abilities, an ability the ruleset does not hold; when it gives no state in a place that names its states, a state its place does not name, or any state in a place that names none; when it gives no tally for an entry whose form keeps one, a tally for an entry whose form keeps none or for an ability, or a tally below 0; or when it names an entry another reference names in the same place, unless that place holds copies. With a ruleset served, an actor holding by reference a limited ability without the resource it spends refuses the whole command: give the actor that resource too. A reference whose id is empty refuses the whole command, with a ruleset served or none.",
				},
			},
			"vtt.v1.Resource":  resourceOverride,
			"vtt.v1.Reference": referenceOverride,
			"vtt.v1.PerValue": {
				fieldDocs: map[string]string{
					"numbers": "REQUIRED; one number under the key of each value the property's category lists (get_ruleset lists them).",
				},
			},
		},
	},
	{
		message:     "vtt.v1.PlaceToken",
		name:        "place_token",
		description: "Place an actor's token on a scene's grid.",
		descriptor:  (&vttv1.PlaceToken{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			// The fabrication trap again: none of the four texts is proto3
			// `optional`, so the derived list would require them all, and a
			// placement that needs none would be told to invent four.
			"vtt.v1.PlaceToken": {
				requiredOverride: []string{"tokenId", "sceneId", "actorId", "position"},
				fieldDocs: map[string]string{
					"tokenId": "The new token's id, unique in the campaign. At most 128 bytes of UTF-8; a longer id refuses the command.",
					"name":    "Optional; what every participant whose watched character sees this token is told it is, such as \"a sleeping creature\". Never the creature's true name unless the characters know it.",
					"notes":   "Optional; what they are told of it beside its name.",
					"gmName":  "Optional; the DM's and the agent's alone: no player or spectator is ever sent it.",
					"gmNotes": "Optional; the DM's and the agent's alone: no player or spectator is ever sent it.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.DescribeToken",
		name:        "describe_token",
		description: "Rewrite a placed token's name, notes, GM name and GM notes, all four at once: a field sent empty is cleared, so send the present value of any you keep. Players and spectators whose character sees the token are sent its new name and notes; the GM name and GM notes reach only the DM and the agent. DM/agent only.",
		descriptor:  (&vttv1.DescribeToken{}).ProtoReflect().Descriptor(),
		// No requiredOverride: every field is required, since an omitted text
		// and an emptied one are the same bytes on the wire and both clear it.
	},
	{
		message:     "vtt.v1.RemoveToken",
		name:        "remove_token",
		description: "Take a token off the board, for good. This is NOT hiding it — the piece is no longer part of the world going forward, for everyone at the table. It does not erase that the token was ever there; the log keeps whatever place_token/move_token history it had before this. DM/agent only.",
		descriptor:  (&vttv1.RemoveToken{}).ProtoReflect().Descriptor(),
		// requiredOverride check (the fabrication-trap lesson — see
		// add_actor/add_narration above): RemoveToken has exactly one field,
		// token_id, and it is genuinely required — there is no way to remove
		// "a" token without naming which one. No override needed.
	},
	{
		message:     "vtt.v1.RemoveActor",
		name:        "remove_actor",
		description: "Take an actor out of the world, for good, along with every token it has on the board. This is NOT hiding it and NOT revoking control — the actor is no longer part of the world going forward, for everyone at the table, and there is no un-remove. It does not erase that the actor ever existed; the log keeps its add_actor and everything that happened to it. This ONE call also removes each of the actor's tokens, so do not call remove_token first. DM/agent only.",
		descriptor:  (&vttv1.RemoveActor{}).ProtoReflect().Descriptor(),
		// No requiredOverride, for the same reason RemoveToken above needs
		// none: RemoveActor has exactly one field, actor_id, and it is
		// genuinely required — there is no way to remove "an" actor without
		// naming which one.
	},
	{
		message:     "vtt.v1.StartSession",
		name:        "start_session",
		description: "Start a new play session.",
		descriptor:  (&vttv1.StartSession{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.StartSession": {
				fieldDocs: map[string]string{
					"name": "The session's title, shown to everyone at the table. At most 256 bytes of UTF-8; a longer name refuses the command.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.EndSession",
		name:        "end_session",
		description: "End the current play session.",
		descriptor:  (&vttv1.EndSession{}).ProtoReflect().Descriptor(),
	},
	{
		message:     "vtt.v1.UseAbility",
		name:        "use_ability",
		description: "Use an ability the acting actor's sheet holds by reference, in a place that holds abilities (get_ruleset answers which places do), against explicit targets. A use of an ability the sheet does not hold by reference is refused, whatever your role. A use of an ability that draws an item names, as referenceId, the reference on the sheet it goes through, whose entry is that item. Refused, appending nothing: naming no reference, a reference the sheet does not hold, one in another place than the ability draws from, or one whose entry is of another form than it draws, and a reference named for an ability that draws none. Under a ruleset that sorts aim by team (get_ruleset answers `aimByTeam` true), a DM's or an agent's use is also refused, appending nothing, at a target whose relation to the acting actor is not in the ability's `aimAt`: `own_team` for the acting actor itself and for an actor on its team, and `allied`, `neutral` or `enemy` for an actor on another team, as the two teams stand (get_state answers each actor's team and each two teams' stance). An actor on no team has no relation to any other actor, so a use between the two is refused until set_actor_team puts it on one. That is how a DM's or an agent's use is judged, and its refusal says how the two stand. A player's use is judged only by whether the target is on the acting actor's own team: it is refused at the own team when `aimAt` lacks `own_team`, and outside it when `aimAt` holds `own_team` alone. That refusal names no target and no team, and an accepted use says nothing of how the two teams stand. An ability may stop at a question. The use is then answered ok and nothing on the board or a sheet has changed yet, its cost included: the question stands in get_state's Waiting, and until it is closed every command that changes the board or a sheet is refused. reply_to_question carries the use on, to a further question or to its outcome, and break_off_use ends it.",
		descriptor:  (&vttv1.UseAbility{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.UseAbility": {
				requiredOverride: []string{"actorId", "abilityId", "targetIds"},
				fieldDocs: map[string]string{
					"referenceId": "Optional. Only for an ability that draws an item: the id of the reference on the acting actor's sheet whose entry is that item, in the place the ability draws from and of the form it draws. Leave it out for an ability that draws none. Refused, appending nothing: an ability that draws an item used naming no reference, through a reference the sheet does not hold, one in another place, or one whose entry is of another form, and an ability that draws none used through a reference.",
					"targetIds":   "The ACTOR ids of the creatures the ability is aimed at, never a token's id: a token is only where an actor stands on a scene, and an id that names no actor is refused. Each target must have a token in the caster's scene within the ability's range, which for an ability whose range is its item's is the value that item holds. A player's every target must be an actor the character judging their moves sees; any other is refused exactly as an id that names no actor is.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.ReplyToQuestion",
		name:        "reply_to_question",
		description: "Reply to the open question of an ability that waits (get_state's Waiting). You may reply for any character asked, and to a question asked of the DM, which asks no actor; a player replies only for a character they control. The use then goes on to a further question, which stands in Waiting, or to its outcome, appended in one batch. Refused, appending nothing and leaving the question open: a use or an ordinal that is not the open one, a reply of another kind than the question asks for, a choice it does not offer or one named twice, choices that cost more than the budget, a number outside its range, a target it does not allow, text that is blank or longer than 8192 bytes of UTF-8, a reply after which a step of the ability refuses the use, and any reply when what was recorded no longer fits the steps or when the served ruleset is not the one the use began under.",
		descriptor:  (&vttv1.ReplyToQuestion{}).ProtoReflect().Descriptor(),
		// Only the one field the question's kind asks for may be given, and the
		// server writes name and chosenNames.
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.ReplyToQuestion": {
				requiredOverride: []string{"useId", "given"},
				fieldDocs: map[string]string{
					"useId": "The id of the use that waits (get_state's Waiting, use_id).",
					"given": "The reply: the question's ordinal, and the one field its kind asks for.",
				},
			},
			"vtt.v1.Given": {
				requiredOverride: []string{"ordinal"},
				fieldDocs: map[string]string{
					"ordinal":     "REQUIRED. The ordinal of the question replied to, as Waiting holds it.",
					"option":      "For a question of one choice or a ruling: the label of the option chosen.",
					"options":     "For a question of several choices: the label of each option chosen. None chosen is a reply too.",
					"number":      "For a question of a number: the number, within the question's range.",
					"targetId":    "For a question of a target: the ACTOR id of the target chosen, one the question offers.",
					"text":        "For a question of text: what is written, at most 8192 bytes of UTF-8.",
					"referenceId": "For a question of an item: the reference id of the item chosen, one the question offers.",
					"name":        "Leave it out: the server writes it.",
					"chosenNames": "Leave it out: the server writes it.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.BreakOffUse",
		name:        "break_off_use",
		description: "End an ability that waits for a reply (get_state's Waiting). No effect of it is written, its cost included; the log keeps the dice it had rolled. Refused when no ability waits, or when the one that waits is another. DM/agent only.",
		descriptor:  (&vttv1.BreakOffUse{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.BreakOffUse": {
				fieldDocs: map[string]string{
					"useId": "The id of the use that waits (get_state's Waiting, use_id).",
				},
			},
		},
	},
	{
		message:     "vtt.v1.RemoveCondition",
		name:        "remove_condition",
		description: "Remove a named condition from an actor (DM-ended durations).",
		descriptor:  (&vttv1.RemoveCondition{}).ProtoReflect().Descriptor(),
	},
	{
		message:     "vtt.v1.AddReference",
		name:        "add_reference",
		description: "Add one reference to an actor's sheet, under a reference id you give it, which is the sheet's own: a catalogue entry, by its id in the served ruleset's catalogue, in a place on the sheet and in a state there, or an ability, by its id in the served ruleset, in a place that holds abilities (get_ruleset lists the catalogue, the abilities and the places). An ability that spends a resource the sheet does not hold is added with that resource's value under resources, its current required, 0 included, and its max and min optional: the sheet then holds that resource too, and, with a ruleset served, remove_reference takes it with the ability when no other ability the sheet holds by reference spends it. Only the sheet's references change, and a resource added with an ability: nothing else about the actor changes. Refused, appending nothing: an actor the campaign does not hold, a reference id the sheet holds already, an empty reference id and a reference left out; with a ruleset served, an entry the catalogue does not hold, a place the ruleset does not declare, an entry of a form its place does not hold, in a place that holds abilities, an ability the ruleset does not hold, no state in a place that names its states, a state its place does not name, any state in a place that names none, no tally for an entry whose form keeps one, a tally for an entry whose form keeps none or for an ability, a tally below 0, an entry another of the sheet's references names in the same place, unless that place holds copies, a resource under resources the referenced ability does not spend, any for an entry or for an ability that spends none, a resource the sheet already holds, and an ability added without the value of a resource it spends that the sheet does not hold; with no ruleset served, any resources, and nothing else: the entry, the place, the state and the tally are not read. With a ruleset served, each player who controls the actor while it is a party member is told when an ability is added or removed. No player is sent a message of a change to a reference to a catalogue entry: whoever is sent the sheet sees the change there. DM/agent only.",
		descriptor:  (&vttv1.AddReference{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.AddReference": {
				requiredOverride: []string{"actorId", "referenceId", "reference"},
				fieldDocs: map[string]string{
					"actorId":     "The id of the actor whose sheet changes.",
					"referenceId": "The new reference's id, the sheet's own: two sheets may use one id. An empty id refuses the command.",
					"resources":   "Optional. Only for a reference to an ability that spends a resource the sheet does not hold, and then required: that resource, under its name, with its current, 0 included, its max if it has one and its min if it may fall below 0 or stops above it. Any other resource refuses the whole command, and so does any with no ruleset served, and a current null or left out.",
				},
			},
			"vtt.v1.Reference": referenceOverride,
			"vtt.v1.Resource":  resourceOverride,
		},
	},
	{
		message:     "vtt.v1.ChangeReference",
		name:        "change_reference",
		description: "Move a reference on an actor's sheet to a place, or set its state in the place it is in: send the place, the state and the item's own number whole, the place and the number even when they stay, and the state the reference takes there, left out where that place names none. The reference keeps its entry: to make it name another entry, remove it and add one. Only that reference's place, state and number change: nothing else about the actor does, and with a ruleset served a change cannot add or remove an ability, since a reference to an ability stays in a place that holds abilities and one to an entry stays out of one. Refused, appending nothing: an actor the campaign does not hold, and a reference id the sheet does not hold; with a ruleset served, a place the ruleset does not declare, a place that does not hold the entry's form, no state in a place that names its states, a state its place does not name, any state in a place that names none, no tally for an entry whose form keeps one, a tally for an entry whose form keeps none or for an ability, a tally below 0, and a place that holds an entry once and holds the reference's entry already under another reference id; with no ruleset served, nothing else: the place, the state and the tally are not read. No player is sent a message of a change to a reference to a catalogue entry, nor of any other change this tool makes: whoever is sent the sheet sees the change there. DM/agent only.",
		descriptor:  (&vttv1.ChangeReference{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.ChangeReference": {
				requiredOverride: []string{"actorId", "referenceId", "place"},
				fieldDocs: map[string]string{
					"actorId":     "The id of the actor whose sheet changes.",
					"referenceId": "The id of the reference on the sheet that changes.",
					"place":       "REQUIRED; the key of the place that holds the reference afterwards, the one it is in now included (get_ruleset's places). With no ruleset served it is not read.",
					"state":       "Optional; the reference's state in that place, one of the states it names (get_ruleset's places). Leave it out where the place names none: a state left out is none.",
					"tally":       "The item's own number afterwards, 0 included. A change is sent whole: send the number an item has even when it stays, since a number left out is none. REQUIRED when the entry's form keeps a tally (get_ruleset's forms), and refused when it does not, below 0, and on a reference to an ability: leave it out there. With no ruleset served it is not judged.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.AddTeam",
		name:        "add_team",
		description: "Add a team to the campaign. Every actor is on one team, and each two teams stand to each other as enemies, as neutral or as allied; nothing is assumed, so this names the new team's stance toward every team the campaign already holds, and the first team of a campaign names none. A team is never removed or renamed. Refused, appending nothing: an id the campaign holds, an empty id or name, an id over 128 bytes or a name over 256, a stance toward a team the campaign does not hold, one team named twice, a stance left out, and a team the campaign holds left without a stance. No player or spectator is told that a team was added or how two teams stand. DM/agent only.",
		descriptor:  (&vttv1.AddTeam{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.AddTeam": {
				requiredOverride: []string{"teamId", "name"},
				fieldDocs: map[string]string{
					"teamId":  "The new team's id, at most 128 bytes.",
					"name":    "The team's name, at most 256 bytes.",
					"stances": "One entry for every team the campaign holds (get_state's Teams), and none for any other: the team's id and the stance toward it. Leave it out for the campaign's first team.",
				},
			},
			"vtt.v1.TeamStance": {
				requiredOverride: []string{"teamId", "stance"},
				fieldDocs: map[string]string{
					"teamId": "The id of a team the campaign holds.",
					"stance": "REQUIRED. How the two teams stand to each other; the same read from either.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.SetStance",
		name:        "set_stance",
		description: "Set how two teams stand to each other: enemies, neutral or allied. One stance holds for the pair, whichever team is named first. Refused, appending nothing: a team the campaign does not hold, one team named twice, a stance left out, and the stance the two already have. No player or spectator is sent a stance. DM/agent only.",
		descriptor:  (&vttv1.SetStance{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.SetStance": {
				requiredOverride: []string{"teamA", "teamB", "stance"},
				fieldDocs: map[string]string{
					"teamA":  "The id of one team of the pair.",
					"teamB":  "The id of the other team of the pair.",
					"stance": "REQUIRED. The stance the two teams have afterwards.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.SetActorTeam",
		name:        "set_actor_team",
		description: "Move an actor to another team the campaign holds, when the story changes whose side it is on. Only the actor's team changes. Refused, appending nothing: an actor the campaign does not hold, a team the campaign does not hold, and the team the actor is already on. A player is told of the change only as an actor joining or leaving their own character's team, and only when their character sees that actor; when the actor is their own character they are told its new team, and of each actor in sight whether it is on that team. DM/agent only.",
		descriptor:  (&vttv1.SetActorTeam{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.SetActorTeam": {
				requiredOverride: []string{"actorId", "teamId"},
				fieldDocs: map[string]string{
					"actorId": "The id of the actor that changes team.",
					"teamId":  "The id of the team the actor is on afterwards (get_state's Teams).",
				},
			},
		},
	},
	{
		message:     "vtt.v1.RemoveReference",
		name:        "remove_reference",
		description: "Take one reference off an actor's sheet. With a ruleset served, a reference to an ability takes with it the resource that ability spends, when the sheet holds it and no ability the sheet still holds by reference spends it; no other resource leaves, and with no ruleset served none does. add_reference adds the ability again with that resource's value under resources, once the resource has left. Only the sheet's references change, and a resource leaving with an ability: nothing else about the actor changes. Refused, appending nothing, with a ruleset served or none: an actor the campaign does not hold, and a reference id the sheet does not hold; nothing else is read for a refusal. With a ruleset served, each player who controls the actor while it is a party member is told when an ability is added or removed. No player is sent a message of a change to a reference to a catalogue entry: whoever is sent the sheet sees the change there. DM/agent only.",
		descriptor:  (&vttv1.RemoveReference{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.RemoveReference": {
				fieldDocs: map[string]string{
					"actorId":     "The id of the actor whose sheet changes.",
					"referenceId": "The id of the reference the sheet loses.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.AddNarration",
		name:        "add_narration",
		description: "Add a story entry to the table's shared narrative — narration, in-character speech, or out-of-character table talk; optionally anchored to the event sequences it narrates. The DM and the agent voice anyone with `as`; a player speaks as a party member they control by `actorId`; `outOfCharacter` speaks as yourself, under the name the server writes.",
		descriptor:  (&vttv1.AddNarration{}).ProtoReflect().Descriptor(),
		// The fabrication trap (same shape as add_actor's fix above): none
		// of AddNarration's fields are proto3 `optional`, so the derived
		// required list would force every field but text, though each is
		// optional for some seat — an LLM caller then fabricates a speaker
		// label, an actor id or an anchor pair rather than sending
		// nothing. A fabricated backward anchor pair passes ALL
		// engine validation (internal/engine/apply.go) and persists
		// forever in the append-only log. Only text is genuinely required
		// to narrate at all. Unlike add_actor's override (keyed on the
		// nested "vtt.v1.Actor" message reached via AddActor.actor),
		// AddNarration's fields are direct fields on AddNarration itself,
		// so this override is keyed on "vtt.v1.AddNarration".
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.AddNarration": {
				requiredOverride: []string{"text"},
				fieldDocs: map[string]string{
					"as":             "Optional speaker label, the DM's and the agent's — set to voice an NPC or a PC in character; omit for plain narration. The server writes a player's speaker, and an out-of-character line's, itself.",
					"actorId":        "A player's line in character: the id of a named party member they control, whose name the server writes as the speaker. Refused from the DM and the agent, and beside outOfCharacter.",
					"outOfCharacter": "Optional; set for table talk out of character. The server writes your own display name as the speaker; set no actorId with it.",
					"anchorFromSeq":  "Optional; omit (0) if this narration is unanchored. Set together with anchorToSeq as a backward-pointing range (both > 0, anchorFromSeq <= anchorToSeq, anchorToSeq before this narration's own sequence) — never set one without the other.",
					"anchorToSeq":    "Optional; omit (0) if this narration is unanchored. Set together with anchorFromSeq as a backward-pointing range (both > 0, anchorFromSeq <= anchorToSeq, anchorToSeq before this narration's own sequence) — never set one without the other.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.AddWhisper",
		name:        "add_whisper",
		description: "Whisper to one or more party members, or, as a player, to the DM. A whisper is written into the world log and into the log of each party member it names and no other, so only the DM and whoever watches through those characters read it. The DM and the agent name the party members in `toActorIds`; to whisper to a player, name every party member they control. A player whispers to the DM from a party member they control, named by `fromActorId`. Answer a party member's whisper to the DM with add_whisper, never add_narration, which every character hears.",
		descriptor:  (&vttv1.AddWhisper{}).ProtoReflect().Descriptor(),
		// Keep fromActorId out of required: the derived list would force it
		// on the DM, whose whisper is refused with one (VTT-587).
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.AddWhisper": {
				requiredOverride: []string{"text", "toActorIds"},
				fieldDocs: map[string]string{
					"text":        "What is whispered, 1 to 8192 bytes.",
					"toActorIds":  "The DM's and the agent's: the ids of the party members who hear it, each a party member. Empty for a player's whisper to the DM.",
					"fromActorId": "A player's whisper to the DM: the id of a named party member they control, who whispers it. Refused from the DM and the agent, and beside toActorIds.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.UpsertNote",
		name:        "upsert_note",
		description: "Create or replace a keyed world note (locations, NPCs, quest state) — the campaign's durable memory.",
		descriptor:  (&vttv1.UpsertNote{}).ProtoReflect().Descriptor(),
		// Same shape, lower stakes: title is not proto3 `optional` either,
		// so the derived required list would force it even though an
		// empty title is adjudicated-legal (the engine only enforces a max
		// — internal/engine/apply.go's NoteUpserted case). Keyed on
		// "vtt.v1.UpsertNote" itself for the same direct-field reason as
		// AddNarration above.
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.UpsertNote": {
				requiredOverride: []string{"key", "text", "visibility"},
				fieldDocs: map[string]string{
					"title": "Optional; may be empty.",
					"visibility": "REQUIRED. Who may read this note. NOTE_VISIBILITY_PUBLIC sends it to every " +
						"player and spectator; NOTE_VISIBILITY_SECRET keeps it for the DM and the agent. There " +
						"is no default and omitting it is REFUSED. Upserting a public note's key as SECRET " +
						"removes it from every player's and spectator's view, though not from what they have " +
						"read; upserting a secret one as PUBLIC sends it to them.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.DeleteNote",
		name:        "delete_note",
		description: "Delete a world note by key.",
		descriptor:  (&vttv1.DeleteNote{}).ProtoReflect().Descriptor(),
	},
	{
		message:     "vtt.v1.LoadAdventure",
		name:        "load_adventure",
		description: "Load a prepared adventure into the campaign — compiles its scenes, statblocks, notes, and opening narration into one atomic batch of setup events. DM/agent only.",
		descriptor:  (&vttv1.LoadAdventure{}).ProtoReflect().Descriptor(),
		// requiredOverride check (the fabrication-trap lesson — see
		// add_actor/add_narration above): LoadAdventure has exactly one
		// field, adventure_id, and it is genuinely required — there is no
		// way to load "an" adventure without naming which one, unlike
		// add_actor's controllerId or add_narration's anchors, which are
		// legitimately omittable. The derived required list (["adventureId"],
		// since the field is not proto3 `optional`) is already semantically
		// honest, so no override is needed here.
	},
	{
		message:     "vtt.v1.GrantActorControl",
		name:        "grant_actor_control",
		description: "Give a participant control of an actor, so they may move its token and use its abilities, AND state what that actor is while doing it. A grant makes a spectator a player: a participant who is neither the DM nor the agent is a player exactly while they control an actor. Such a participant may be granted only a party member (ACTOR_KIND_PARTY_MEMBER). A grant naming a participant the table does not hold, or has removed, is refused. Control is a SET — granting does not take control away from anyone who already has it, and an actor may be controlled by several participants at once. DM/agent only. Note the DM never needs this to act: DM authority is independent of control, so a DM already moves and uses any actor while a player controls it.",
		descriptor:  (&vttv1.GrantActorControl{}).ProtoReflect().Descriptor(),
		// All THREE fields are genuinely required — there is no meaning to
		// granting control of nothing, or to nobody, and a grant that does
		// not say what it is granting is refused rather than guessed at
		// (visibility spec §5.1) — so the derived required list is honest and
		// needs no override (same check as load_adventure above). Only kind
		// gets a description, because it is the one field whose meaning an
		// LLM caller cannot infer from its name.
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.GrantActorControl": {
				fieldDocs: map[string]string{
					"kind": "REQUIRED. What this actor IS **right now**, which decides whether the whole party is told it exists. ACTOR_KIND_PARTY_MEMBER when you are assigning a character to the player who will run it, and when you are handing a player a creature to run for a while, such as one they summoned, one they possessed or one charmed into their service: while a player runs it, it is a party member, with a character log of its own that they may watch. ACTOR_KIND_NON_PARTY for a monster or NPC you run yourself, including one you take over to run. This is NOT about who is holding it: a character whose player is away is still a party member, and a goblin you are running yourself is still a goblin. It describes standing RIGHT NOW and it can change: when a player's run of a creature ends, revoke_actor_control them first and then grant it to yourself with ACTOR_KIND_NON_PARTY, or remove_actor it — a player may hold only a party member, so a non-party grant of an actor a player controls is refused. Revoking alone leaves it a party member.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.RevokeActorControl",
		name:        "revoke_actor_control",
		description: "Take a participant out of an actor's control set. Used to REASSIGN a character — when a player leaves the table for good, or a character changes hands — and to take a creature back when a player's run of it ends: revoke them first, then grant it to yourself with ACTOR_KIND_NON_PARTY, since revoking alone leaves it a party member. A player whose last actor is revoked is a spectator. Never used to let the DM act, which needs no revocation. DM/agent may revoke anyone; a player may revoke only themselves.",
		descriptor:  (&vttv1.RevokeActorControl{}).ProtoReflect().Descriptor(),
	},
	{
		message:     "vtt.v1.PromoteParticipant",
		name:        "promote_participant",
		description: "Make a player a spectator: it revokes their control of every actor they control, one actor-control revocation per actor, as remove_participant does, and writes nothing for a participant who controls none. role accepts ONLY \"spectator\". A participant becomes a player when granted an actor (grant_actor_control), never by a promotion; someone who joined through the shared link arrives as a spectator and can only watch until then. A dm or an agent cannot be made a spectator. DM/agent only.",
		descriptor:  (&vttv1.PromoteParticipant{}).ProtoReflect().Descriptor(),
	},
	{
		message:     "vtt.v1.RemoveParticipant",
		name:        "remove_participant",
		description: "Remove a player or a spectator from the table for good. This cannot be undone: their credential stops working, every connection they have open is closed, their display name is free for someone else to join under, and they are no longer listed. It also revokes their control of every actor they control, writing one actor-control revocation per actor, so each is left to whoever else controls it, or to no one, until you grant it again. Use it for a participant who will not be back, such as the old identity of someone who joined again from a new browser. A dm or an agent cannot be removed this way. DM/agent only.",
		descriptor:  (&vttv1.RemoveParticipant{}).ProtoReflect().Descriptor(),
	},
	{
		message:     "vtt.v1.SetJoinDoor",
		name:        "set_join_door",
		description: "Open or close the table's shared join link. While it is OPEN, the next few people holding the link can join as spectators without an invite; while it is CLOSED the link is inert and admits nobody, which is how a campaign starts. door must be \"JOIN_DOOR_OPEN\" or \"JOIN_DOOR_CLOSED\" — leaving it unset is refused rather than guessed at, because guessing wrong either admits strangers or locks the table out mid-session. DM/agent only. Changes operational state, not the campaign, so it writes no event.",
		descriptor:  (&vttv1.SetJoinDoor{}).ProtoReflect().Descriptor(),
		// admitLimit is OPTIONAL, and the derived list would make it REQUIRED —
		// forcing every caller to name a number for a field whose whole design
		// is that an absent one means the default. Worse for an LLM caller than
		// for a human one, which is what these overrides exist for: told a
		// field is required, it fabricates a value rather than sending nothing.
		// `door` stays required — it is what this tool sets, and guessing it is
		// refused rather than defaulted.
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.SetJoinDoor": {
				requiredOverride: []string{"door"},
				fieldDocs: map[string]string{
					"admitLimit": "Optional; omit for the default of 8. How many people THIS opening may admit before the door stops letting anyone new in — a bound on what a leaked link can cost, since closing the door later does NOT revoke anyone already through it. Opening the door again starts a fresh budget.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.RotateJoinLink",
		name:        "rotate_join_link",
		description: "Replace the shared join link's secret. Use this when a link has LEAKED: the old link stops admitting anyone, while everybody already at the table keeps their own credential and their characters. Independent of the door — rotating does not open or close it. DM/agent only. Writes no event.",
		descriptor:  (&vttv1.RotateJoinLink{}).ProtoReflect().Descriptor(),
	},
	{
		message:     "vtt.v1.OpenDoor",
		name:        "open_door",
		description: "Open the door at a scene square. Refused unless the square's tile is a door (maps-as-geometry spec §3.3, §6). actorId names the actor that opens it, any actor the campaign holds, or none. A player's door command is refused unless a token of a character of theirs stands beside the door. An actor the campaign does not hold is refused, once those checks pass, with: There is no such character.",
		descriptor:  (&vttv1.OpenDoor{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.OpenDoor": {
				requiredOverride: []string{"sceneId", "at"},
				fieldDocs: map[string]string{
					"actorId": "Optional; omit for none. The actor that opens the door: any actor the campaign holds, wherever its tokens stand. An actor the campaign does not hold refuses the command.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.CloseDoor",
		name:        "close_door",
		description: "Close the door at a scene square. Refused unless the square's tile is a door (maps-as-geometry spec §3.3, §6). actorId names the actor that closes it, any actor the campaign holds, or none. A player's door command is refused unless a token of a character of theirs stands beside the door. An actor the campaign does not hold is refused, once those checks pass, with: There is no such character.",
		descriptor:  (&vttv1.CloseDoor{}).ProtoReflect().Descriptor(),
		overrides: map[protoreflect.FullName]fieldOverride{
			"vtt.v1.CloseDoor": {
				requiredOverride: []string{"sceneId", "at"},
				fieldDocs: map[string]string{
					"actorId": "Optional; omit for none. The actor that closes the door: any actor the campaign holds, wherever its tokens stand. An actor the campaign does not hold refuses the command.",
				},
			},
		},
	},
	{
		message:     "vtt.v1.LoadMap",
		name:        "load_map",
		description: "Load a standalone map into the campaign — compiles its terrain and scenery into one SceneCreated plus one TokenPlaced per placement the map declares, atomically. DM/agent only. Unlike load_adventure, a map brings no actors, notes or opening narration — just terrain and placements; a placement's actor must already exist (add_actor it first) or the whole load is rejected.",
		descriptor:  (&vttv1.LoadMap{}).ProtoReflect().Descriptor(),
		// requiredOverride check (the fabrication-trap lesson — see
		// add_actor/add_narration above): LoadMap has exactly one field,
		// map_id, and it is genuinely required — there is no way to load "a"
		// map without naming which one, the same reasoning load_adventure's
		// own comment gives for adventure_id. No override needed.
	},
	{
		message:     "vtt.v1.SetViewpoint",
		name:        "set_viewpoint",
		description: "Choose the character log this connection is sent: a spectator may watch any PARTY MEMBER, or nobody with an empty actor_id; a player may watch only the party members they control. The DM and the agent are refused, since they are sent the world. A monster or NPC is refused whoever controls it, with one message whether the actor exists or not. The switch is announced by a ViewpointChanged frame and followed by that log from its first entry. This is a view preference, not campaign history: it writes no event and is not visible to anyone else at the table.",
		descriptor:  (&vttv1.SetViewpoint{}).ProtoReflect().Descriptor(),
		// requiredOverride check (the fabrication-trap lesson — see
		// add_actor/add_narration above): SetViewpoint has exactly one
		// field, actor_id, and it is genuinely required — but "required"
		// here means "present", not "non-empty": an empty string IS the
		// deliberate, meaningful un-perch value (see the message's own doc
		// comment), never a fabricated one. No override needed.
	},
}

func isOptional(f protoreflect.FieldDescriptor) bool {
	oo := f.ContainingOneof()
	return oo != nil && oo.IsSynthetic()
}

// schemaForWithOverrides is schemaFor plus overrides: a proto message full
// name -> fieldOverride map (see fieldOverride's doc comment), threaded
// through every recursive call so a message type reached at ANY nesting
// depth (not just top-level) picks up its own entry, if any, by full name.
func schemaForWithOverrides(md protoreflect.MessageDescriptor, overrides map[protoreflect.FullName]fieldOverride) map[string]any {
	props := map[string]any{}
	required := []any{}
	fields := md.Fields()
	for i := 0; i < fields.Len(); i++ {
		f := fields.Get(i)
		name := f.JSONName()
		if f.IsMap() {
			props[name] = map[string]any{
				"type":                 "object",
				"additionalProperties": valueSchemaWithOverrides(f.MapValue(), overrides),
			}
			if !isOptional(f) {
				required = append(required, name)
			}
			continue
		}
		if f.IsList() {
			props[name] = map[string]any{"type": "array", "items": valueSchemaWithOverrides(f, overrides)}
			if !isOptional(f) {
				required = append(required, name)
			}
			continue
		}
		props[name] = valueSchemaWithOverrides(f, overrides)
		if !isOptional(f) {
			required = append(required, name)
		}
	}

	if ov, ok := overrides[md.FullName()]; ok {
		if ov.requiredOverride != nil {
			required = make([]any, len(ov.requiredOverride))
			for i, name := range ov.requiredOverride {
				required[i] = name
			}
		}
		for fieldName, doc := range ov.fieldDocs {
			propSchema, ok := props[fieldName].(map[string]any)
			if !ok {
				panic(fmt.Sprintf("toolgen: fieldDocs names %q, not a property of %s", fieldName, md.FullName()))
			}
			propSchema["description"] = doc
		}
	}

	return map[string]any{"type": "object", "properties": props, "required": required}
}

// schemaFor derives md's JSON Schema with no manifest overrides applied — the
// plain recursive builder, used by main_test.go to check this package's
// structural handling (arrays, Struct) in isolation from any tool's authoring
// guidance. Production paths always go through schemaForWithOverrides.
func schemaFor(md protoreflect.MessageDescriptor) map[string]any {
	return schemaForWithOverrides(md, nil)
}

// valueSchemaWithOverrides derives the JSON Schema for a single
// scalar/message value, threading overrides into any
// recursive schemaForWithOverrides call it makes — shared by plain fields,
// map values, and list items. google.protobuf.Struct is emitted as a bare
// open object since the contract never inspects module-owned data (see
// README: Struct rules).
func valueSchemaWithOverrides(f protoreflect.FieldDescriptor, overrides map[protoreflect.FullName]fieldOverride) map[string]any {
	switch f.Kind() {
	case protoreflect.StringKind:
		return map[string]any{"type": "string"}
	case protoreflect.BoolKind:
		return map[string]any{"type": "boolean"}
	case protoreflect.Int32Kind, protoreflect.Int64Kind:
		return map[string]any{"type": "integer"}
	case protoreflect.EnumKind:
		// protojson carries enum values as their NAMES, so the schema is a
		// string constrained to those names.
		//
		// The zero value is dropped when — and only when — it is the proto3
		// UNSPECIFIED sentinel. That value exists so the wire can distinguish
		// "I mean the false one" from "I forgot to say", and every command
		// that reads one refuses it; advertising it to a model would be
		// offering a choice that can only fail. The name check matters: an
		// enum whose zero carries real meaning keeps every value, rather than
		// quietly losing one to a rule about a convention it does not follow.
		vals := f.Enum().Values()
		names := make([]any, 0, vals.Len())
		for i := range vals.Len() {
			v := vals.Get(i)
			if v.Number() == 0 && strings.HasSuffix(string(v.Name()), "_UNSPECIFIED") {
				continue
			}
			names = append(names, string(v.Name()))
		}
		return map[string]any{"type": "string", "enum": names}
	case protoreflect.MessageKind:
		if f.Message().FullName() == "google.protobuf.Struct" {
			return map[string]any{"type": "object"}
		}
		return schemaForWithOverrides(f.Message(), overrides)
	default:
		panic(fmt.Sprintf("toolgen: unhandled kind %v on %s", f.Kind(), f.FullName()))
	}
}

func buildTools() []map[string]any {
	var tools []map[string]any
	for _, spec := range manifest {
		tools = append(tools, map[string]any{
			"name":        spec.name,
			"description": spec.description,
			"inputSchema": schemaForWithOverrides(spec.descriptor, spec.overrides),
		})
	}
	return tools
}

func main() {
	out := flag.String("o", "", "output path (default stdout)")
	flag.Parse()
	if err := run(*out, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run renders the tool definitions to outPath, or to w when outPath is empty.
// Split out of main so the rendering and write paths are reachable from a
// test: main itself is now a flag-parsing shim thin enough that nothing
// untested lives in it. It also replaces main's two panics with a returned
// error — a generator that fails should print a message and exit non-zero,
// not dump a stack trace into the build output.
func run(outPath string, w io.Writer) error {
	data, err := json.MarshalIndent(buildTools(), "", "  ")
	if err != nil {
		return fmt.Errorf("toolgen: marshal: %w", err)
	}
	data = append(data, '\n')
	if outPath == "" {
		_, err := w.Write(data)
		return err
	}
	// #nosec G306 -- tools.json is a COMMITTED, non-secret generated
	// artifact that the drift gate diffs and every developer reads; 0600
	// would break that for no benefit.
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return fmt.Errorf("toolgen: write %s: %w", outPath, err)
	}
	return nil
}

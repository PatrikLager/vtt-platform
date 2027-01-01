package mcp

import (
	"context"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const rulesetPath = "/api/ruleset"

const getRulesetDescription = "Read the table's ruleset as your role may: its id and name, its " +
	"conditions, every property it declares (each with its key, its type, number, resource, derived or " +
	"category, the name the table calls it and what it means; a category with `ordered` and its `values`, " +
	"each a key and a name; a number written per value of a category with `per`, that category's key), " +
	"its `charts` (each chart's id, its name, what it is for and its `visibility`, `seen` or `dm`; and its " +
	"`keys`, its `answer` and its `rows`, as the chart's file writes them, of every chart for the DM and the " +
	"agent and of a `seen` chart for a player and a spectator, who are answered a `dm` chart with all three " +
	"absent), and its abilities (range, targets, usage, and " +
	"`description`, the ruleset's own words for what the ability does, absent when it gives none): " +
	"every ability for the DM and the agent, and for a player only the abilities the sheets of " +
	"the actors they control hold by reference. An ability that draws an item answers `item`, the `place` " +
	"on a character's sheet it draws that item from and the `form` the item is of, and no `item` " +
	"when it draws none; a use of it names, as use_ability's `referenceId`, the reference on the " +
	"acting actor's sheet that it goes through, whose entry is the item. A `usage` of kind " +
	"`tally` takes its `cost` from that reference's tally, and a use is refused when less is left. An ability whose targeting " +
	"range is its item's answers `rangeFrom`, the key of the item's value that is its range, in " +
	"place of `range`; any other answers its `range` and no `rangeFrom`. " +
	"It answers, as `aimByTeam`, whether the ruleset sorts aim by team. When it does, each ability " +
	"answers `aimAt`, the relations it may be aimed at: `own_team` for the acting actor itself and " +
	"an actor on its team, and `allied`, `neutral` or `enemy` for an actor on another team, as the " +
	"two teams stand. use_ability says how a use is judged against it, which differs for a player. " +
	"When it does not, no ability answers `aimAt` and no use is judged by team. " +
	"A number property's value, but for one a catalogue form " +
	"lists (below), is under an actor's `attributes`, a resource property's under its " +
	"`resources`, a category's, as one of its values' keys, under its `categories`, a number's " +
	"written per value under its `perValue` in add_actor and its `per_value` in get_state, one number for " +
	"every value, and the abilities an actor may use " +
	"are those its sheet holds by reference in a place that holds abilities (`references` in " +
	"add_actor and get_state); use_ability refuses any other. It also answers, as `sheet`, how the ruleset lays out a " +
	"character's sheet, to every role: its pages in order, each with its name and its named " +
	"sections, each section saying by its `kind` what it shows: a list of property keys " +
	"(`values`), the character's conditions (`conditions`), the usages whose abilities it shows " +
	"(`abilities`, each an ability's usage without its cost), or the places whose references it " +
	"shows (`places`, each a place's key); `sheet` is [] when the ruleset " +
	"declares none. It answers, as `freeUsageName`, the ruleset's name for an ability that spends " +
	"no resource, to every role; it is absent when the ruleset gives none or none is loaded. It " +
	"answers, to every role, as `forms`, the kinds of entry the ruleset declares, in the " +
	"ruleset's order, each with its key, name, description, `properties`, the keys of the number " +
	"and category properties its entries carry, and, when each item of the form keeps a number of its own, " +
	"`tally`, that number's `name` and `description`: a reference to such an entry states its tally, 0 " +
	"included, and a reference to any other states none; and, as `catalogue`, every entry, sorted by id, each with its id, " +
	"name, description, `form` (its form's key), `values`, `categories` and `perValue`, its numbers, its " +
	"categories' values and its numbers per value, each keyed by property after " +
	"what it extends: its own, then those of the entry it extends that it does not set, and no key " +
	"for a property neither gives; `forms` and `catalogue` are each [] when the ruleset declares " +
	"none. It answers, to every role, as `places`, the places on a character's sheet where it holds " +
	"references to catalogue entries or, in a place that holds abilities, to abilities, in the " +
	"ruleset's order, each with its key, name, description, `abilities` (true when it holds " +
	"abilities, false when it holds entries), `forms` (the keys of the forms whose entries it may " +
	"hold, [] in a place that holds abilities), `copies` (true when it may hold one " +
	"entry or ability more than once, false when it holds each once), `states` (the states a " +
	"reference held there may be in, one at a time, [] when it names none) and, in a place that holds " +
	"entries, `othersMayChoose` (whether an ability may offer a player's character what lies there on another's sheet); " +
	"`places` is [] when the ruleset declares none. " +
	"A key a catalogue form lists names a value the form's entries hold, and is refused on a sheet: " +
	"add_actor refuses an actor holding one under `attributes`. " +
	"A derived property also answers `parts`, each a `name` and the `expression` it adds, in the " +
	"ruleset's order. A derived property's value is computed from its parts and is never set on a " +
	"sheet: add_actor refuses an actor holding one. Read a character's totals with " +
	"get_derived_values. With no ruleset loaded, id and name " +
	"are empty and every list is []. Takes no arguments. " +
	"For how to run this ruleset at the table, read get_ruleset_guide."

func (s *Server) registerRulesetTool() {
	s.mcp.AddTool(&mcpsdk.Tool{
		Name:        "get_ruleset",
		Description: getRulesetDescription,
		InputSchema: emptyObjectSchema,
	}, s.handleGetRuleset)
}

// VTT-621 VTT-633
func (s *Server) handleGetRuleset(ctx context.Context, _ *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	return s.readMetadata(ctx, rulesetPath)
}

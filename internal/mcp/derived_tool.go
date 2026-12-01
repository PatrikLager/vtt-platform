package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const derivedPath = "/api/derived"

const getDerivedValuesDescription = "Read one actor's derived values: every derived property the " +
	"table's ruleset declares, in the ruleset's order, as `derived`, each with its `key` and either " +
	"its `total` and its `parts`, each part's `name` and `value` in the ruleset's order, which add " +
	"up to the total, or what keeps it from being computed. A value with no `total` is absent, " +
	"never zero: it carries no `total` and no `parts`, and says why in `why`, with `missing`, the " +
	"key the actor's sheet lacks, and `noMaximum` true when the sheet holds that resource with no " +
	"maximum, or with `fault`, the part that could not be evaluated and why. A derived value is " +
	"computed from the sheet at each read and is never set on a sheet: to move one, change what its " +
	"parts read, which get_ruleset answers as each derived property's `parts`. The DM and the agent " +
	"read any actor, anyone else only an actor they control; an actor you may not read is answered " +
	"as one that does not exist, as an error. `derived` is [] when the ruleset declares no derived " +
	"property or none is loaded. Takes `actorId`, the actor's id."

var getDerivedValuesInputSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"actorId": map[string]any{
			"type":        "string",
			"description": "The id of the actor whose derived values to read, as get_state lists it.",
		},
	},
	"required": []string{"actorId"},
}

type getDerivedValuesArgs struct {
	ActorID string `json:"actorId"`
}

func (s *Server) registerDerivedTool() {
	s.mcp.AddTool(&mcpsdk.Tool{
		Name:        "get_derived_values",
		Description: getDerivedValuesDescription,
		InputSchema: getDerivedValuesInputSchema,
	}, s.handleGetDerivedValues)
}

// Return the route's answer as readMetadata gives it and compute nothing
// here: the package may not import internal/rules (.go-arch-lint.yml).
func (s *Server) handleGetDerivedValues(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
	raw := []byte(req.Params.Arguments)
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	var args getDerivedValuesArgs
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&args); err != nil {
		return &mcpsdk.CallToolResult{
			Content: []mcpsdk.Content{&mcpsdk.TextContent{
				Text: fmt.Sprintf("mcp: get_derived_values: invalid arguments: %s", describeArgsDecodeError(err))}},
			IsError: true,
		}, nil
	}
	return s.readMetadata(ctx, derivedPath+"?actor="+url.QueryEscape(args.ActorID))
}

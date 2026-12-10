package mcp

// The Model Context Protocol over Streamable HTTP, answering each request with plain JSON.
//
// Tradehall offers tools only, so the server needs no session and never streams: every message is
// a JSON-RPC request answered in the same response, or a notification answered with 202.

import (
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strings"

	"go.laravel.com/config"

	"tradehall/core"
	"tradehall/core/audit"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/updates"
)

// protocolVersions are newest first. A client asking for one of these gets it back; any other
// gets the newest.
var protocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

const (
	parseError     = -32700
	invalidRequest = -32600
	methodNotFound = -32601
	invalidParams  = -32602
)

type message struct {
	ID     jsontext.Value `json:"id"`
	Method *string        `json:"method"`
	Params jsontext.Value `json:"params"`
	Result jsontext.Value `json:"result"`
	Error  jsontext.Value `json:"error"`
}

// handle answers one JSON-RPC message, or returns nil for a notification.
func handle(ctx context.Context, user *models.User, raw jsontext.Value) (any, error) {
	var msg message
	if err := json.Unmarshal(raw, &msg); err != nil {
		return rpcError(nil, invalidRequest, "Expected a JSON-RPC request."), nil
	}

	if msg.Method == nil {
		// A response to a server request, which this server never makes.
		if msg.Result != nil || msg.Error != nil {
			return nil, nil
		}
		return rpcError(nil, invalidRequest, "Expected a JSON-RPC request."), nil
	}
	if msg.ID == nil {
		return nil, nil
	}

	var params map[string]jsontext.Value
	if len(msg.Params) > 0 {
		_ = json.Unmarshal(msg.Params, &params)
	}

	switch *msg.Method {
	case "initialize":
		return result(msg.ID, initialize(ctx, user, params)), nil
	case "ping":
		return result(msg.ID, map[string]any{}), nil
	case "tools/list":
		listed, err := listTools(ctx, user)
		if err != nil {
			return nil, err
		}
		return result(msg.ID, listed), nil
	case "tools/call":
		called, problem, err := callTool(ctx, user, params)
		switch {
		case err != nil:
			return nil, err
		case problem != "":
			return rpcError(msg.ID, invalidParams, problem), nil
		default:
			return result(msg.ID, called), nil
		}
	default:
		return rpcError(msg.ID, methodNotFound, "Method not found: "+*msg.Method), nil
	}
}

func result(id jsontext.Value, value any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": value}
}

func rpcError(id jsontext.Value, code int, text string) map[string]any {
	if id == nil {
		id = jsontext.Value("null")
	}

	return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": text}}
}

func initialize(ctx context.Context, user *models.User, params map[string]jsontext.Value) map[string]any {
	var requested string
	_ = json.Unmarshal(params["protocolVersion"], &requested)
	version := protocolVersions[0]
	if slices.Contains(protocolVersions, requested) {
		version = requested
	}

	app := config.From(ctx).App.Name

	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": "tradehall", "title": app, "version": updates.Version},
		"instructions": "You are connected to " + app + ", a service business's portal for clients, invoices, support " +
			"tickets, and projects, signed in as " + user.Name + ". Tools act with that person's permissions. Look " +
			"records up before changing them, and confirm with the user before issuing invoices or replying to " +
			"clients, since those email the client.",
	}
}

func listTools(ctx context.Context, user *models.User) (map[string]any, error) {
	permitted, err := core.RegistryFrom(ctx).ToolsFor(ctx, user)
	if err != nil {
		return nil, err
	}

	described := []map[string]any{}
	for _, tool := range permitted {
		described = append(described, Describe(tool))
	}

	return map[string]any{"tools": described}, nil
}

// Describe is a tool as MCP clients list it.
func Describe(tool tools.Tool) map[string]any {
	return map[string]any{
		"name":        tool.Name,
		"title":       tool.Title,
		"description": tool.Description,
		"inputSchema": tool.Schema,
		"annotations": map[string]any{
			"title":           tool.Title,
			"readOnlyHint":    tool.Effect == tools.Read,
			"destructiveHint": false,
			"openWorldHint":   false,
		},
	}
}

// callTool runs a tool. A tool's own failure comes back as a result with isError, so the model can
// read it and try again. Only a malformed call is a protocol error, returned as problem.
func callTool(ctx context.Context, user *models.User, params map[string]jsontext.Value) (value any, problem string, err error) {
	var name string
	if json.Unmarshal(params["name"], &name) != nil || name == "" {
		return nil, "tools/call needs a tool name.", nil
	}

	arguments := params["arguments"]
	if len(arguments) == 0 {
		arguments = jsontext.Value("{}")
	}

	output, failure := core.RegistryFrom(ctx).Call(audit.Via(ctx, audit.ViaMCP), user, name, tools.Invocation{Arguments: arguments})
	switch {
	case tools.KindOf(failure) == tools.KindUnknownTool:
		return nil, "Unknown tool: " + name, nil
	case failure != nil:
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": failure.Error()}},
			"isError": true,
		}, "", nil
	}

	text, err := json.Marshal(output)
	if err != nil {
		return nil, "", err
	}

	content := []map[string]any{{"type": "text", "text": string(text)}}
	for _, file := range tools.FilesOf(output) {
		content = append(content, fileContent(file))
	}

	return map[string]any{
		"content":           content,
		"structuredContent": jsontext.Value(text),
		"isError":           false,
	}, "", nil
}

// fileContent is a file as MCP content: a picture as an image, anything else as an embedded
// resource.
func fileContent(file tools.File) map[string]any {
	data := base64.StdEncoding.EncodeToString(file.Data)
	if strings.HasPrefix(file.ContentType, "image/") {
		return map[string]any{"type": "image", "data": data, "mimeType": file.ContentType}
	}

	return map[string]any{
		"type":     "resource",
		"resource": map[string]any{"uri": file.URI, "mimeType": file.ContentType, "blob": data},
	}
}

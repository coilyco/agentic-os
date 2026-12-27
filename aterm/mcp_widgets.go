package main

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type saveWidgetInput struct {
	Definition map[string]any `json:"definition" jsonschema:"a treehouse.widget.v1 definition"`
	ID         string         `json:"id,omitempty" jsonschema:"the widget to replace, else a new one"`
}

type setWidgetDataInput struct {
	ID   string         `json:"id"`
	Data map[string]any `json:"data" jsonschema:"one JSON object the blocks bind against"`
}

type listWidgetsInput struct{}

type removeWidgetInput struct {
	ID string `json:"id"`
}

func addWidgetTools(server *mcp.Server, backend mcpBackend) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "save_widget",
		Description: "Create a widget, a small live tile on the owner's Treehouse client and phone, or replace one " +
			"by id. definition is {format:\"treehouse.widget.v1\", title, source, every, blocks, link}. source is " +
			"{kind:\"push\"} when you write the data, {kind:\"url\", url} for a public https JSON address, or " +
			"{kind:\"mcp\", server, tool, arguments} for a read-only tool on a server your role has. The daemon " +
			"reads url and mcp itself every 15m to 24h. blocks are 1 to 8 of stat{label,value}, " +
			"rows{each,title,detail,max}, progress{label,value,of} and text{text}, where {a.b} reads the data. " +
			"Returns the widget's id.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input saveWidgetInput) (*mcp.CallToolResult, any, error) {
		definition, err := json.Marshal(input.Definition)
		if err != nil {
			return nil, nil, withExit(exitUsage, err)
		}
		reply, err := backend.widget(frame{Type: "widget_save", WidgetID: input.ID, Definition: definition})
		if err != nil {
			return nil, nil, err
		}
		return textResult("saved "+reply.WidgetID, false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "set_widget_data",
		Description: "Replace a push widget's data, at most 64 KiB. The tile reads Old past twice its `every`, " +
			"so write at least that often.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input setWidgetDataInput) (*mcp.CallToolResult, any, error) {
		data, err := json.Marshal(input.Data)
		if err != nil {
			return nil, nil, withExit(exitUsage, err)
		}
		if _, err := backend.widget(frame{Type: "widget_data", WidgetID: input.ID, WidgetData: data}); err != nil {
			return nil, nil, err
		}
		return textResult("data set", false)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_widgets",
		Description: "List this host's widgets: definition, data, when it was read and why a read failed. An mcp " +
			"widget's data is left out when your role lacks its server.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ listWidgetsInput) (*mcp.CallToolResult, any, error) {
		reply, err := backend.widget(frame{Type: "widget_list"})
		if err != nil {
			return nil, nil, err
		}
		views := []widgetView{}
		if reply.Widgets != nil {
			views = *reply.Widgets
		}
		return jsonResult(map[string]any{"widgets": views})
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remove_widget",
		Description: "Remove a widget you saved, or one whose seat has ended.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input removeWidgetInput) (*mcp.CallToolResult, any, error) {
		if _, err := backend.widget(frame{Type: "widget_remove", WidgetID: input.ID}); err != nil {
			return nil, nil, err
		}
		return textResult("removed "+input.ID, false)
	})
}

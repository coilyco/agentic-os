package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
)

const (
	widgetURLsEnv      = "ATERM_WIDGET_URLS"
	widgetInventoryEnv = "ATERM_WIDGET_MCP_CONFIG"
	claudeUsageEnv     = "ATERM_CLAUDE_USAGE"
)

// widgetInventory is the flag, else mcporter's file in the user's home. off gives none.
func widgetInventory(flag string) string {
	value := strings.TrimSpace(flag)
	if value == "off" {
		return ""
	}
	if value != "" {
		return value
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".mcporter", "mcporter.json")
}

// widgetRequest sends one widget frame as this seat.
func widgetRequest(message frame) (frame, error) {
	message.Token = strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if message.Token == "" {
		return frame{}, withExit(exitUsage, fmt.Errorf("treectl widget speaks for a session treehouse launched, and %s is not set here", sessionTokenEnv))
	}
	c, err := dialDaemon(true)
	if err != nil {
		return frame{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, widgetsFeature) {
		return frame{}, errors.New("the running treehouse daemon predates widgets, so nothing changed. " +
			"It restarts on the upgraded binary after five idle minutes")
	}
	reply, err := c.request(message)
	if err != nil && reply.Code != 0 {
		return frame{}, withExit(reply.Code, withReason(reply.Reason, err))
	}
	if err != nil {
		return frame{}, withReason(reply.Reason, err)
	}
	return reply, nil
}

// readWidgetInput is a file's bytes, or stdin's for `-`.
func readWidgetInput(path string, stdin io.Reader, limit int) (json.RawMessage, error) {
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return nil, withExit(exitUsage, err)
		}
		defer file.Close()
		stdin = file
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, int64(limit)*2+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit*2 || !json.Valid(raw) {
		return nil, withExit(exitUsage, fmt.Errorf("that is not JSON of at most %d bytes", limit))
	}
	return raw, nil
}

// widgetLine names a widget's source, so an mcp read can be checked against its tool.
func widgetLine(view widgetView) string {
	var definition struct {
		Title  string       `json:"title"`
		Source widgetSource `json:"source"`
	}
	_ = json.Unmarshal(view.Definition, &definition)
	source := definition.Source.Kind
	switch source {
	case widgetSourceURL:
		source += " " + definition.Source.URL
	case widgetSourceMCP:
		source += " " + definition.Source.Server + "/" + definition.Source.Tool
	}
	state := "no data"
	if view.DataAt != "" {
		state = "data at " + view.DataAt
	}
	if view.Error != "" {
		state += ", " + view.Error
	}
	ended := ""
	if view.SeatEnded {
		ended = " (ended)"
	}
	return fmt.Sprintf("%s  %s  [%s]  %s  %s%s", view.ID, definition.Title, source, state, view.Session, ended)
}

func newWidgetCommand() *cli.Command {
	return &cli.Command{
		Name:  "widget",
		Usage: "keep a small live tile on the owner's Treehouse client and phone",
		Description: "A widget is a `treehouse.widget.v1` definition and its data. A seat writes a push\n" +
			"widget's data, and the daemon reads a url or mcp one on its own, with no seat alive.\n" +
			"See references/widgets.md in tooling-aterm-client.",
		Commands: []*cli.Command{
			{
				Name:      "save",
				Usage:     "create a widget, or replace one with --id",
				ArgsUsage: "<definition.json | ->",
				Flags:     []cli.Flag{&cli.StringFlag{Name: "id", Usage: "replace this widget"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 1 {
						return withExit(exitUsage, errors.New("treectl widget save needs one definition file, or - for stdin"))
					}
					definition, err := readWidgetInput(cmd.Args().First(), os.Stdin, widgetDefinitionMax)
					if err != nil {
						return err
					}
					reply, err := widgetRequest(frame{Type: "widget_save", WidgetID: cmd.String("id"), Definition: definition})
					if err != nil {
						return err
					}
					_, err = fmt.Fprintln(cmd.Root().Writer, reply.WidgetID)
					return err
				},
			},
			{
				Name:      "data",
				Usage:     "set a push widget's data",
				ArgsUsage: "<id> <data.json | ->",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 2 {
						return withExit(exitUsage, errors.New("treectl widget data needs a widget id and a data file, or - for stdin"))
					}
					data, err := readWidgetInput(cmd.Args().Get(1), os.Stdin, widgetDataMax)
					if err != nil {
						return err
					}
					_, err = widgetRequest(frame{Type: "widget_data", WidgetID: cmd.Args().First(), WidgetData: data})
					return err
				},
			},
			{
				Name:  "list",
				Usage: "list every widget on this host",
				Flags: []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "machine-readable"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					reply, err := widgetRequest(frame{Type: "widget_list"})
					if err != nil || reply.Widgets == nil {
						return err
					}
					writer := cmd.Root().Writer
					if cmd.Bool("json") {
						encoded, _ := json.MarshalIndent(*reply.Widgets, "", "  ")
						_, err = fmt.Fprintf(writer, "%s\n", encoded)
						return err
					}
					for _, view := range *reply.Widgets {
						if _, err := fmt.Fprintln(writer, widgetLine(view)); err != nil {
							return err
						}
					}
					return nil
				},
			},
			{
				Name:      "remove",
				Usage:     "remove a widget",
				ArgsUsage: "<id>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 1 {
						return withExit(exitUsage, errors.New("treectl widget remove needs a widget id"))
					}
					_, err := widgetRequest(frame{Type: "widget_remove", WidgetID: cmd.Args().First()})
					return err
				},
			},
		},
	}
}

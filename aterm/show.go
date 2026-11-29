package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
)

func newShowCommand() *cli.Command {
	return &cli.Command{
		Name:      "show",
		Usage:     "show an image, a video or a file in treehouse's client, labeled with this seat",
		ArgsUsage: "<path>",
		Description: "The daemon copies the file, so a file you overwrite later is a new item, and reads its type from\n" +
			"the bytes: image (PNG, JPEG, GIF, WebP), video (MP4, WebM), or file for anything else. The path must\n" +
			"be under this seat's working directory or scratchpad, at most 64 MiB. A seat keeps its last 32\n" +
			"items within 256 MiB, and the oldest go first. Run it again for each new frame. --focus brings the\n" +
			"new item forward in the client, and --focus-id <id> with no path brings forward one this seat kept.",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "title", Usage: "name shown with it, the file's own name when unset"},
			&cli.BoolFlag{Name: "focus", Usage: "bring it forward in the client"},
			&cli.StringFlag{Name: "focus-id", Usage: "bring forward an item this seat already showed, by the id show printed"},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			var (
				reply frame
				err   error
			)
			switch id := cmd.String("focus-id"); {
			case id != "" && (cmd.Args().Len() != 0 || cmd.String("title") != ""):
				return withExit(exitUsage, fmt.Errorf("treehouse show --focus-id takes no path and no title"))
			case id != "":
				reply, err = focusMedia(id)
			case cmd.Args().Len() != 1:
				return withExit(exitUsage, fmt.Errorf("treehouse show needs one path"))
			default:
				reply, err = showMedia(cmd.Args().First(), cmd.String("title"), cmd.Bool("focus"))
			}
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.Root().Writer, describeShown(reply))
			return err
		},
	}
}

// showMedia is the one path the CLI, the MCP tool and `treehouse open` share. The daemon
// reads the file, so the request carries an absolute path and never the bytes.
func showMedia(path, title string, focus bool) (frame, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return frame{}, withExit(exitUsage, err)
	}
	return mediaRequest(frame{Type: "media_show", Path: absolute, Title: title, Focus: focus}, focus)
}

// focusMedia brings forward an item the seat already showed.
func focusMedia(id string) (frame, error) {
	return mediaRequest(frame{Type: "media_focus", MediaID: id}, true)
}

// mediaRequest sends request as the seat the token names. A focus needs media-focus,
// since an older daemon would keep the item and drop the focus without saying so.
func mediaRequest(request frame, focus bool) (frame, error) {
	token := strings.TrimSpace(os.Getenv(sessionTokenEnv))
	if token == "" {
		return frame{}, withExit(exitUsage, fmt.Errorf("treehouse show speaks for a session treehouse launched, "+
			"and %s is not set here", sessionTokenEnv))
	}
	c, err := dialDaemon(false)
	if err != nil {
		return frame{}, withExit(exitMissing, err)
	}
	defer c.Close()
	if !slices.Contains(c.features, mediaFeature) || (focus && !slices.Contains(c.features, mediaFocusFeature)) {
		return frame{}, fmt.Errorf("the running treehouse daemon predates %s. "+
			"It restarts on the upgraded binary after five idle minutes", request.Type)
	}
	request.Token = token
	reply, err := c.request(request)
	if err != nil {
		if reply.Code != 0 {
			return frame{}, withExit(reply.Code, withReason(reply.Reason, err))
		}
		return frame{}, withReason(reply.Reason, err)
	}
	return reply, nil
}

// describeShown is what the verb and the tool say back: the kind, size, id and who took
// it. The id is what --focus-id and focus_media take later.
func describeShown(reply frame) string {
	taken := fmt.Sprintf("shown to %d clients", reply.Delivered)
	if reply.Delivered == 0 {
		taken = "kept, no client is showing media now"
	}
	if reply.Type == "media_focused" {
		return fmt.Sprintf("focused %s, %s", reply.MediaID, taken)
	}
	if reply.Media == nil {
		return "shown"
	}
	// aterm-client's parseShown reads this line up to the size, so the id goes last.
	return fmt.Sprintf("%s %q, %d bytes, %s, id %s", reply.Media.Kind, reply.Media.Name, reply.Media.Size, taken, reply.Media.ID)
}

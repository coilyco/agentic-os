package main

// Lists the user's Discord channels for `#` completion through the user's own connector
// (COI-4811). The frame: tooling-aterm-client/references/discord-channels.md.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	discordChannelsFeature = "discord-channels"
	discordConfigEnv       = "ATERM_DISCORD_CONFIG"
	reasonUnavailable      = "unavailable"

	// Discord's own page size for a guild list, and its two text channel types.
	discordGuildPage     = 200
	discordMaxGuildPages = 10
	discordTextChannel   = 0
	discordNewsChannel   = 5
)

// Variables so a test need not wait them out.
var (
	discordFresh = 5 * time.Minute
	discordWait  = 20 * time.Second
)

var discordID = regexp.MustCompile(`^[0-9]{1,32}$`)

type discordChannel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Server string `json:"server"`
	URL    string `json:"url"`
}

// discordConfig is the user's file: how to reach the connector, and which servers count.
type discordConfig struct {
	gatewaySpec
	// AuthorizationCommand prints the Authorization header, so no file holds it.
	AuthorizationCommand []string `json:"authorization_command,omitempty"`
	// Servers keeps only these server ids, every connected one when empty.
	Servers []string `json:"servers,omitempty"`
}

// validate refuses a server id that could match no server, without echoing it.
func (c discordConfig) validate() error {
	for _, id := range c.Servers {
		if !discordID.MatchString(id) {
			return errors.New("servers holds a value that is not a Discord server id, which is all digits")
		}
	}
	return c.gatewaySpec.validate()
}

type discordFetch struct {
	done     chan struct{}
	channels []discordChannel
	err      error
}

type discordSource struct {
	config discordConfig
	logf   func(string, ...any)

	mu     sync.Mutex
	held   []discordChannel
	at     time.Time // when held was last read whole
	flight *discordFetch
	up     *upstream
}

// loadDiscord reads the user's connector. A missing file is nil, so the feature is off.
func loadDiscord(path string, logf func(string, ...any)) (*discordSource, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var config discordConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := config.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &discordSource{config: config, logf: logf}, nil
}

func (s *discordSource) close() {
	if s == nil {
		return
	}
	s.drop()
}

// channels answers from the cache while it is fresh. Callers past that share one read.
func (s *discordSource) channels() ([]discordChannel, error) {
	s.mu.Lock()
	if !s.at.IsZero() && time.Since(s.at) < discordFresh {
		defer s.mu.Unlock()
		return s.held, nil
	}
	flight := s.flight
	if flight == nil {
		flight = &discordFetch{done: make(chan struct{})}
		s.flight = flight
		go s.fetch(flight)
	}
	s.mu.Unlock()
	<-flight.done
	return flight.channels, flight.err
}

// fetch reads the list once. A read that came up short is never held as fresh, and an
// earlier whole list beats it.
func (s *discordSource) fetch(flight *discordFetch) {
	ctx, cancel := context.WithTimeout(context.Background(), discordWait)
	defer cancel()
	list, whole, err := s.read(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case err == nil && whole:
		s.held, s.at = list, time.Now()
	case s.held != nil:
		list, err = s.held, nil
	}
	flight.channels, flight.err = list, err
	s.flight = nil
	close(flight.done)
}

type discordGuild struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// servers is every server the connector sees that the user's file keeps.
func (s *discordSource) servers(ctx context.Context) ([]discordGuild, bool, error) {
	var all []discordGuild
	whole, after := true, ""
	for page := 0; page < discordMaxGuildPages; page++ {
		args := map[string]any{"limit": discordGuildPage}
		if after != "" {
			args["after"] = after
		}
		var found []discordGuild
		truncated, err := s.call(ctx, "list_current-user-guild", args, &found)
		if err != nil {
			return nil, false, err
		}
		whole = whole && !truncated
		all = append(all, found...)
		if len(found) < discordGuildPage {
			break
		}
		after = found[len(found)-1].ID
	}
	all = slices.DeleteFunc(all, func(guild discordGuild) bool {
		return !discordID.MatchString(guild.ID) || (len(s.config.Servers) > 0 && !slices.Contains(s.config.Servers, guild.ID))
	})
	slices.SortStableFunc(all, func(a, b discordGuild) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return all, whole, nil
}

// read lists every text channel of every kept server, whole false when any was missed.
func (s *discordSource) read(ctx context.Context) ([]discordChannel, bool, error) {
	servers, whole, err := s.servers(ctx)
	if err != nil {
		return nil, false, err
	}
	out, failed := []discordChannel{}, 0
	for _, server := range servers {
		var found []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Type     int    `json:"type"`
			Position int    `json:"position"`
		}
		truncated, err := s.call(ctx, "list_guild-channel", map[string]any{"guild_id": server.ID}, &found)
		if err != nil {
			s.logf("discord: one server's channels did not come: %v", err)
			whole, failed = false, failed+1
			continue
		}
		whole = whole && !truncated
		slices.SortStableFunc(found, func(a, b struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Type     int    `json:"type"`
			Position int    `json:"position"`
		}) int {
			return cmp.Or(cmp.Compare(a.Position, b.Position), strings.Compare(a.Name, b.Name))
		})
		for _, channel := range found {
			if (channel.Type != discordTextChannel && channel.Type != discordNewsChannel) || !discordID.MatchString(channel.ID) {
				continue
			}
			out = append(out, discordChannel{ID: channel.ID, Name: linkText(channel.Name, 100), Server: linkText(server.Name, 100), URL: "https://discord.com/channels/" + server.ID + "/" + channel.ID})
		}
	}
	if failed > 0 && failed == len(servers) {
		return nil, false, errors.New("no server's channels could be read")
	}
	return out, whole, nil
}

// call runs one connector tool, once more if a held session had died, and says whether
// the connector cut its answer short.
func (s *discordSource) call(ctx context.Context, tool string, args map[string]any, into any) (bool, error) {
	for {
		up, held, err := s.session(ctx)
		if err != nil {
			return false, err
		}
		reply, err := up.session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			s.drop()
			if held && ctx.Err() == nil {
				continue
			}
			return false, err
		}
		truncated, err := connectorList(reply, into)
		if truncated {
			s.logf("discord: the connector cut %s short", tool)
		}
		return truncated, err
	}
}

// connectorList reads a list sent bare, or inside {coverage, result} as a beaver does.
func connectorList(reply *mcp.CallToolResult, into any) (bool, error) {
	var text strings.Builder
	for _, content := range reply.Content {
		if part, ok := content.(*mcp.TextContent); ok {
			text.WriteString(part.Text)
		}
	}
	if reply.IsError {
		return false, fmt.Errorf("the connector refused: %s", linkText(text.String(), 200))
	}
	raw := bytes.TrimSpace([]byte(text.String()))
	truncated := false
	if len(raw) > 0 && raw[0] == '{' {
		var wrapped struct {
			Coverage struct {
				Truncated bool `json:"truncated"`
			} `json:"coverage"`
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal(raw, &wrapped); err != nil {
			return false, fmt.Errorf("the connector answered in a shape this daemon does not read: %w", err)
		}
		raw, truncated = wrapped.Result, wrapped.Coverage.Truncated
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return false, fmt.Errorf("the connector answered in a shape this daemon does not read: %w", err)
	}
	return truncated, nil
}

// session is the held connection, or a new one. held says it was already open. Only the
// one flight calls it, and drop may run beside it on close.
func (s *discordSource) session(ctx context.Context) (*upstream, bool, error) {
	s.mu.Lock()
	up := s.up
	s.mu.Unlock()
	if up != nil && up.alive() {
		return up, true, nil
	}
	up, err := openConnector(ctx, s.config.gatewaySpec, s.config.AuthorizationCommand, s.logf)
	if err != nil {
		return nil, false, err
	}
	s.mu.Lock()
	s.up = up
	s.mu.Unlock()
	return up, false, nil
}

func (s *discordSource) drop() {
	s.mu.Lock()
	up := s.up
	s.up = nil
	s.mu.Unlock()
	if up != nil {
		up.close()
	}
}

// discordChannels answers discord_channels off the read loop.
func (d *daemon) discordChannels(cl *client, message frame) error {
	if d.discord == nil {
		return withReason(reasonNotConfigured, withExit(exitUsage, errors.New("this host has no Discord connector configured")))
	}
	go func() {
		channels, err := d.discord.channels()
		if err != nil {
			// The detail may name the connector's address, so it stays in the log.
			d.logf("discord: no channel list: %v", err)
			_ = cl.c.write(frame{Type: "error", ID: message.ID, Error: "the Discord connector did not answer", Code: exitMissing, Reason: reasonUnavailable})
			return
		}
		_ = cl.c.write(frame{Type: "discord_channels", ID: message.ID, Channels: &channels})
	}()
	return nil
}

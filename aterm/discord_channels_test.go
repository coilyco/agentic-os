package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeDiscord struct {
	calls atomic.Int32
	// broken fails one server's channel list, and cut marks every answer truncated.
	broken, cut atomic.Bool
}

func (f *fakeDiscord) serve(t *testing.T) string {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "fake", Version: "1"}, nil)
	say := func(result any) (*mcp.CallToolResult, any, error) {
		f.calls.Add(1)
		text, _ := json.Marshal(map[string]any{"coverage": map[string]any{"truncated": f.cut.Load()}, "result": result})
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}, nil, nil
	}
	mcp.AddTool(server, &mcp.Tool{Name: "list_current-user-guild"}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct {
		Limit int `json:"limit"`
	}) (*mcp.CallToolResult, any, error) {
		return say([]map[string]any{{"id": "20", "name": "beta"}, {"id": "10", "name": "Alpha"}})
	})
	mcp.AddTool(server, &mcp.Tool{Name: "list_guild-channel"}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		Guild string `json:"guild_id"`
	}) (*mcp.CallToolResult, any, error) {
		if in.Guild == "20" {
			if f.broken.Load() {
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "no"}}}, nil, nil
			}
			return say([]map[string]any{{"id": "21", "name": "news", "type": 5, "position": 0}})
		}
		return say([]map[string]any{
			{"id": "12", "name": "second\x1b one", "type": 0, "position": 2},
			{"id": "11", "name": "first", "type": 0, "position": 1},
			{"id": "13", "name": "a voice room", "type": 2, "position": 0},
			{"id": "14", "name": "a category", "type": 4, "position": 0},
			{"id": "not an id", "name": "odd", "type": 0, "position": 3},
		})
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return web.URL
}

func discordConfigFile(t *testing.T, content map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "discord.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func testDiscord(t *testing.T, content map[string]any) *discordSource {
	t.Helper()
	source, err := loadDiscord(discordConfigFile(t, content), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(source.close)
	return source
}

func channelNames(channels []discordChannel) []string {
	out := []string{}
	for _, channel := range channels {
		out = append(out, channel.Server+"/"+channel.Name)
	}
	return out
}

// COI-4811: every text channel of every connected server, asked once per cache window.
func TestDiscordChannelsFrame(t *testing.T) {
	fake := &fakeDiscord{}
	testDaemonWith(t, daemonOptions{DiscordFile: discordConfigFile(t, map[string]any{"url": fake.serve(t)})})
	client := dialTest(t)
	for _, id := range []string{"a", "b"} {
		if err := client.c.write(frame{Type: "discord_channels", ID: id}); err != nil {
			t.Fatal(err)
		}
		reply := nextFrame(t, client.c, "discord_channels")
		if reply.ID != id || reply.Channels == nil {
			t.Fatalf("reply: %+v", reply)
		}
		want := []string{"Alpha/first", "Alpha/second one", "beta/news"}
		if got := channelNames(*reply.Channels); !slices.Equal(got, want) {
			t.Fatalf("channels = %v, want %v", got, want)
		}
		if got := (*reply.Channels)[0]; got.ID != "11" || got.URL != "https://discord.com/channels/10/11" {
			t.Fatalf("a channel: %+v", got)
		}
	}
	if calls := fake.calls.Load(); calls != 3 {
		t.Fatalf("one server list and two channel lists, then the cache: %d calls", calls)
	}
}

func TestOnlyTheServersTheUserNamesAreListed(t *testing.T) {
	fake := &fakeDiscord{}
	channels, err := testDiscord(t, map[string]any{"url": fake.serve(t), "servers": []string{"20"}}).channels()
	if err != nil || !slices.Equal(channelNames(channels), []string{"beta/news"}) {
		t.Fatalf("channels = %v, %v", channelNames(channels), err)
	}
}

// A value that is no server id once matched nothing and served an empty list (COI-4829).
func TestAServerThatIsNotADiscordIDTurnsTheFeatureOff(t *testing.T) {
	path := discordConfigFile(t, map[string]any{"url": "https://mcp.example.test/mcp", "servers": []string{"AQICAHnotAnId+/=="}})
	source, err := loadDiscord(path, t.Logf)
	if err == nil || source != nil {
		t.Fatalf("source = %v, err = %v", source, err)
	}
	if strings.Contains(err.Error(), "AQICAH") {
		t.Fatalf("the error echoes the value: %v", err)
	}
}

// A short read is served but not kept, and never replaces a whole one.
func TestAShortDiscordReadIsNotHeld(t *testing.T) {
	for name, spoil := range map[string]func(*fakeDiscord, bool){
		"a server failing": func(f *fakeDiscord, on bool) { f.broken.Store(on) },
		"a cut answer":     func(f *fakeDiscord, on bool) { f.cut.Store(on) },
	} {
		fake := &fakeDiscord{}
		source := testDiscord(t, map[string]any{"url": fake.serve(t)})
		spoil(fake, true)
		if _, err := source.channels(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !source.at.IsZero() {
			t.Fatalf("%s: a short read is held as fresh", name)
		}
		spoil(fake, false)
		whole, err := source.channels()
		if err != nil || len(whole) != 3 {
			t.Fatalf("%s: the next ask reads again: %v, %v", name, channelNames(whole), err)
		}
		source.mu.Lock()
		source.at = source.at.Add(-discordFresh)
		source.mu.Unlock()
		spoil(fake, true)
		if kept, err := source.channels(); err != nil || len(kept) != 3 {
			t.Fatalf("%s: the whole list beats a short one: %v, %v", name, channelNames(kept), err)
		}
	}
}

func TestDiscordChannelsIsOfferedOnlyWithAConnectorAndNeedsAPasskey(t *testing.T) {
	d, _ := wsDaemon(t)
	d.local().passkeys, _ = newPasskeyStore("", passkeyRPID, []string{passkeyOrigin})
	bare := pipeClient(t, d, peerStanding{})
	if welcome := nextFrame(t, bare, "welcome"); slices.Contains(welcome.Features, discordChannelsFeature) {
		t.Fatalf("no connector, no feature: %+v", welcome.Features)
	}
	if refusal, err := bare.request(frame{Type: "discord_channels"}); err == nil || refusal.Reason != reasonNotConfigured {
		t.Fatalf("unconfigured: %+v, %v", refusal, err)
	}

	fake := &fakeDiscord{}
	d.discord = testDiscord(t, map[string]any{"url": fake.serve(t)})
	device := pipeClient(t, d, peerStanding{web: true, remote: true})
	if welcome := nextFrame(t, device, "welcome"); !slices.Contains(welcome.Features, discordChannelsFeature) {
		t.Fatalf("welcome: %+v", welcome.Features)
	}
	refusal, err := device.request(frame{Type: "discord_channels"})
	if err == nil || refusal.Reason != reasonPasskeyRequired || fake.calls.Load() != 0 {
		t.Fatalf("a locked device: %+v, %v, %d calls", refusal, err, fake.calls.Load())
	}
}

func TestADiscordConnectorThatIsDownIsUnavailable(t *testing.T) {
	d, _ := wsDaemon(t)
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	d.discord = testDiscord(t, map[string]any{"url": dead.URL})
	client := pipeClient(t, d, peerStanding{})
	nextFrame(t, client, "welcome")
	refusal, err := client.request(frame{Type: "discord_channels", ID: "a"})
	if err == nil || refusal.Reason != reasonUnavailable || refusal.ID != "a" {
		t.Fatalf("down: %+v, %v", refusal, err)
	}
}

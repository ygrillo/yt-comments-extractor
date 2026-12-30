package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const baseAPI = "https://www.googleapis.com/youtube/v3/"

func validID(s string) bool {
	if len(s) != 11 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

type Comment struct {
	ID      string          `json:"id"`
	Snippet json.RawMessage `json:"snippet"`
	Replies []Comment       `json:"replies,omitempty"`
}
type thread struct {
	Snippet struct {
		Top   Comment `json:"topLevelComment"`
		Count int     `json:"totalReplyCount"`
	} `json:"snippet"`
}
type page[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"nextPageToken"`
}
type output struct {
	VideoID     string    `json:"videoId"`
	ExtractedAt time.Time `json:"extractedAt"`
	Comments    []Comment `json:"comments"`
}
type config struct {
	Directory string `json:"directory"`
	APIKey    string `json:"apiKey,omitempty"`
}

func parseVideo(s string) (string, error) {
	s = strings.TrimSpace(s)
	if validID(s) {
		return s, nil
	}
	u, e := url.Parse(s)
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("Invalid YouTube URL")
	}
	host := strings.ToLower(u.Hostname())
	var id string
	switch host {
	case "youtu.be", "www.youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if u.Path == "/watch" {
			id = u.Query().Get("v")
		} else if len(parts) == 2 && (parts[0] == "shorts" || parts[0] == "embed" || parts[0] == "live") {
			id = parts[1]
		}
	}
	if !validID(id) {
		return "", errors.New("Invalid or unsupported YouTube video URL")
	}
	return id, nil
}
func request[T any](ctx context.Context, client *http.Client, base, endpoint string, params url.Values, key string) (page[T], error) {
	var p page[T]
	params.Set("key", key)
	u := base + endpoint + "?" + params.Encode()
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if e != nil {
		return p, e
	}
	resp, e := client.Do(req)
	if e != nil {
		return p, errors.New("Could not connect to YouTube API")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		var body struct {
			Error struct {
				Message string `json:"message"`
				Errors  []struct {
					Reason string `json:"reason"`
				} `json:"errors"`
			} `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body)
		reason := ""
		if len(body.Error.Errors) > 0 {
			reason = body.Error.Errors[0].Reason
		}
		return p, fmt.Errorf("YouTube API error (%d, %s): %s", resp.StatusCode, reason, body.Error.Message)
	}
	e = json.NewDecoder(resp.Body).Decode(&p)
	if e != nil {
		return p, fmt.Errorf("Invalid YouTube API response: %w", e)
	}
	return p, nil
}
func extract(ctx context.Context, client *http.Client, base, id, key string, progress func(int, int)) (output, error) {
	topCount, replyCount := 0, 0
	report := func() {
		if progress != nil {
			progress(topCount, replyCount)
		}
	}
	report()
	out := output{VideoID: id, ExtractedAt: time.Now().UTC(), Comments: []Comment{}}
	token := ""
	for {
		q := url.Values{"part": {"snippet"}, "videoId": {id}, "maxResults": {"100"}, "textFormat": {"plainText"}}
		if token != "" {
			q.Set("pageToken", token)
		}
		p, e := request[thread](ctx, client, base, "commentThreads", q, key)
		if e != nil {
			return output{}, e
		}
		topCount += len(p.Items)
		report()
		for _, t := range p.Items {
			c := t.Snippet.Top
			if t.Snippet.Count > 0 {
				rt := ""
				c.Replies = []Comment{}
				for {
					rq := url.Values{"part": {"snippet"}, "parentId": {c.ID}, "maxResults": {"100"}, "textFormat": {"plainText"}}
					if rt != "" {
						rq.Set("pageToken", rt)
					}
					rp, e := request[Comment](ctx, client, base, "comments", rq, key)
					if e != nil {
						return output{}, e
					}
					c.Replies = append(c.Replies, rp.Items...)
					replyCount += len(rp.Items)
					report()
					if rp.Next == "" {
						break
					}
					rt = rp.Next
				}
			}
			out.Comments = append(out.Comments, c)
		}
		if p.Next == "" {
			break
		}
		token = p.Next
	}
	return out, nil
}
func extractWithProgress(id, key string) (output, error) {
	cmd := exec.Command("zenity", "--progress", "--pulsate", "--auto-close", "--no-cancel", "--title=Extract comments", "--text=Connecting to YouTube...", "--width=500")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return output{}, fmt.Errorf("Could not open progress window: %w", err)
	}
	if err = cmd.Start(); err != nil {
		stdin.Close()
		return output{}, fmt.Errorf("Could not open progress window: %w", err)
	}
	data, err := extract(context.Background(), &http.Client{Timeout: 30 * time.Second}, baseAPI, id, key, func(comments, replies int) {
		_, _ = fmt.Fprintf(stdin, "# Extracting... Comments: %d | Replies: %d\n", comments, replies)
	})
	_, _ = fmt.Fprintln(stdin, "100")
	_ = stdin.Close()
	_ = cmd.Wait()
	return data, err
}
func countReplies(data output) int {
	total := 0
	for _, c := range data.Comments {
		total += len(c.Replies)
	}
	return total
}

const menuScript = `
imports.gi.versions.Gtk = '4.0';
const { Gtk, Gio, GLib } = imports.gi;
const app = new Gtk.Application({application_id: 'io.github.ygrillo.YTCommentsExtractor', flags: Gio.ApplicationFlags.NON_UNIQUE});
app.connect('activate', () => {
 const win = new Gtk.ApplicationWindow({application: app, title: 'YouTube Comments Extractor', default_width: 460, default_height: 360, icon_name: 'io.github.ygrillo.YTCommentsExtractor'});
 win.set_titlebar(new Gtk.HeaderBar({show_title_buttons: true}));
 const box = new Gtk.Box({orientation: Gtk.Orientation.VERTICAL, spacing: 10, margin_top: 20, margin_bottom: 20, margin_start: 20, margin_end: 20});
 box.append(new Gtk.Label({label: 'Choose an action'}));
 const buttons = [];
 for (const action of ['Extract comments', 'Save API key', 'Remove saved API key', 'Choose default output folder', 'Clear default output folder']) {
  const button = new Gtk.Button({label: action}); buttons.push(button);
  button.connect('clicked', () => { for (const b of buttons) b.set_sensitive(false); print(action); });
  box.append(button);
 }
 win.set_child(box);
 const input = new Gio.DataInputStream({base_stream: new Gio.UnixInputStream({fd: 0, close_fd: false})});
 function receive() {
  input.read_line_async(GLib.PRIORITY_DEFAULT, null, (source, result) => {
   try { const [line] = source.read_line_finish(result); if (line === null) { app.quit(); return; } for (const b of buttons) b.set_sensitive(true); receive(); }
   catch (_) { app.quit(); }
  });
 }
 receive(); win.present();
});
app.run([]);
`

func dialog(args ...string) (string, error) {
	b, e := exec.Command("zenity", args...).Output()
	return strings.TrimSpace(string(b)), e
}
func message(kind, msg string) {
	_ = exec.Command("zenity", "--"+kind, "--title=YouTube Comments Extractor", "--text="+msg, "--width=500").Run()
}
func configPath() (string, error) {
	d, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(d, "yt-comments-extractor", "config.json"), nil
}
func loadConfig() config {
	var c config
	p, e := configPath()
	if e == nil {
		b, e := os.ReadFile(p)
		if e == nil {
			_ = json.Unmarshal(b, &c)
		}
	}
	return c
}
func saveConfig(c config) error {
	p, e := configPath()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".config-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), p)
}
func saveOutput(path string, data output) error {
	b, e := json.MarshalIndent(data, "", "  ")
	if e != nil {
		return e
	}
	b = append(b, '\n')
	f, e := os.CreateTemp(filepath.Dir(path), ".yt-comments-*.tmp")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(name, path)
}
func main() {
	if _, e := exec.LookPath("zenity"); e != nil {
		fmt.Fprintln(os.Stderr, "Install zenity to use the graphical interface.")
		os.Exit(1)
	}
	if _, e := exec.LookPath("gjs"); e != nil {
		fmt.Fprintln(os.Stderr, "Install gjs and GTK 4 to use the graphical interface.")
		os.Exit(1)
	}
	c := loadConfig()
	menu := exec.Command("gjs", "-c", menuScript)
	menu.Stderr = os.Stderr
	actions, err := menu.StdoutPipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	ready, err := menu.StdinPipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	if err = menu.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "Could not open main window:", err)
		return
	}
	defer func() { ready.Close(); menu.Wait() }()
	scanner := bufio.NewScanner(actions)
	for {
		if !scanner.Scan() {
			return
		}
		choice := scanner.Text()
		func() {
			defer fmt.Fprintln(ready, "ready")
			switch choice {
			case "Save API key":
				key, err := dialog("--password", "--title=Save API key", "--text=Enter your YouTube Data API key. It will be saved in your user configuration file:")
				if err != nil {
					return
				}
				key = strings.TrimSpace(key)
				if key == "" {
					message("error", "An API key is required.")
					return
				}
				updated := c
				updated.APIKey = key
				if err = saveConfig(updated); err != nil {
					message("error", "Could not save API key: "+err.Error())
				} else {
					c = updated
					message("info", "API key saved.")
				}
			case "Remove saved API key":
				updated := c
				updated.APIKey = ""
				if err := saveConfig(updated); err != nil {
					message("error", "Could not remove API key: "+err.Error())
				} else {
					c = updated
					message("info", "Saved API key removed.")
				}
			case "Choose default output folder":
				d, e := dialog("--file-selection", "--directory", "--title=Choose default output folder")
				if e == nil && d != "" {
					c.Directory = d
					if e = saveConfig(c); e != nil {
						message("error", e.Error())
					} else {
						message("info", "Default output folder: "+d)
					}
				}
			case "Clear default output folder":
				c.Directory = ""
				if e := saveConfig(c); e != nil {
					message("error", e.Error())
				} else {
					message("info", "Default output folder cleared.")
				}
			case "Extract comments":
				link, e := dialog("--entry", "--title=Extract comments", "--text=Paste a YouTube video URL:", "--width=500")
				if e != nil {
					return
				}
				id, e := parseVideo(link)
				if e != nil {
					message("error", e.Error())
					return
				}
				key := c.APIKey
				if key == "" {
					key = strings.TrimSpace(os.Getenv("YOUTUBE_API_KEY"))
				}
				if key == "" {
					key, e = dialog("--password", "--title=YouTube API key", "--text=Enter your YouTube Data API key:")
					if e != nil {
						return
					}
				}
				if key == "" {
					message("error", "An API key is required.")
					return
				}
				data, e := extractWithProgress(id, key)
				if e != nil {
					message("error", e.Error())
					return
				}
				message("info", fmt.Sprintf("Extraction complete.\nComments: %d\nReplies: %d\nTotal: %d", len(data.Comments), countReplies(data), len(data.Comments)+countReplies(data)))
				name := "youtube-comments-" + id + "-" + time.Now().Format("20060102-150405") + ".json"
				path := ""
				if c.Directory != "" {
					path = filepath.Join(c.Directory, name)
					if _, e = os.Stat(path); e == nil {
						message("error", "The output file already exists. Please try again.")
						return
					}
				} else {
					path, e = dialog("--file-selection", "--save", "--confirm-overwrite", "--title=Save comments as JSON", "--filename="+name)
					if e != nil || path == "" {
						return
					}
					if !strings.HasSuffix(strings.ToLower(path), ".json") {
						path += ".json"
						if _, e = os.Stat(path); e == nil {
							message("error", "The .json file already exists. Choose its full name to confirm replacement.")
							return
						}
					}
				}
				if e = saveOutput(path, data); e != nil {
					message("error", "Could not save file: "+e.Error())
					return
				}
				message("info", fmt.Sprintf("Saved to:\n%s\n\nComments: %d\nReplies: %d\nTotal: %d", path, len(data.Comments), countReplies(data), len(data.Comments)+countReplies(data)))
			}
		}()
	}
}

package httpserver

import (
	"encoding/json"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/example/twitch-top-clips/internal/twitch"
	"github.com/example/twitch-top-clips/internal/util"
)

const (
	defaultLimit      = 10
	defaultTimeoutSec = 30
	defaultPeriod     = "30d" // or "all"
	maxLimit          = 50
)

type pageData struct {
	ChannelLogin string
	DisplayName  string
	TimeoutSec   int
	Clips        []twitch.Clip
	ParentHost   string
}

func (d *Deps) handlePlayerPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	channel := strings.TrimSpace(q.Get("channel"))
	if channel == "" {
		http.Error(w, "missing required query parameter: channel", http.StatusBadRequest)
		return
	}

	limit := util.Clamp(util.IntFromQuery(q, "limit", defaultLimit), 1, maxLimit)
	timeoutSec := util.Clamp(util.IntFromQuery(q, "timeout", defaultTimeoutSec), 5, 3600)
	period := q.Get("period")
	if period == "" {
		period = defaultPeriod
	}
	if period != "30d" && period != "all" {
		http.Error(w, "invalid period: must be 30d or all", http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	user, err := d.Twitch.LookupUser(ctx, channel)
	if err != nil {
		http.Error(w, "failed to resolve channel: "+err.Error(), http.StatusBadGateway)
		return
	}

	// Time window
	var start, end *time.Time
	if period == "30d" {
		e := time.Now().UTC()
		s := e.Add(-30 * 24 * time.Hour)
		start, end = &s, &e
	}

	// Fetch, sort, top-N by view count
	clips, err := d.Twitch.FetchClips(ctx, twitch.FetchClipsOpts{
		BroadcasterID: user.ID,
		StartedAt:     start,
		EndedAt:       end,
		First:         limit * 3, // oversample
	})
	if err != nil {
		http.Error(w, "failed to fetch clips: "+err.Error(), http.StatusBadGateway)
		return
	}
	if len(clips) == 0 {
		http.Error(w, "no clips found for channel", http.StatusNotFound)
		return
	}

	sort.Slice(clips, func(i, j int) bool {
		if clips[i].ViewCount == clips[j].ViewCount {
			return clips[i].CreatedAt.After(clips[j].CreatedAt)
		}
		return clips[i].ViewCount > clips[j].ViewCount
	})
	if len(clips) > limit {
		clips = clips[:limit]
	}
	// Guarantee embed URL fallback
	for i := range clips {
		if clips[i].EmbedURL == "" {
			clips[i].EmbedURL = "https://clips.twitch.tv/embed?clip=" + url.QueryEscape(clips[i].ID)
		}
	}

	data := pageData{
		ChannelLogin: user.Login,
		DisplayName:  user.DisplayName,
		TimeoutSec:   timeoutSec,
		Clips:        clips,
		ParentHost:   requestParent(r),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := d.Tmpl.ExecuteTemplate(w, "player.html", data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
	}
}

func (d *Deps) handleClipsAPI(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	channel := strings.TrimSpace(q.Get("channel"))
	if channel == "" {
		http.Error(w, "missing required query parameter: channel", http.StatusBadRequest)
		return
	}
	limit := util.Clamp(util.IntFromQuery(q, "limit", defaultLimit), 1, maxLimit)
	period := q.Get("period")
	if period == "" {
		period = defaultPeriod
	}
	if period != "30d" && period != "all" {
		http.Error(w, "invalid period: must be 30d or all", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	user, err := d.Twitch.LookupUser(ctx, channel)
	if err != nil {
		http.Error(w, "failed to resolve channel: "+err.Error(), http.StatusBadGateway)
		return
	}

	var start, end *time.Time
	if period == "30d" {
		e := time.Now().UTC()
		s := e.Add(-30 * 24 * time.Hour)
		start, end = &s, &e
	}

	clips, err := d.Twitch.FetchClips(ctx, twitch.FetchClipsOpts{
		BroadcasterID: user.ID,
		StartedAt:     start,
		EndedAt:       end,
		First:         limit * 3,
	})
	if err != nil {
		http.Error(w, "failed to fetch clips: "+err.Error(), http.StatusBadGateway)
		return
	}
	if len(clips) == 0 {
		http.Error(w, "no clips found for channel", http.StatusNotFound)
		return
	}

	sort.Slice(clips, func(i, j int) bool {
		if clips[i].ViewCount == clips[j].ViewCount {
			return clips[i].CreatedAt.After(clips[j].CreatedAt)
		}
		return clips[i].ViewCount > clips[j].ViewCount
	})
	if len(clips) > limit {
		clips = clips[:limit]
	}

	type outClip struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		ViewCount int    `json:"view_count"`
		EmbedURL  string `json:"embed_url"`
		URL       string `json:"url"`
	}
	resp := struct {
		Channel string    `json:"channel"`
		Clips   []outClip `json:"clips"`
	}{
		Channel: user.Login,
	}
	for _, c := range clips {
		resp.Clips = append(resp.Clips, outClip{
			ID:        c.ID,
			Title:     c.Title,
			ViewCount: c.ViewCount,
			EmbedURL:  c.EmbedURL,
			URL:       c.URL,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// Helpers

func requestParent(r *http.Request) string {
	host := r.Host
	// Strip port if present
	if h, _, err := net.SplitHostPort(host); err == nil && h != "" {
		host = h
	}
	if host == "" {
		host = "localhost"
	}
	return host
}

// This func exists so template can safely insert JS strings when needed.
var _ = template.FuncMap{"safeJS": func(s string) template.JS { return template.JS(s) }}

// A tiny guard (not strictly needed here, but kept for parity with API handler).
func badGatewayIf(w http.ResponseWriter, cond bool, msg string) bool {
	if cond {
		http.Error(w, msg, http.StatusBadGateway)
		return true
	}
	return false
}

func parseInt(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

func respondErr(w http.ResponseWriter, status int, err error) {
	if err == nil {
		err = errors.New(http.StatusText(status))
	}
	http.Error(w, err.Error(), status)
}

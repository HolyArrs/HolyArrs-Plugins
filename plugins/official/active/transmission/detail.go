package main

// What the Files, Peers and Trackers tabs read, as HolyArrs's own Transmission
// code reads it.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TorrentFile, Peer and Tracker carry the JSON names HolyArrs reads.
type TorrentFile struct {
	Index    int     `json:"index"`
	Name     string  `json:"name"`
	Size     int64   `json:"size"`
	Progress float64 `json:"progress"`
	Priority int     `json:"priority"`
}

type Peer struct {
	Address  string  `json:"address"`
	Client   string  `json:"client"`
	Progress float64 `json:"progress"`
	Speed    int64   `json:"speed"`
	UpSpeed  int64   `json:"up_speed"`
}

type Tracker struct {
	URL       string `json:"url"`
	Tier      int    `json:"tier"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	Seeds     int    `json:"seeds"` // -1 when the tracker has not said
	Peers     int    `json:"peers"`
	NextCheck int64  `json:"next_check"`
	Ref       string `json:"ref,omitempty"`
}

// transmissionDetail is what the Files, Peers and Trackers tabs read of one
// torrent. It is asked for apart from the list, which every poll reads.
type transmissionDetail struct {
	Hash  string `json:"hash_string"`
	Files []struct {
		Name   string `json:"name"`
		Length int64  `json:"length"`
		Done   int64  `json:"bytes_completed"`
	} `json:"files"`
	Stats []struct {
		Wanted   any `json:"wanted"` // true or false, 1 or 0 from some
		Priority int `json:"priority"`
	} `json:"file_stats"`
	Peers []struct {
		Address  string  `json:"address"`
		Port     int     `json:"port"`
		Client   string  `json:"client_name"`
		Progress float64 `json:"progress"`
		Rate     int64   `json:"rate_to_client"`
		UpRate   int64   `json:"rate_to_peer"`
	} `json:"peers"`
	Trackers []transmissionTracker `json:"tracker_stats"`
}

type transmissionTracker struct {
	Announce  string `json:"announce"`
	Tier      int    `json:"tier"`
	State     int    `json:"announce_state"`
	Announced bool   `json:"has_announced"`
	Succeeded bool   `json:"last_announce_succeeded"`
	TimedOut  bool   `json:"last_announce_timed_out"`
	Result    string `json:"last_announce_result"`
	Next      int64  `json:"next_announce_time"`
	Seeds     int    `json:"seeder_count"` // -1 when the tracker has not said
	Peers     int    `json:"leecher_count"`
}

// transmissionWaiting is the announce state of a tracker with a next announce planned.
const transmissionWaiting = 1

func (tr *Transmission) detail(ctx context.Context, id string, fields ...string) (transmissionDetail, error) {
	id = strings.ToLower(id)
	if !validInfoHash(id) {
		return transmissionDetail{}, errBadHash
	}
	var out struct {
		Torrents []transmissionDetail `json:"torrents"`
	}
	if err := tr.call(ctx, "torrent-get", map[string]any{"fields": append([]string{"hashString"}, fields...), "ids": []string{id}}, &out); err != nil {
		return transmissionDetail{}, err
	}
	for _, t := range out.Torrents {
		if strings.EqualFold(t.Hash, id) {
			return t, nil
		}
	}
	return transmissionDetail{}, ErrNotFound
}

// Files lists a torrent's files with their priority; empty until the
// metadata arrives.
func (tr *Transmission) Files(ctx context.Context, id string) ([]TorrentFile, error) {
	t, err := tr.detail(ctx, id, "files", "fileStats")
	if err != nil {
		return nil, err
	}
	out := make([]TorrentFile, 0, len(t.Files))
	for i, f := range t.Files {
		row := TorrentFile{Index: i, Name: f.Name, Size: max(0, f.Length), Progress: 1, Priority: 1}
		if f.Length > 0 {
			row.Progress = max(0, min(1, float64(f.Done)/float64(f.Length)))
		}
		if i < len(t.Stats) {
			switch s := t.Stats[i]; {
			case s.Wanted == false || s.Wanted == 0.0:
				row.Priority = 0
			case s.Priority > 0:
				row.Priority = 6
			case s.Priority < 0:
				row.Priority = -1
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// Peers lists a torrent's connected peers.
func (tr *Transmission) Peers(ctx context.Context, id string) ([]Peer, error) {
	t, err := tr.detail(ctx, id, "peers")
	if err != nil {
		return nil, err
	}
	out := make([]Peer, 0, len(t.Peers))
	for _, p := range t.Peers {
		out = append(out, Peer{Address: net.JoinHostPort(p.Address, strconv.Itoa(p.Port)), Client: p.Client, Progress: p.Progress, Speed: max(0, p.Rate), UpSpeed: max(0, p.UpRate)})
	}
	// Sorted so the list does not reshuffle between reads.
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out, nil
}

// Trackers lists a torrent's trackers. Ref tells two trackers of one site
// apart; nothing here can edit them.
func (tr *Transmission) Trackers(ctx context.Context, id string) ([]Tracker, error) {
	t, err := tr.detail(ctx, id, "trackerStats")
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	out := make([]Tracker, 0, len(t.Trackers))
	for _, s := range t.Trackers {
		row := Tracker{URL: trackerHost(s.Announce), Tier: s.Tier, Status: s.status(), Seeds: max(-1, s.Seeds), Peers: max(-1, s.Peers), Ref: trackerRef(s.Announce)}
		if !s.Succeeded {
			row.Message = redactURLs(s.Result)
		}
		if s.State == transmissionWaiting {
			row.NextCheck = max(0, s.Next-now)
		}
		out = append(out, row)
	}
	return out, nil
}

func (s transmissionTracker) status() string {
	switch {
	case !s.Announced:
		return "not_contacted"
	case s.Succeeded:
		return "working"
	case s.TimedOut:
		return "unreachable"
	}
	return "not_working"
}

// Tracker addresses and messages can carry the owner's passkey.
var (
	urlish     = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s"'<>]+`)
	secretPair = regexp.MustCompile(`(?i)\b(passkey|authkey|torrent_pass|api_?key|apikey|token|pid|uid|key)(\s*[=:]\s*)[^\s&;,"'<>]+`)
	secretPath = regexp.MustCompile(`/[0-9a-fA-F]{24,}`)
)

func trackerHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "tracker"
	}
	return u.Scheme + "://" + u.Host
}

func trackerRef(u string) string {
	h := sha256.Sum256([]byte(u))
	return hex.EncodeToString(h[:8])
}

func redactURLs(msg string) string {
	msg = urlish.ReplaceAllStringFunc(msg, trackerHost)
	msg = secretPair.ReplaceAllString(msg, "$1$2…")
	return secretPath.ReplaceAllString(msg, "/…")
}

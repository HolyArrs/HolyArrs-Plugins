package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const hookPath = "/api/v1/plugin-hooks/downloader"

// hookJob is one piece of work from HolyArrs.
type hookJob struct {
	ID      string          `json:"id"`
	Op      string          `json:"op"`
	Payload json.RawMessage `json:"payload"`
}

// downloader is the Downloader a job is for, as the owner saved it.
type downloader struct {
	ID       int64  `json:"id"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Secret   string `json:"secret"`
	Category string `json:"category"`
	// Categories are all the categories HolyArrs follows, the main one first.
	Categories []string `json:"categories"`
}

// payload holds the fields of every op; each op reads its own.
type payload struct {
	Downloader    *downloader `json:"downloader"`
	Name          string      `json:"name"`
	Category      string      `json:"category"`
	File          []byte      `json:"file"`
	Magnet        string      `json:"magnet"`
	InfoHash      string      `json:"info_hash"`
	SavePath      string      `json:"save_path"`
	Skip          []string    `json:"skip"`
	ReconcileOnly bool        `json:"reconcile_only"`
	ID            string      `json:"id"`
	DeleteFiles   bool        `json:"delete_files"`
	Ratio         *float64    `json:"ratio"`
	Minutes       *int        `json:"minutes"`
}

// Hook answers HolyArrs's downloader jobs. One Hook serves every Downloader
// that names this plugin, with one Transmission client each so their
// sessions stay apart.
type Hook struct {
	Target string
	Token  string
	// App talks to HolyArrs; Client to each Transmission.
	App    *http.Client
	Client *http.Client

	mu      sync.Mutex
	clients map[int64]cached
}

type cached struct {
	key string
	tr  *Transmission
}

// clientFor is the Transmission client for d, made again when the owner
// changed its address, sign-in or category.
func (h *Hook) clientFor(d downloader) *Transmission {
	sum := sha256.Sum256([]byte(d.Secret))
	key := strings.Join(append([]string{d.URL, d.Username, d.Category, string(sum[:])}, d.Categories...), "\x00")
	h.mu.Lock()
	defer h.mu.Unlock()
	if c, ok := h.clients[d.ID]; ok && c.key == key {
		return c.tr
	}
	if h.clients == nil {
		h.clients = map[int64]cached{}
	}
	tr := NewTransmission(d.URL, d.Username, d.Secret, d.Category, h.Client)
	for _, c := range d.Categories {
		if !sameCategory(c, d.Category) {
			tr.others = append(tr.others, c)
		}
	}
	h.clients[d.ID] = cached{key, tr}
	return tr
}

// Handle runs one job and gives back its answer data.
func (h *Hook) Handle(ctx context.Context, op string, raw json.RawMessage) (any, error) {
	var p payload
	if len(raw) > 0 && json.Unmarshal(raw, &p) != nil {
		return nil, errors.New("the job could not be read")
	}
	if p.Downloader == nil || p.Downloader.URL == "" {
		return nil, errors.New("this plugin serves a Transmission Downloader, and the job named none")
	}
	tr := h.clientFor(*p.Downloader)
	switch op {
	case "health":
		v, err := tr.Health(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]string{"version": v}, nil
	case "add":
		r := AddRequest{Name: p.Name, Category: p.Category, SavePath: p.SavePath, InfoHash: p.InfoHash, File: p.File, Magnet: p.Magnet, ReconcileOnly: p.ReconcileOnly, Skip: map[string]bool{}}
		if r.ReconcileOnly {
			r.File, r.Magnet = nil, ""
		}
		for _, id := range p.Skip {
			r.Skip[strings.ToLower(id)] = true
		}
		id, err := tr.Add(ctx, r)
		if err != nil {
			return nil, err
		}
		return map[string]string{"id": id}, nil
	case "list":
		return tr.List(ctx, p.Category)
	case "list_all":
		return tr.ListAll(ctx)
	case "get":
		return tr.Get(ctx, p.ID)
	case "remove":
		return nil, tr.Remove(ctx, p.ID, p.DeleteFiles)
	case "seed_goal":
		return nil, tr.SetSeedGoal(ctx, p.ID, p.Ratio, p.Minutes)
	case "files":
		return tr.Files(ctx, p.ID)
	case "peers":
		return tr.Peers(ctx, p.ID)
	case "trackers":
		return tr.Trackers(ctx, p.ID)
	case "pause":
		return nil, tr.Pause(ctx, p.ID)
	case "resume":
		return nil, tr.Resume(ctx, p.ID)
	}
	return nil, fmt.Errorf("%q is not supported", op)
}

// Run polls HolyArrs for jobs until ctx ends. Each job runs on its own, up
// to a few at once, so one slow Transmission doesn't hold the others.
func (h *Hook) Run(ctx context.Context) {
	slots := make(chan struct{}, 8)
	var wg sync.WaitGroup
	defer wg.Wait()
	wait := time.Second
	for ctx.Err() == nil {
		// The slot comes first: a job taken and then kept waiting could run after
		// HolyArrs has given up on it.
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		j, err := h.next(ctx)
		if err != nil || j == nil {
			<-slots
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("asking HolyArrs for work: %v; trying again in %v", err, wait)
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(2*wait, time.Minute)
			continue
		}
		wait = time.Second
		if j == nil {
			continue
		}
		wg.Add(1)
		go func(j hookJob) {
			defer wg.Done()
			defer func() { <-slots }()
			h.serve(ctx, j)
		}(*j)
	}
}

func (h *Hook) serve(ctx context.Context, j hookJob) {
	jctx, cancel := context.WithTimeout(ctx, 28*time.Second)
	defer cancel()
	data, err := h.Handle(jctx, j.Op, j.Payload)
	answer := map[string]any{"job": j.ID}
	if err != nil {
		msg := scrub(err.Error(), secretOf(j.Payload))
		answer["error"] = msg
		log.Printf("%s: %s", j.Op, msg)
	} else if data != nil {
		answer["data"] = data
	}
	if err := h.post(ctx, answer); err != nil && ctx.Err() == nil {
		log.Printf("%s: the answer did not reach HolyArrs: %v", j.Op, err)
	}
}

// next waits for one job; nil means none came in time.
func (h *Hook) next(ctx context.Context) (*hookJob, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.Target+hookPath, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+h.Token)
	resp, err := h.App.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
		var j hookJob
		if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&j); err != nil || j.ID == "" {
			return nil, errors.New("HolyArrs sent a job that could not be read")
		}
		return &j, nil
	}
	return nil, fmt.Errorf("HolyArrs answered HTTP %d (is the plugin allowed to act as a download client?)", resp.StatusCode)
}

func (h *Hook) post(ctx context.Context, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.Target+hookPath, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+h.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.App.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func secretOf(raw json.RawMessage) string {
	var p struct {
		Downloader struct {
			Secret string `json:"secret"`
		} `json:"downloader"`
	}
	_ = json.Unmarshal(raw, &p)
	return p.Downloader.Secret
}

// scrub takes the Downloader's password out of a message, in case any
// layer below ever echoes it.
func scrub(msg, secret string) string {
	if secret == "" {
		return msg
	}
	return strings.ReplaceAll(msg, secret, "[hidden]")
}

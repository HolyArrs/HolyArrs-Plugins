package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeHolyArrs hands out queued jobs on GET and keeps the answers to POST,
// as HolyArrs's plugin-hooks routes do.
type fakeHolyArrs struct {
	mu      sync.Mutex
	jobs    []hookJob
	answers map[string]map[string]json.RawMessage
	done    chan struct{}
	want    int
}

func (f *fakeHolyArrs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != hookPath || r.Header.Get("Authorization") != "Bearer plugin-token" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.Method {
	case http.MethodGet:
		if len(f.jobs) == 0 {
			f.mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			f.mu.Lock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		j := f.jobs[0]
		f.jobs = f.jobs[1:]
		_ = json.NewEncoder(w).Encode(j)
	case http.MethodPost:
		var a map[string]json.RawMessage
		if json.NewDecoder(r.Body).Decode(&a) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var id string
		_ = json.Unmarshal(a["job"], &id)
		f.answers[id] = a
		w.WriteHeader(http.StatusNoContent)
		if len(f.answers) == f.want {
			close(f.done)
		}
	}
}

// run serves jobs one after another, each waiting for the one before, and
// gives back every answer by job id.
func run(t *testing.T, h *Hook, jobs ...hookJob) map[string]map[string]json.RawMessage {
	t.Helper()
	out := map[string]map[string]json.RawMessage{}
	for _, j := range jobs {
		f := &fakeHolyArrs{jobs: []hookJob{j}, answers: map[string]map[string]json.RawMessage{}, done: make(chan struct{}), want: 1}
		app := httptest.NewServer(f)
		h.Target, h.Token, h.App = app.URL, "plugin-token", app.Client()
		ctx, cancel := context.WithCancel(context.Background())
		stopped := make(chan struct{})
		go func() { h.Run(ctx); close(stopped) }()
		select {
		case <-f.done:
		case <-time.After(5 * time.Second):
			t.Fatalf("no answer to %s", j.Op)
		}
		cancel()
		<-stopped
		app.Close()
		out[j.ID] = f.answers[j.ID]
	}
	return out
}

func job(id, op string, d *downloader, fields map[string]any) hookJob {
	p := map[string]any{}
	for k, v := range fields {
		p[k] = v
	}
	if d != nil {
		p["downloader"] = d
	}
	b, _ := json.Marshal(p)
	return hookJob{ID: id, Op: op, Payload: b}
}

// holyarrsJob holds the names of HolyArrs's downloads.Job fields that the
// plugin fills. Decoding with unknown fields refused proves every key the
// plugin sends lands in a HolyArrs field.
type holyarrsJob struct {
	ID, Name, Category, SavePath string
	Tags                         []string
	Size                         int64
	Progress                     float64
	Speed, UpSpeed               int64
	Seeds, Peers                 int
	ETA                          int64
	State, Detail                string
	Files                        []struct {
		Name     string  `json:"name"`
		Size     int64   `json:"size"`
		Progress float64 `json:"progress"`
		Priority int     `json:"priority"`
	}
}

func TestHookServesATransmissionDownloader(t *testing.T) {
	f, base := newFake(t, true)
	d := &downloader{ID: 3, URL: base, Username: user, Secret: password, Category: "holyarrs"}
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	h := &Hook{}
	got := run(t, h,
		job("1", "health", d, nil),
		job("2", "add", d, map[string]any{"name": "Owned fixture", "category": "holyarrs", "magnet": "magnet:?xt=urn:btih:" + hash, "info_hash": hash, "save_path": "/downloads", "skip": []string{}}),
		job("3", "list", d, map[string]any{"category": "holyarrs"}),
		job("4", "get", d, map[string]any{"id": hash}),
		job("5", "pause", d, map[string]any{"id": hash}),
		job("6", "resume", d, map[string]any{"id": hash}),
		job("7", "add", d, map[string]any{"category": "holyarrs", "info_hash": hash, "reconcile_only": true}),
		job("8", "remove", d, map[string]any{"id": hash, "delete_files": false}),
		job("9", "add", d, map[string]any{"category": "holyarrs", "info_hash": hash, "reconcile_only": true}),
		job("10", "get", d, map[string]any{"id": strings.Repeat("0", 40)}),
		job("11", "health", &downloader{ID: 3, URL: base, Username: user, Secret: "wrong-" + password, Category: "holyarrs"}, nil),
		job("12", "health", nil, nil),
		job("13", "speed_limit", d, nil),
	)
	data := func(id string, v any) {
		t.Helper()
		if e := got[id]["error"]; e != nil {
			t.Fatalf("job %s: error %s", id, e)
		}
		dec := json.NewDecoder(bytes.NewReader(got[id]["data"]))
		dec.DisallowUnknownFields()
		if err := dec.Decode(v); err != nil {
			t.Fatalf("job %s: %s: %v", id, got[id]["data"], err)
		}
	}
	errText := func(id string) string {
		var s string
		_ = json.Unmarshal(got[id]["error"], &s)
		return s
	}
	var health struct{ Version string }
	if data("1", &health); health.Version != "4.1.3" {
		t.Fatalf("health = %+v", health)
	}
	var added struct{ ID string }
	if data("2", &added); added.ID != hash {
		t.Fatalf("add = %+v", added)
	}
	var list []holyarrsJob
	if data("3", &list); len(list) != 1 || list[0].ID != hash || list[0].Detail != "4" || list[0].Category != "holyarrs" {
		t.Fatalf("list = %+v", list)
	}
	var one holyarrsJob
	if data("4", &one); one.ID != hash || one.State != StateDownloading || one.SavePath != "/downloads" {
		t.Fatalf("get = %+v", one)
	}
	for _, id := range []string{"5", "6", "8"} {
		if got[id]["error"] != nil {
			t.Fatalf("job %s: %s", id, got[id]["error"])
		}
	}
	var found, gone struct{ ID string }
	if data("7", &found); found.ID != hash {
		t.Fatalf("lookup = %+v", found)
	}
	if data("9", &gone); gone.ID != "" {
		t.Fatalf("lookup after remove = %+v", gone)
	}
	if !strings.Contains(errText("10"), "not found") {
		t.Fatalf("unknown get: %q", errText("10"))
	}
	if !strings.Contains(errText("11"), "sign-in") {
		t.Fatalf("wrong password: %q", errText("11"))
	}
	if !strings.Contains(errText("12"), "named none") || !strings.Contains(errText("13"), "not supported") {
		t.Fatalf("errors: %q %q", errText("12"), errText("13"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.adds != 1 || f.deleteFiles || len(f.stopped) != 1 || len(f.started) != 1 {
		t.Fatalf("adds %d delete %v stopped %v started %v", f.adds, f.deleteFiles, f.stopped, f.started)
	}
	// One Transmission session for every job of the same Downloader.
	if f.challenges != 1 {
		t.Fatalf("session challenges = %d, want 1", f.challenges)
	}
	for _, a := range got {
		for _, v := range a {
			if strings.Contains(string(v), password) {
				t.Fatalf("an answer carries the password: %s", v)
			}
		}
	}
	if strings.Contains(logs.String(), password) {
		t.Fatalf("the log carries the password: %s", logs.String())
	}
}

func TestHookBacksOffWhenRefused(t *testing.T) {
	var calls int
	var mu sync.Mutex
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.WriteHeader(http.StatusForbidden)
	}))
	defer app.Close()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	(&Hook{Target: app.URL, Token: "plugin-token", App: app.Client()}).Run(ctx)
	mu.Lock()
	defer mu.Unlock()
	if calls < 1 || calls > 2 {
		t.Fatalf("asked %d times in 1.5 seconds; want a pause between tries", calls)
	}
	if strings.Contains(logs.String(), "plugin-token") {
		t.Fatal("the log carries the plugin token")
	}
}

func TestScrubHidesTheSecret(t *testing.T) {
	if got := scrub("Post http://me:hunter2@host/rpc: refused", "hunter2"); strings.Contains(got, "hunter2") {
		t.Fatal(got)
	}
	if got := scrub("plain", ""); got != "plain" {
		t.Fatal(got)
	}
}

// HolyArrs asks for every torrent before it deletes files, so another app's
// torrent on the same files, or one with no label, must be in the answer.
func TestHookListsEveryTorrent(t *testing.T) {
	f, base := newFake(t, true)
	mine, other, bare := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	for id, labels := range map[string][]string{mine: {"holyarrs"}, other: {"other-app"}, bare: {}} {
		f.items[id] = map[string]any{"hash_string": id, "name": "Same files", "labels": labels, "download_dir": "/downloads", "status": 6}
	}
	d := &downloader{ID: 3, URL: base, Username: user, Secret: password, Category: "holyarrs"}
	got := run(t, &Hook{}, job("1", "list_all", d, nil), job("2", "list", d, map[string]any{"category": "holyarrs"}))
	var all, own []holyarrsJob
	if err := json.Unmarshal(got["1"]["data"], &all); err != nil {
		t.Fatalf("list_all: %s %v", got["1"]["error"], err)
	}
	if err := json.Unmarshal(got["2"]["data"], &own); err != nil || len(own) != 1 || own[0].ID != mine {
		t.Fatalf("list = %+v %v", own, err)
	}
	seen := map[string]string{}
	for _, j := range all {
		if j.Name != "Same files" || j.SavePath != "/downloads" {
			t.Fatalf("no telling where its files are: %+v", j)
		}
		seen[j.ID] = j.Category
	}
	if _, ok := seen[bare]; !ok || len(all) != 3 || seen[mine] != "holyarrs" || seen[other] != "other-app" || seen[bare] != "" {
		t.Fatalf("list_all = %+v", all)
	}
}

// HolyArrs never gives up on a stalled torrent labelled holyarrs-keep, and
// reads that from Tags, so every answer with torrents must carry the other labels.
func TestHookSendsTheOtherLabelsAsTags(t *testing.T) {
	f, base := newFake(t, true)
	f.items[hash] = map[string]any{"hash_string": hash, "name": "Kept", "labels": []string{"holyarrs", "holyarrs-keep"}, "download_dir": "/downloads", "status": 6}
	d := &downloader{ID: 3, URL: base, Username: user, Secret: password, Category: "holyarrs"}
	got := run(t, &Hook{}, job("1", "list", d, map[string]any{"category": "holyarrs"}), job("2", "list_all", d, nil), job("3", "get", d, map[string]any{"id": hash}))
	var list, all []holyarrsJob
	var one holyarrsJob
	_ = json.Unmarshal(got["1"]["data"], &list)
	_ = json.Unmarshal(got["2"]["data"], &all)
	_ = json.Unmarshal(got["3"]["data"], &one)
	for _, j := range append(append(list, all...), one) {
		if j.Category != "holyarrs" || len(j.Tags) != 1 || j.Tags[0] != "holyarrs-keep" {
			t.Fatalf("job = %+v", j)
		}
	}
	if len(list) != 1 || len(all) != 1 {
		t.Fatalf("list %+v list_all %+v", list, all)
	}
}

func TestHookSetsTheSeedGoal(t *testing.T) {
	f, base := newFake(t, true)
	f.items[hash] = map[string]any{"hash_string": hash, "labels": []string{"holyarrs"}}
	d := &downloader{ID: 3, URL: base, Username: user, Secret: password, Category: "holyarrs"}
	got := run(t, &Hook{}, job("1", "seed_goal", d, map[string]any{"id": hash, "ratio": 2, "minutes": 60}))
	if got["1"]["error"] != nil || len(f.goals) != 1 || f.goals[0]["seed_ratio_limit"] != 2.0 || f.goals[0]["seed_idle_limit"] != 60.0 {
		t.Fatalf("error %s goals %v", got["1"]["error"], f.goals)
	}
}

// With every slot busy no job is taken from HolyArrs: one that waits inside the
// plugin could remove files long after HolyArrs gave up on it.
func TestHookTakesNoJobItCannotStart(t *testing.T) {
	free := make(chan struct{})
	tr := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-free }))
	defer tr.Close()
	var taken atomic.Int32
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			n := taken.Add(1)
			_ = json.NewEncoder(w).Encode(job(strconv.Itoa(int(n)), "health", &downloader{ID: 1, URL: tr.URL}, nil))
		}
	}))
	defer app.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { (&Hook{Target: app.URL, App: app.Client()}).Run(ctx); close(done) }()
	time.Sleep(500 * time.Millisecond)
	if n := taken.Load(); n != 8 {
		t.Errorf("%d jobs taken with 8 slots", n)
	}
	cancel()
	close(free)
	<-done
}

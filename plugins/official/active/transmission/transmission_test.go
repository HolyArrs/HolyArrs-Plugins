package main

import (
	"context"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	hash     = "a7c04066a7c04066a7c04066a7c04066a7c04066"
	user     = "task"
	password = "<transmission-test-password>"
)

// fakeTransmission answers Transmission RPC in the legacy or modern shape,
// with a session challenge and basic auth like the real one.
type fakeTransmission struct {
	mu               sync.Mutex
	token            string
	modern           bool
	adds, challenges int
	items            map[string]map[string]any
	alwaysChallenge  bool
	deleteFiles      bool
	requestedFields  []string
	bothAddResults   bool
	invalidAdded     bool
	invalidDuplicate bool
	malformedAdd     bool
	omitAddMutation  bool
	addLabel         string
	lastAdd          map[string]any
	stopped, started []string
	goals            []map[string]any
}

func (f *fakeTransmission) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, p, ok := r.BasicAuth(); !ok || u != user || p != password {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.URL.Path != "/transmission/rpc" {
		http.NotFound(w, r)
		return
	}
	if f.alwaysChallenge || r.Header.Get("X-Transmission-Session-Id") != f.token {
		f.challenges++
		w.Header().Set("X-Transmission-Session-Id", f.token)
		if f.modern {
			w.Header().Set("X-Transmission-Rpc-Version", "6.0.0")
		}
		w.WriteHeader(http.StatusConflict)
		return
	}
	var call struct {
		JSONRPC   string         `json:"jsonrpc"`
		Method    string         `json:"method"`
		Arguments map[string]any `json:"arguments"`
		Params    map[string]any `json:"params"`
		ID        int            `json:"id"`
		Tag       int            `json:"tag"`
	}
	if json.NewDecoder(r.Body).Decode(&call) != nil {
		w.WriteHeader(400)
		return
	}
	a, method := call.Arguments, call.Method
	if f.modern {
		if call.JSONRPC != "2.0" || call.Params == nil {
			w.WriteHeader(400)
			return
		}
		a = call.Params
	} else {
		method = strings.ReplaceAll(method, "-", "_")
	}
	key := func(modern, old string) string {
		if f.modern {
			return modern
		}
		return old
	}
	answer := func(v any) {
		if f.modern {
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": call.ID, "result": v})
		} else {
			_ = json.NewEncoder(w).Encode(map[string]any{"tag": call.Tag, "result": "success", "arguments": v})
		}
	}
	ids := func() (out []string) {
		list, _ := a["ids"].([]any)
		for _, id := range list {
			out = append(out, id.(string))
		}
		return out
	}
	switch method {
	case "session_get":
		answer(map[string]any{"version": "4.1.3", key("rpc_version", "rpc-version"): 18})
	case "torrent_get":
		f.requestedFields = nil
		if fields, ok := a["fields"].([]any); ok {
			for _, field := range fields {
				if value, ok := field.(string); ok {
					f.requestedFields = append(f.requestedFields, value)
				}
			}
		}
		out := []any{}
		want := ids()
		for id, item := range f.items {
			if len(want) > 0 && want[0] != id {
				continue
			}
			out = append(out, item)
		}
		answer(map[string]any{"torrents": out})
	case "torrent_add":
		f.adds++
		f.lastAdd = a
		kind := key("torrent_added", "torrent-added")
		if f.items[hash] != nil {
			kind = key("torrent_duplicate", "torrent-duplicate")
		} else if !f.omitAddMutation {
			f.items[hash] = map[string]any{key("hash_string", "hashString"): hash, "name": "Owned fixture", "labels": a["labels"], key("download_dir", "downloadDir"): a[key("download_dir", "download-dir")], "status": 4, key("percent_done", "percentDone"): 0.5, key("total_size", "totalSize"): 100, key("left_until_done", "leftUntilDone"): 50}
			if f.addLabel != "" {
				f.items[hash]["labels"] = []string{f.addLabel}
			}
		}
		if f.malformedAdd {
			_, _ = w.Write([]byte("{"))
			return
		}
		result := map[string]any{kind: map[string]any{key("hash_string", "hashString"): hash, "id": 1, "name": "Owned fixture"}}
		if f.bothAddResults {
			addedHash, duplicateHash := hash, hash
			if f.invalidAdded {
				addedHash = ""
			}
			if f.invalidDuplicate {
				duplicateHash = ""
			}
			result[key("torrent_added", "torrent-added")] = map[string]any{key("hash_string", "hashString"): addedHash, "id": 1, "name": "Owned fixture"}
			result[key("torrent_duplicate", "torrent-duplicate")] = map[string]any{key("hash_string", "hashString"): duplicateHash, "id": 1, "name": "Owned fixture"}
		}
		answer(result)
	case "torrent_remove":
		for _, id := range ids() {
			delete(f.items, id)
		}
		f.deleteFiles, _ = a[key("delete_local_data", "delete-local-data")].(bool)
		answer(map[string]any{})
	case "torrent_set":
		f.goals = append(f.goals, a)
		answer(map[string]any{})
	case "torrent_stop":
		f.stopped = append(f.stopped, ids()...)
		answer(map[string]any{})
	case "torrent_start":
		f.started = append(f.started, ids()...)
		answer(map[string]any{})
	default:
		w.WriteHeader(400)
	}
}

func (f *fakeTransmission) key(name string) string {
	if f.modern {
		return name
	}
	return map[string]string{"bytes_completed": "bytesCompleted", "error_string": "errorString", "percent_done": "percentDone",
		"metadata_percent_complete": "metadataPercentComplete", "left_until_done": "leftUntilDone", "recheck_progress": "recheckProgress", "file_stats": "fileStats"}[name]
}

func newFake(t *testing.T, modern bool) (*fakeTransmission, string) {
	t.Helper()
	f := &fakeTransmission{token: "<owned-session>", modern: modern, items: map[string]map[string]any{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func owned() AddRequest {
	return AddRequest{Magnet: "magnet:?xt=urn:btih:" + hash, Name: "Owned fixture", Category: "holyarrs", SavePath: "/downloads", InfoHash: hash}
}

// TestTransmissionConformance is HolyArrs's Downloader conformance run, the
// same checks every built-in client passes.
func TestTransmissionConformance(t *testing.T) {
	for _, modern := range []bool{false, true} {
		t.Run(strconv.FormatBool(modern), func(t *testing.T) {
			ctx := context.Background()
			f, base := newFake(t, modern)
			e := NewTransmission(base, user, password, "", nil)
			var errs []error
			keep := func(err error) error {
				if err != nil {
					errs = append(errs, err)
				}
				return err
			}
			if v, err := e.Health(ctx); err != nil || v == "" {
				t.Fatalf("health: %q %v", v, err)
			}
			if _, err := NewTransmission(base, user, "wrong", "", nil).Health(ctx); !errors.Is(keep(err), ErrAuth) {
				t.Errorf("wrong password: want ErrAuth, got %v", err)
			}
			closed := httptest.NewServer(http.NotFoundHandler())
			gone := closed.URL
			closed.Close()
			if _, err := NewTransmission(gone, user, password, "", nil).Health(ctx); keep(err) == nil || errors.Is(err, ErrAuth) {
				t.Errorf("unreachable app: want a plain error, got %v", err)
			}
			release := make(chan struct{})
			hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				select {
				case <-r.Context().Done():
				case <-release:
				}
			}))
			t.Cleanup(hung.Close)
			t.Cleanup(func() { close(release) })
			tctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
			start := time.Now()
			_, err := NewTransmission(hung.URL, user, password, "", nil).Health(tctx)
			cancel()
			if keep(err) == nil || time.Since(start) > 3*time.Second {
				t.Errorf("hung app: %v after %v", err, time.Since(start))
			}

			send := func() (string, error) {
				if j, err := e.Get(ctx, hash); err == nil {
					return j.ID, nil
				}
				return e.Add(ctx, owned())
			}
			id, err := send()
			if err != nil || id != hash {
				t.Fatalf("add: %q %v", id, err)
			}
			f.mu.Lock()
			f.items[hash]["files"] = []any{map[string]any{"name": "owned.bin", "length": 100, f.key("bytes_completed"): 50}}
			f.mu.Unlock()
			if again, err := send(); err != nil || again != id || f.adds != 1 {
				t.Errorf("second add: %q %v, %d adds (want the same id and 1)", again, err, f.adds)
			}
			jobs, err := e.List(ctx, "holyarrs")
			if err != nil || len(jobs) != 1 || jobs[0].ID != id || jobs[0].Category != "holyarrs" {
				t.Fatalf("list: %+v %v", jobs, err)
			}
			if other, err := e.List(ctx, "not-holyarrs"); err != nil || len(other) != 0 {
				t.Errorf("list another category: %+v %v", other, err)
			}
			j, err := e.Get(ctx, id)
			if err != nil || j.ID != id || len(j.Files) != 1 || j.Files[0].Progress != 0.5 || j.Files[0].Name != "owned.bin" {
				t.Fatalf("get: %+v %v", j, err)
			}
			if _, err := e.Get(ctx, strings.Repeat("0", 40)); !errors.Is(err, ErrNotFound) {
				t.Errorf("get unknown: want ErrNotFound, got %v", err)
			}
			for word, want := range map[string]string{"0": StatePaused, "1": StateQueued, "2": StateQueued, "3": StateQueued, "4": StateDownloading, "99": StateDownloading, "error": StatePaused} {
				f.mu.Lock()
				s, _ := strconv.Atoi(word)
				f.items[hash]["status"], f.items[hash]["error"] = s, 0
				if word == "error" {
					f.items[hash]["error"] = 3
				}
				f.mu.Unlock()
				j, err := e.Get(ctx, id)
				if err != nil || j.State != want || j.Detail == "" {
					t.Errorf("status %q: got %q %q %v, want %q", word, j.State, j.Detail, err, want)
				}
			}
			if err := e.Remove(ctx, id, true); err != nil {
				t.Errorf("remove: %v", err)
			}
			if err := e.Remove(ctx, strings.Repeat("0", 40), false); err != nil && !errors.Is(err, ErrNotFound) {
				t.Errorf("remove unknown: %v", err)
			}
			for _, err := range errs {
				if strings.Contains(err.Error(), password) {
					t.Errorf("an error carries the password: %v", err)
				}
			}
		})
	}
}

// TestTransmissionDetailIsTheStatusNumber pins what HolyArrs reads to tell a
// torrent Transmission stopped after seeding: Detail is the status as text.
func TestTransmissionDetailIsTheStatusNumber(t *testing.T) {
	for status, want := range map[int]string{0: "0", 5: "5", 6: "6"} {
		j := torrent{Hash: strings.ToUpper(hash), Status: status, Progress: 1, Metadata: 1, Dir: "/downloads"}.job("holyarrs")
		if j.Detail != want || j.State != StateFinished || j.ID != hash {
			t.Errorf("status %d: %+v", status, j)
		}
	}
}

func TestTransmissionRefreshAndBoundedHandshake(t *testing.T) {
	f, base := newFake(t, true)
	e := NewTransmission(base, user, password, "", nil)
	if _, err := e.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.token = "<new-session>"
	f.mu.Unlock()
	if _, err := e.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	n := f.challenges
	f.alwaysChallenge = true
	f.mu.Unlock()
	if _, err := e.Health(context.Background()); err == nil || errors.Is(err, ErrAuth) {
		t.Fatalf("repeated 409: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.challenges-n != 2 {
		t.Fatalf("unbounded challenge retry: %d", f.challenges-n)
	}
}

func TestTransmissionDoesNotAdoptForeignCategoryOrBroadSelectors(t *testing.T) {
	f, base := newFake(t, true)
	e := NewTransmission(base, user, password, "", nil)
	if _, err := e.Add(context.Background(), owned()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.items[hash]["labels"] = []string{"personal"}
	f.mu.Unlock()
	if _, err := e.Add(context.Background(), owned()); err == nil {
		t.Fatal("adopted another category's torrent")
	}
	for _, id := range []string{"", "all", hash + "|" + hash, "1"} {
		if err := e.Remove(context.Background(), id, true); err == nil {
			t.Fatalf("remove accepted selector %q", id)
		}
		if err := e.Pause(context.Background(), id); err == nil {
			t.Fatalf("pause accepted selector %q", id)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.items) != 1 || len(f.stopped) != 0 {
		t.Fatal("touched another torrent")
	}
}

func TestTransmissionPauseAndResumeOnlyItsOwn(t *testing.T) {
	f, base := newFake(t, false)
	e := NewTransmission(base, user, password, "holyarrs", nil)
	if _, err := e.Add(context.Background(), owned()); err != nil {
		t.Fatal(err)
	}
	if err := e.Pause(context.Background(), strings.ToUpper(hash)); err != nil {
		t.Fatal(err)
	}
	if err := e.Resume(context.Background(), hash); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.items[hash]["labels"] = []string{"personal"}
	f.mu.Unlock()
	if err := e.Pause(context.Background(), hash); err == nil {
		t.Fatal("paused another category's torrent")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.stopped, []string{hash}) || !slices.Equal(f.started, []string{hash}) {
		t.Fatalf("stopped %v started %v", f.stopped, f.started)
	}
}

func TestTransmissionRemovalKeepsPayloadUnlessRequested(t *testing.T) {
	f, base := newFake(t, true)
	e := NewTransmission(base, user, password, "", nil)
	id, err := e.Add(context.Background(), owned())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Remove(context.Background(), id, false); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deleteFiles {
		t.Fatal("requested payload deletion")
	}
}

func TestTransmissionCompletionAndLabels(t *testing.T) {
	for _, modern := range []bool{false, true} {
		f, base := newFake(t, modern)
		e := NewTransmission(base, user, password, "", nil)
		id, err := e.Add(context.Background(), owned())
		if err != nil {
			t.Fatal(err)
		}
		e.category = "holyarrs"
		for _, tc := range []struct {
			status   int
			metadata float64
			left     int64
			recheck  float64
			want     string
		}{{6, 1, 0, 0, StateFinished}, {0, 1, 0, 1, StateFinished}, {5, 1, 0, 1, StateFinished}, {2, 1, 0, 0, StateQueued}, {1, 1, 0, 0, StateQueued}, {4, 1, 0, 0, StateDownloading}, {6, 0, 0, 0, StateDownloading}, {6, 1, 1, 0, StateDownloading}, {5, 1, 0, .5, StateDownloading}, {6, 1, 0, .5, StateDownloading}} {
			f.mu.Lock()
			item := f.items[id]
			item["labels"] = []string{"other", "holyarrs"}
			item["status"] = tc.status
			item[f.key("percent_done")] = 1
			item[f.key("metadata_percent_complete")] = tc.metadata
			item[f.key("left_until_done")] = tc.left
			item[f.key("recheck_progress")] = tc.recheck
			f.mu.Unlock()
			j, err := e.Get(context.Background(), id)
			if err != nil || j.State != tc.want || j.Category != "holyarrs" || !slices.Equal(j.Tags, []string{"other"}) {
				t.Fatalf("%+v: got %+v %v", tc, j, err)
			}
		}
		f.mu.Lock()
		f.items[id]["error"] = 3
		f.items[id][f.key("error_string")] = "disk full\n" + strings.Repeat("x", 300)
		f.mu.Unlock()
		j, err := e.Get(context.Background(), id)
		if err != nil || j.State != StatePaused || !strings.Contains(j.Detail, "error 3: disk full") || strings.Contains(j.Detail, "\n") || len(j.Detail) > 200 {
			t.Fatalf("error detail = %+v, %v", j, err)
		}
		f.mu.Lock()
		if !slices.Contains(f.requestedFields, f.key("error_string")) {
			f.mu.Unlock()
			t.Fatalf("torrent_get fields = %v", f.requestedFields)
		}
		f.items[id]["labels"] = []string{"personal"}
		f.mu.Unlock()
		if err := e.Remove(context.Background(), id, true); err == nil {
			t.Fatal("removed foreign category")
		}
	}
}

func TestTransmissionRejectsWrongResponseEnvelope(t *testing.T) {
	for _, tc := range []struct {
		name   string
		modern bool
		body   string
	}{
		{"modern missing id", true, `{"jsonrpc":"2.0","result":{}}`},
		{"modern wrong id", true, `{"jsonrpc":"2.0","id":2,"result":{}}`},
		{"modern missing jsonrpc", true, `{"id":1,"result":{}}`},
		{"modern wrong jsonrpc", true, `{"jsonrpc":"1.0","id":1,"result":{}}`},
		{"modern receives legacy", true, `{"tag":1,"result":"success","arguments":{}}`},
		{"modern mixed legacy fields", true, `{"jsonrpc":"2.0","id":1,"tag":1,"result":{}}`},
		{"modern non-object result", true, `{"jsonrpc":"2.0","id":1,"result":"success"}`},
		{"modern result and error", true, `{"jsonrpc":"2.0","id":1,"result":{},"error":{"code":1,"message":"no"}}`},
		{"modern malformed error", true, `{"jsonrpc":"2.0","id":1,"error":{"message":"no code"}}`},
		{"legacy missing tag", false, `{"result":"success","arguments":{}}`},
		{"legacy wrong tag", false, `{"tag":2,"result":"success","arguments":{}}`},
		{"legacy missing arguments", false, `{"tag":1,"result":"success"}`},
		{"legacy receives modern", false, `{"jsonrpc":"2.0","id":1,"result":{}}`},
		{"legacy mixed modern fields", false, `{"id":1,"tag":1,"result":"success","arguments":{}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer s.Close()
			tr := NewTransmission(s.URL, "", "", "", nil)
			tr.session, tr.modern = "owned", tc.modern
			var out map[string]any
			if err := tr.call(context.Background(), "session-get", nil, &out); err == nil {
				t.Fatal("accepted invalid response envelope")
			}
		})
	}
}

func TestTransmissionRejectsAmbiguousAddIdentity(t *testing.T) {
	for _, modern := range []bool{false, true} {
		for _, tc := range []struct {
			name             string
			invalidAdded     bool
			invalidDuplicate bool
		}{
			{name: "both valid"},
			{name: "invalid added", invalidAdded: true},
			{name: "invalid duplicate", invalidDuplicate: true},
		} {
			t.Run(strconv.FormatBool(modern)+"/"+tc.name, func(t *testing.T) {
				f, base := newFake(t, modern)
				f.bothAddResults, f.invalidAdded, f.invalidDuplicate = true, tc.invalidAdded, tc.invalidDuplicate
				if _, err := NewTransmission(base, user, password, "", nil).Add(context.Background(), owned()); !errors.Is(err, ErrUncertain) {
					t.Fatalf("ambiguous add error = %v, want ErrUncertain", err)
				}
			})
		}
	}
}

// TestTransmissionReconcileOnlyNeverAdds: after a restart HolyArrs looks an
// earlier add up. A torrent that is not ours, or not there, answers "".
func TestTransmissionReconcileOnlyNeverAdds(t *testing.T) {
	for _, tc := range []struct {
		name string
		item map[string]any
		skip bool
		want string
	}{
		{name: "owned", item: map[string]any{"hash_string": hash, "name": "owned", "labels": []string{"holyarrs"}}, want: hash},
		{name: "missing"},
		{name: "foreign", item: map[string]any{"hash_string": hash, "name": "foreign", "labels": []string{"other"}}},
		{name: "skip", item: map[string]any{"hash_string": hash, "name": "owned", "labels": []string{"holyarrs"}}, skip: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, base := newFake(t, true)
			if tc.item != nil {
				f.items[hash] = tc.item
			}
			r := owned()
			r.ReconcileOnly = true
			r.Skip = map[string]bool{hash: tc.skip}
			got, err := NewTransmission(base, user, password, "", nil).Add(context.Background(), r)
			if err != nil || got != tc.want {
				t.Fatalf("Add = %q, %v; want %q", got, err, tc.want)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.adds != 0 {
				t.Fatalf("adds = %d, want 0", f.adds)
			}
		})
	}

	f, base := newFake(t, true)
	r := owned()
	r.InfoHash, r.ReconcileOnly = "", true
	if got, err := NewTransmission(base, user, password, "", nil).Add(context.Background(), r); got != "" || err != nil {
		t.Fatalf("blank hash = %q, %v", got, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.items) != 0 || f.adds != 0 {
		t.Fatal("blank lookup reached an add")
	}
}

func TestTransmissionUnknownAddOutcomeDoesNotPermitFailover(t *testing.T) {
	for _, tc := range []struct {
		name  string
		omit  bool
		label string
	}{
		{name: "missing", omit: true},
		{name: "foreign", label: "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, base := newFake(t, true)
			f.malformedAdd, f.omitAddMutation, f.addLabel = true, tc.omit, tc.label
			if _, err := NewTransmission(base, user, password, "", nil).Add(context.Background(), owned()); !errors.Is(err, ErrUncertain) {
				t.Fatalf("Add error = %v, want ErrUncertain", err)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.adds != 1 {
				t.Fatalf("adds = %d, want 1", f.adds)
			}
		})
	}
}

func TestTransmissionAddsATorrentFile(t *testing.T) {
	f, base := newFake(t, false)
	file := []byte("d4:infod4:name5:owned6:lengthi1eee")
	h, err := torrentFileHash(file)
	if err != nil {
		t.Fatal(err)
	}
	r := owned()
	r.Magnet, r.File, r.InfoHash = "", file, ""
	// The fake always answers with its fixed hash, so a file whose hash
	// differs must be refused rather than taken as the same torrent.
	if _, err := NewTransmission(base, user, password, "", nil).Add(context.Background(), r); !errors.Is(err, ErrUncertain) || h == hash {
		t.Fatalf("mismatched identity: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.lastAdd["metainfo"] == nil || f.lastAdd["filename"] != nil || f.lastAdd["download-dir"] != "/downloads" {
		t.Fatalf("add arguments = %v", f.lastAdd)
	}
	_, fresh := newFake(t, false)
	r.InfoHash = hash
	if _, err := NewTransmission(fresh, user, password, "", nil).Add(context.Background(), r); err == nil || errors.Is(err, ErrUncertain) {
		t.Fatalf("a file that does not match its info hash: %v", err)
	}
}

func TestTransmissionConcurrentRefresh(t *testing.T) {
	f, base := newFake(t, true)
	e := NewTransmission(base, user, password, "", nil)
	if _, err := e.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.token = "<rotated-session>"
	f.mu.Unlock()
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if _, err := e.Health(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

// A torrent HolyArrs moved to another of its categories (a show category, or
// the one after import) is still found; one the owner moved elsewhere answers
// with the text HolyArrs reads as moved.
func TestTransmissionGetFollowsEveryCategory(t *testing.T) {
	f, base := newFake(t, true)
	h := &Hook{}
	d := downloader{ID: 1, URL: base, Username: user, Secret: password, Category: "holyarrs", Categories: []string{"holyarrs", "tv"}}
	if _, err := h.clientFor(d).Add(context.Background(), owned()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.items[hash]["labels"] = []string{"tv"}
	f.mu.Unlock()
	if j, err := h.clientFor(d).Get(context.Background(), hash); err != nil || j.Category != "tv" {
		t.Fatalf("other category of ours: %+v %v", j, err)
	}
	if err := h.clientFor(d).Pause(context.Background(), hash); err != nil {
		t.Fatalf("pause in another category of ours: %v", err)
	}
	f.mu.Lock()
	f.items[hash]["labels"] = []string{"personal"}
	f.mu.Unlock()
	if _, err := h.clientFor(d).Get(context.Background(), hash); err == nil || err.Error() != "the torrent belongs to another category" {
		t.Fatalf("moved by the owner: %v", err)
	}
	d.Categories = []string{"holyarrs"}
	if h.clientFor(d).others != nil {
		t.Fatal("a changed category list kept the old client")
	}
}

// HolyArrs reads these answers by their text, so they must not drift.
func TestErrorTextsHolyArrsReads(t *testing.T) {
	for err, want := range map[error]string{
		ErrNotFound:  "download not found in the Downloader",
		errForeign:   "the torrent belongs to another category",
		ErrUncertain: "the Downloader send outcome is unknown; inspect it before choosing another Release",
	} {
		if err.Error() != want {
			t.Errorf("%q, want %q", err, want)
		}
	}
	if got := errors.Join(ErrUncertain, errors.New("x")).Error(); !strings.HasPrefix(got, ErrUncertain.Error()) {
		t.Errorf("an unknown outcome must start with its text: %q", got)
	}
}

// A Source's seed goal becomes the torrent's own limits, never another
// torrent's.
func TestTransmissionSetSeedGoal(t *testing.T) {
	for _, modern := range []bool{false, true} {
		f, base := newFake(t, modern)
		tr := NewTransmission(base, user, password, "holyarrs", nil)
		ctx := context.Background()
		if _, err := tr.Add(ctx, owned()); err != nil {
			t.Fatal(err)
		}
		ratio, minutes := 1.5, 90
		if err := tr.SetSeedGoal(ctx, strings.ToUpper(hash), &ratio, &minutes); err != nil {
			t.Fatal(err)
		}
		if err := tr.SetSeedGoal(ctx, hash, &ratio, nil); err != nil {
			t.Fatal(err)
		}
		if err := tr.SetSeedGoal(ctx, hash, nil, nil); err != nil {
			t.Fatal(err)
		}
		name := func(modernName, old string) string {
			if modern {
				return modernName
			}
			return old
		}
		rl, rm := name("seed_ratio_limit", "seedRatioLimit"), name("seed_ratio_mode", "seedRatioMode")
		il, im := name("seed_idle_limit", "seedIdleLimit"), name("seed_idle_mode", "seedIdleMode")
		f.mu.Lock()
		if len(f.goals) != 2 || f.goals[0][rl] != 1.5 || f.goals[0][rm] != 1.0 || f.goals[0][il] != 90.0 || f.goals[0][im] != 1.0 ||
			f.goals[1][rl] != 1.5 || f.goals[1][il] != nil || f.goals[1][im] != nil {
			t.Fatalf("modern %v: goals %v", modern, f.goals)
		}
		f.goals = nil
		f.mu.Unlock()
		// Transmission keeps minutes in 16 bits: a longer time is no limit.
		for _, minutes := range []int{65535, 65536} {
			if err := tr.SetSeedGoal(ctx, hash, nil, &minutes); err != nil {
				t.Fatal(err)
			}
		}
		f.mu.Lock()
		if len(f.goals) != 2 || f.goals[0][il] != 65535.0 || f.goals[0][im] != 1.0 || f.goals[1][il] != nil || f.goals[1][im] != 2.0 {
			t.Fatalf("modern %v: long goals %v", modern, f.goals)
		}
		f.items[hash]["labels"] = []string{"personal"}
		f.mu.Unlock()
		if err := tr.SetSeedGoal(ctx, hash, &ratio, nil); !errors.Is(err, errForeign) {
			t.Fatalf("another category's torrent: %v", err)
		}
		if err := tr.SetSeedGoal(ctx, "all", &ratio, nil); !errors.Is(err, errBadHash) {
			t.Fatalf("a selector for every torrent: %v", err)
		}
	}
}

// HolyArrs sends the hash in hex, and a site may write it in base32.
func TestTransmissionTakesABase32Magnet(t *testing.T) {
	raw, err := hex.DecodeString(hash)
	if err != nil {
		t.Fatal(err)
	}
	f, base := newFake(t, true)
	r := owned()
	r.Magnet = "magnet:?xt=urn:btih:" + strings.ToLower(base32.StdEncoding.EncodeToString(raw))
	id, err := NewTransmission(base, user, password, "holyarrs", nil).Add(context.Background(), r)
	if err != nil || id != hash || f.lastAdd["filename"] != r.Magnet {
		t.Fatalf("id %q err %v sent %v", id, err, f.lastAdd)
	}
	r.InfoHash = strings.Repeat("b", 40)
	if _, err := NewTransmission(base, user, password, "holyarrs", nil).Add(context.Background(), r); err == nil {
		t.Fatal("a magnet for another torrent was taken")
	}
}

// A file the owner switched off in Transmission can lie there at its full size
// with holes in it. HolyArrs leaves it out only when its priority says so.
func TestTransmissionTellsSwitchedOffFiles(t *testing.T) {
	for _, modern := range []bool{false, true} {
		f, base := newFake(t, modern)
		e := NewTransmission(base, user, password, "holyarrs", nil)
		id, err := e.Add(context.Background(), owned())
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name  string
			stats []any
			want  []int
		}{
			{"bool", []any{map[string]any{"wanted": true}, map[string]any{"wanted": false}}, []int{1, 0}},
			{"number", []any{map[string]any{"wanted": 1}, map[string]any{"wanted": 0}}, []int{1, 0}},
			{"left out", nil, []int{1, 1}},
		} {
			f.mu.Lock()
			f.items[id]["files"] = []any{map[string]any{"name": "a.mkv", "length": 100}, map[string]any{"name": "b.mkv", "length": 100}}
			f.items[id][f.key("file_stats")] = tc.stats
			f.mu.Unlock()
			j, err := e.Get(context.Background(), id)
			if err != nil || len(j.Files) != 2 || j.Files[0].Priority != tc.want[0] || j.Files[1].Priority != tc.want[1] {
				t.Fatalf("modern %v, %s: %+v %v", modern, tc.name, j.Files, err)
			}
		}
		f.mu.Lock()
		if !slices.Contains(f.requestedFields, f.key("file_stats")) {
			t.Errorf("torrent_get fields = %v", f.requestedFields)
		}
		f.mu.Unlock()
	}
}

// HolyArrs's own proxy says no to a host the owner has not added. That is not
// a password Transmission turned down, and its own 403 still is.
func TestTransmissionTellsHolyArrsRefusal(t *testing.T) {
	for header, want := range map[string]error{"not on its list": errUnanswered, "": ErrAuth} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if header != "" {
				w.Header().Set("X-HolyArrs-Refused", header)
			}
			w.WriteHeader(http.StatusForbidden)
		}))
		_, err := NewTransmission(srv.URL, user, password, "holyarrs", nil).Health(context.Background())
		srv.Close()
		if !errors.Is(err, want) || (header != "") != strings.Contains(err.Error(), "Plugins page") {
			t.Errorf("%q: %v", header, err)
		}
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// State values HolyArrs maps every Downloader's own states onto.
const (
	StateQueued      = "queued"
	StateDownloading = "downloading"
	StatePaused      = "paused"
	StateFinished    = "finished"
)

// Errors the hook turns into answers. Their text reaches the owner, so it
// never holds the Downloader's address or sign-in.
var (
	ErrNotFound   = errors.New("download not found in the Downloader")
	ErrAuth       = errors.New("the Downloader wants a sign-in")
	ErrUncertain  = errors.New("the Downloader send outcome is unknown; inspect it before choosing another Release")
	ErrCategory   = errors.New("the category must be 1 to 64 characters with no slashes")
	errBadHash    = errors.New("not a torrent info hash")
	errForeign    = errors.New("the torrent belongs to another category")
	errUnanswered = errors.New("the Downloader did not answer")
)

// clientTimeout stays under the 30 seconds HolyArrs waits for one answer, so
// a slow Transmission ends as an error HolyArrs can read, not a lost job.
const clientTimeout = 25 * time.Second

var infoHashRe = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// validInfoHash says whether s is a lower-case v1 or v2 info hash.
func validInfoHash(s string) bool { return infoHashRe.MatchString(s) }

// sameCategory ignores case, as HolyArrs does for every Downloader.
func sameCategory(a, b string) bool { return strings.EqualFold(a, b) }

func hasCategory(cats []string, c string) bool {
	return slices.ContainsFunc(cats, func(x string) bool { return sameCategory(x, c) })
}

// File is one file inside a download, with the JSON names HolyArrs reads.
type File struct {
	Name     string  `json:"name"`
	Size     int64   `json:"size"`
	Progress float64 `json:"progress"`
	Priority int     `json:"priority"`
}

// Job is one torrent as HolyArrs reads it. The fields carry no JSON tags on
// purpose: HolyArrs decodes the answer into its own Job, whose names are the
// Go field names.
type Job struct {
	ID       string
	Name     string
	Category string
	// Tags are the torrent's other labels. HolyArrs reads its keep label here.
	Tags     []string `json:",omitempty"`
	SavePath string
	Size     int64
	Progress float64
	Speed    int64
	UpSpeed  int64
	Seeds    int
	Peers    int
	ETA      int64
	State    string
	Detail   string
	Files    []File `json:",omitempty"`
}

// AddRequest is one grab. File or Magnet carries the torrent; the plugin
// never fetches a Release link itself.
type AddRequest struct {
	Name          string
	Category      string
	SavePath      string
	InfoHash      string
	File          []byte
	Magnet        string
	ReconcileOnly bool
	Skip          map[string]bool
}

var transmissionNames = map[string]string{
	"rpc-version": "rpc_version", "hashString": "hash_string", "downloadDir": "download_dir", "download-dir": "download_dir",
	"totalSize": "total_size", "sizeWhenDone": "size_when_done", "percentDone": "percent_done", "leftUntilDone": "left_until_done",
	"metadataPercentComplete": "metadata_percent_complete", "rateDownload": "rate_download", "rateUpload": "rate_upload", "peersSendingToUs": "peers_sending_to_us", "peersGettingFromUs": "peers_getting_from_us", "bytesCompleted": "bytes_completed",
	"isFinished": "is_finished",
	"clientName": "client_name", "rateToClient": "rate_to_client", "rateToPeer": "rate_to_peer", "trackerStats": "tracker_stats",
	"announceState": "announce_state", "hasAnnounced": "has_announced", "lastAnnounceSucceeded": "last_announce_succeeded", "lastAnnounceTimedOut": "last_announce_timed_out",
	"lastAnnounceResult": "last_announce_result", "nextAnnounceTime": "next_announce_time", "seederCount": "seeder_count", "leecherCount": "leecher_count", "fileStats": "file_stats", "errorString": "error_string", "recheckProgress": "recheck_progress",
	"seedRatioLimit": "seed_ratio_limit", "seedRatioMode": "seed_ratio_mode", "seedIdleLimit": "seed_idle_limit", "seedIdleMode": "seed_idle_mode",
	"torrent-added": "torrent_added", "torrent-duplicate": "torrent_duplicate", "delete-local-data": "delete_local_data",
}

// Transmission speaks Transmission's RPC, both the legacy shape and the
// JSON-RPC 2.0 one of RPC version 6 and newer.
type Transmission struct {
	base, user, pass string
	http             *http.Client
	category         string
	others           []string // more categories HolyArrs follows on the Downloader
	mu               sync.Mutex
	session          string
	modern           bool
}

type refusedError struct{ error }

type httpError struct{ status int }

func (e httpError) Error() string { return fmt.Sprintf("the Downloader answered HTTP %d", e.status) }

type torrent struct {
	Hash        string   `json:"hash_string"`
	Name        string   `json:"name"`
	Labels      []string `json:"labels"`
	Dir         string   `json:"download_dir"`
	Size        int64    `json:"total_size"`
	Progress    float64  `json:"percent_done"`
	Left        int64    `json:"left_until_done"`
	Metadata    float64  `json:"metadata_percent_complete"`
	Recheck     float64  `json:"recheck_progress"`
	Rate        int64    `json:"rate_download"`
	UpRate      int64    `json:"rate_upload"`
	SeedsNow    int      `json:"peers_sending_to_us"`
	PeersNow    int      `json:"peers_getting_from_us"`
	ETA         int64    `json:"eta"`
	Status      int      `json:"status"`
	Error       int      `json:"error"`
	ErrorString string   `json:"error_string"`
	Files       []struct {
		Name   string `json:"name"`
		Length int64  `json:"length"`
		Done   int64  `json:"bytes_completed"`
	} `json:"files"`
	Stats []struct {
		Wanted any `json:"wanted"` // true or false, 1 or 0 from some
	} `json:"file_stats"`
}

// NewTransmission is a client for the Transmission at base. category is the
// Downloader's own category; Get and Remove only touch torrents labelled
// with it.
func NewTransmission(base, user, pass, category string, h *http.Client) *Transmission {
	if h == nil {
		h = &http.Client{Timeout: clientTimeout}
	}
	base = strings.TrimRight(base, "/")
	u, err := url.Parse(base)
	if err == nil && (u.Path == "" || u.Path == "/") {
		base += "/transmission/rpc"
	} else if !strings.HasSuffix(base, "/rpc") {
		base = strings.TrimSuffix(base, "/web") + "/rpc"
	}
	return &Transmission{base: base, user: user, pass: pass, category: category, http: h}
}

// Health is Transmission's version, once it accepts the sign-in.
func (tr *Transmission) Health(ctx context.Context) (string, error) {
	var v struct {
		Version string `json:"version"`
	}
	if err := tr.call(ctx, "session-get", nil, &v); err != nil {
		return "", err
	}
	major, _, _ := strings.Cut(v.Version, ".")
	if n, _ := strconv.Atoi(major); n < 4 {
		return "", errors.New("Transmission 4 or newer is needed for category labels")
	}
	return v.Version, nil
}

// List is the torrents labelled category.
func (tr *Transmission) List(ctx context.Context, category string) ([]Job, error) {
	ts, err := tr.torrents(ctx, "", false)
	if err != nil {
		return nil, err
	}
	out := []Job{}
	for _, t := range ts {
		if hasCategory(t.Labels, category) {
			out = append(out, t.job(category))
		}
	}
	return out, nil
}

// ListAll is every torrent, whatever its labels, so HolyArrs sees one that
// shares the files before it deletes them.
func (tr *Transmission) ListAll(ctx context.Context) ([]Job, error) {
	ts, err := tr.torrents(ctx, "", false)
	if err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(ts))
	for _, t := range ts {
		label := ""
		if len(t.Labels) > 0 {
			label = t.Labels[0]
		}
		out = append(out, t.job(label))
	}
	return out, nil
}

// Get is the torrent with the given info hash, in any category HolyArrs
// follows on the Downloader.
func (tr *Transmission) Get(ctx context.Context, id string) (Job, error) {
	j, err := tr.get(ctx, id, tr.category)
	for _, c := range tr.others {
		if !errors.Is(err, errForeign) {
			break
		}
		j, err = tr.get(ctx, id, c)
	}
	return j, err
}

// Add queues a torrent and gives back its info hash. With ReconcileOnly it
// only looks the torrent up, and answers "" when it is not there.
func (tr *Transmission) Add(ctx context.Context, r AddRequest) (string, error) {
	if r.Category == "" {
		return "", ErrCategory
	}
	id := strings.ToLower(r.InfoHash)
	if id != "" && !validInfoHash(id) {
		return "", errBadHash
	}
	if r.ReconcileOnly {
		if id == "" || r.Skip[id] {
			return "", nil
		}
		job, err := tr.get(ctx, id, r.Category)
		if errors.Is(err, ErrNotFound) || errors.Is(err, errForeign) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if !sameCategory(job.Category, r.Category) || r.Skip[job.ID] {
			return "", nil
		}
		return job.ID, nil
	}
	if r.Skip[id] {
		return "", errors.New("the torrent belongs to another download")
	}
	if id != "" {
		j, err := tr.get(ctx, id, r.Category)
		if err == nil {
			if !sameCategory(j.Category, r.Category) {
				return "", errors.New("the torrent already belongs to another category")
			}
			return id, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return "", err
		}
	}
	a := map[string]any{"labels": []string{r.Category}, "paused": false}
	if r.SavePath != "" {
		a["download-dir"] = r.SavePath
	}
	switch {
	case len(r.File) > 0:
		h, err := torrentFileHash(r.File)
		if err != nil {
			return "", err
		}
		if id != "" && id != h {
			return "", errors.New("the torrent file does not match its info hash")
		}
		id = h
		if r.Skip[id] {
			return "", errors.New("the torrent belongs to another download")
		}
		a["metainfo"] = base64.StdEncoding.EncodeToString(r.File)
	case r.Magnet != "":
		u, err := url.Parse(r.Magnet)
		if err != nil || u.Scheme != "magnet" {
			return "", errors.New("invalid torrent address")
		}
		if id == "" || !magnetHas(u, id) {
			return "", errors.New("the magnet needs its matching info hash")
		}
		a["filename"] = r.Magnet
	default:
		return "", errors.New("the job carries neither a torrent file nor a magnet link")
	}
	var out struct {
		Added *struct {
			Hash string `json:"hash_string"`
		} `json:"torrent_added"`
		Duplicate *struct {
			Hash string `json:"hash_string"`
		} `json:"torrent_duplicate"`
	}
	if err := tr.call(ctx, "torrent-add", a, &out); err != nil {
		if definitelyRefused(err) {
			return "", err
		}
		// The add may have landed even though the answer was lost.
		var getErr error
		if ctx.Err() == nil && id != "" {
			j, e := tr.get(ctx, id, r.Category)
			if e == nil && !r.Skip[j.ID] {
				return j.ID, nil
			}
			getErr = e
		}
		return "", errors.Join(ErrUncertain, err, getErr)
	}
	if (out.Added == nil) == (out.Duplicate == nil) {
		return "", errors.Join(ErrUncertain, errors.New("transmission gave no unambiguous torrent identity"))
	}
	got, duplicate := "", false
	if out.Added != nil {
		got = out.Added.Hash
	} else {
		got, duplicate = out.Duplicate.Hash, true
	}
	if !validInfoHash(got) {
		return "", errors.Join(ErrUncertain, errors.New("transmission returned an invalid torrent identity"))
	}
	if duplicate {
		if _, err := tr.get(ctx, got, r.Category); err != nil {
			if errors.Is(err, errForeign) {
				return "", err
			}
			return "", errors.Join(ErrUncertain, err)
		}
	}
	if id != "" && !strings.EqualFold(got, id) {
		return "", errors.Join(ErrUncertain, errors.New("transmission returned another torrent identity"))
	}
	got = strings.ToLower(got)
	if r.Skip[got] {
		return "", errors.Join(ErrUncertain, errors.New("the torrent belongs to another download"))
	}
	return got, nil
}

// Remove deletes the torrent, and its data when deleteFiles is set.
func (tr *Transmission) Remove(ctx context.Context, id string, deleteFiles bool) error {
	id, err := tr.owned(ctx, id)
	if err != nil {
		return err
	}
	return tr.call(ctx, "torrent-remove", map[string]any{"ids": []string{id}, "delete-local-data": deleteFiles}, nil)
}

// Pause stops one torrent.
func (tr *Transmission) Pause(ctx context.Context, id string) error {
	id, err := tr.owned(ctx, id)
	if err != nil {
		return err
	}
	return tr.call(ctx, "torrent-stop", map[string]any{"ids": []string{id}}, nil)
}

// Resume starts one torrent again.
func (tr *Transmission) Resume(ctx context.Context, id string) error {
	id, err := tr.owned(ctx, id)
	if err != nil {
		return err
	}
	return tr.call(ctx, "torrent-start", map[string]any{"ids": []string{id}}, nil)
}

// SetSeedGoal sets one torrent's own ratio and idle limits (mode 1 overrides
// the global ones). Transmission has no seed-time limit, so the seed time
// becomes its idle limit, as HolyArrs's own code does. It keeps the limit in 16
// bits, so a longer time turns the idle limit off (mode 2).
func (tr *Transmission) SetSeedGoal(ctx context.Context, id string, ratio *float64, minutes *int) error {
	id, err := tr.owned(ctx, id)
	if err != nil {
		return err
	}
	args := map[string]any{"ids": []string{id}}
	if ratio != nil {
		args["seedRatioLimit"], args["seedRatioMode"] = *ratio, 1
	}
	if minutes != nil && *minutes > math.MaxUint16 {
		args["seedIdleMode"] = 2
	} else if minutes != nil {
		args["seedIdleLimit"], args["seedIdleMode"] = *minutes, 1
	}
	if len(args) == 1 {
		return nil
	}
	return tr.call(ctx, "torrent-set", args, nil)
}

// magnetHas says the magnet names the torrent id, in hex or in base32.
func magnetHas(u *url.URL, id string) bool {
	for _, xt := range u.Query()["xt"] {
		xt = strings.ToLower(xt)
		if strings.Contains(xt, id) {
			return true
		}
		if v, ok := strings.CutPrefix(xt, "urn:btih:"); ok && len(v) == 32 {
			if b, err := base32.StdEncoding.DecodeString(strings.ToUpper(v)); err == nil && hex.EncodeToString(b) == id {
				return true
			}
		}
	}
	return false
}

// owned checks id is one info hash in the Downloader's category, so a
// change never reaches another torrent or a whole-client selector.
func (tr *Transmission) owned(ctx context.Context, id string) (string, error) {
	id = strings.ToLower(id)
	if !validInfoHash(id) {
		return "", errBadHash
	}
	if tr.category != "" {
		if _, err := tr.Get(ctx, id); err != nil {
			return "", err
		}
	}
	return id, nil
}

func definitelyRefused(err error) bool {
	var refused refusedError
	return errors.Is(err, ErrAuth) || errors.As(err, &refused)
}

func modernNames(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if n := transmissionNames[k]; n != "" {
				k = n
			}
			out[k] = modernNames(val)
		}
		return out
	case []any:
		for i, val := range x {
			x[i] = modernNames(val)
		}
		return x
	case []string:
		out := slices.Clone(x)
		for i, k := range out {
			if n := transmissionNames[k]; n != "" {
				out[i] = n
			}
		}
		return out
	}
	return v
}

func (tr *Transmission) call(ctx context.Context, method string, args map[string]any, out any) error {
	if args == nil {
		args = map[string]any{}
	}
	for attempt := 0; attempt < 2; attempt++ {
		tr.mu.Lock()
		token, modern := tr.session, tr.modern
		tr.mu.Unlock()
		body := map[string]any{"method": method, "arguments": args, "tag": 1}
		if modern {
			body = map[string]any{"jsonrpc": "2.0", "method": strings.ReplaceAll(method, "-", "_"), "params": modernNames(args), "id": 1}
		}
		b, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, tr.base, bytes.NewReader(b))
		if err != nil {
			return errors.New("transmission: invalid address")
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Transmission-Session-Id", token)
		if tr.user != "" {
			req.SetBasicAuth(tr.user, tr.pass)
		}
		resp, err := tr.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// The transport error names the address; keep it out of answers.
			return errUnanswered
		}
		b, readErr := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
		resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-HolyArrs-Refused") != "" {
			// The first line is what HolyArrs reads; the second is for the owner.
			return errors.Join(errUnanswered, errors.New("HolyArrs keeps the plugin from this address: add its host and port on the Plugins page"))
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return ErrAuth
		}
		if resp.StatusCode == http.StatusConflict {
			fresh := resp.Header.Get("X-Transmission-Session-Id")
			if fresh == "" || attempt > 0 {
				return refusedError{errors.New("transmission could not refresh its session")}
			}
			tr.mu.Lock()
			if tr.session == token {
				tr.session = fresh
				if v := resp.Header.Get("X-Transmission-Rpc-Version"); v != "" {
					major, _, _ := strings.Cut(v, ".")
					n, _ := strconv.Atoi(major)
					tr.modern = n >= 6
				}
			}
			tr.mu.Unlock()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return httpError{resp.StatusCode}
		}
		if readErr != nil || len(b) > 8<<20 {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("transmission sent an incomplete or oversized answer")
		}
		result, err := readEnvelope(b, modern, out != nil)
		if err != nil {
			return err
		}
		if out != nil && (len(result) == 0 || json.Unmarshal(result, out) != nil) {
			return errors.New("transmission sent an invalid answer")
		}
		return nil
	}
	return errors.New("transmission could not refresh its session")
}

// readEnvelope checks the answer is the RPC shape that was asked for and
// gives back its result with modern field names.
func readEnvelope(b []byte, modern, wantResult bool) (json.RawMessage, error) {
	var env struct {
		JSONRPC   json.RawMessage `json:"jsonrpc"`
		ID        json.RawMessage `json:"id"`
		Tag       json.RawMessage `json:"tag"`
		Result    json.RawMessage `json:"result"`
		Arguments json.RawMessage `json:"arguments"`
		Error     json.RawMessage `json:"error"`
	}
	if json.Unmarshal(b, &env) != nil {
		return nil, errors.New("the address answered, but not like Transmission")
	}
	present := func(m json.RawMessage) bool {
		return len(m) > 0 && !bytes.Equal(bytes.TrimSpace(m), []byte("null"))
	}
	if modern {
		var version string
		var id int
		if json.Unmarshal(env.JSONRPC, &version) != nil || version != "2.0" || json.Unmarshal(env.ID, &id) != nil || id != 1 || len(env.Tag) != 0 || len(env.Arguments) != 0 {
			return nil, errors.New("transmission sent an invalid JSON-RPC envelope")
		}
		hasResult, hasError := present(env.Result), present(env.Error)
		if hasResult == hasError {
			return nil, errors.New("transmission sent an invalid JSON-RPC outcome")
		}
		if hasError {
			var rpcErr struct {
				Code    json.RawMessage `json:"code"`
				Message *string         `json:"message"`
			}
			var code int
			if json.Unmarshal(env.Error, &rpcErr) != nil || json.Unmarshal(rpcErr.Code, &code) != nil || rpcErr.Message == nil {
				return nil, errors.New("transmission sent an invalid JSON-RPC error")
			}
			return nil, refusedError{errors.New("transmission refused the call")}
		}
		var object map[string]json.RawMessage
		if json.Unmarshal(env.Result, &object) != nil || object == nil {
			return nil, errors.New("transmission sent an invalid JSON-RPC result")
		}
		return env.Result, nil
	}
	var tag int
	if len(env.JSONRPC) != 0 || len(env.ID) != 0 || len(env.Error) != 0 || json.Unmarshal(env.Tag, &tag) != nil || tag != 1 {
		return nil, errors.New("transmission sent an invalid legacy envelope")
	}
	var word string
	if json.Unmarshal(env.Result, &word) != nil || word != "success" {
		return nil, refusedError{errors.New("transmission refused the call")}
	}
	if !wantResult {
		return nil, nil
	}
	if !present(env.Arguments) {
		return nil, errors.New("transmission sent an invalid answer")
	}
	var legacy any
	if json.Unmarshal(env.Arguments, &legacy) != nil {
		return nil, errors.New("transmission sent an invalid answer")
	}
	out, _ := json.Marshal(modernNames(legacy))
	return out, nil
}

func (tr *Transmission) torrents(ctx context.Context, id string, files bool) ([]torrent, error) {
	fields := []string{"hashString", "name", "labels", "downloadDir", "totalSize", "percentDone", "leftUntilDone", "metadataPercentComplete", "recheckProgress", "rateDownload", "rateUpload", "peersSendingToUs", "peersGettingFromUs", "eta", "status", "error", "errorString"}
	if files {
		fields = append(fields, "files", "fileStats")
	}
	a := map[string]any{"fields": fields}
	if id != "" {
		a["ids"] = []string{id}
	}
	var out struct {
		Torrents []torrent `json:"torrents"`
	}
	err := tr.call(ctx, "torrent-get", a, &out)
	return out.Torrents, err
}

// job fills a Job as HolyArrs's own Transmission code does. Detail is
// Transmission's status number as text, which HolyArrs reads to tell a
// torrent stopped after seeding ("0") from one still seeding ("5", "6").
func (t torrent) job(category string) Job {
	state := StateDownloading
	switch t.Status {
	case 0:
		state = StatePaused
	case 1, 2, 3:
		state = StateQueued
	}
	if t.Error == 3 {
		state = StatePaused
	} else if (t.Status == 0 || t.Status == 5 || t.Status == 6) && t.Progress >= 1 && t.Left == 0 && t.Metadata >= 1 && !(t.Recheck > 0 && t.Recheck < 1) && t.Dir != "" {
		state = StateFinished
	}
	j := Job{ID: strings.ToLower(t.Hash), Name: t.Name, Category: category, SavePath: t.Dir, Size: max(0, t.Size), Progress: max(0, min(1, t.Progress)), Speed: max(0, t.Rate), UpSpeed: max(0, t.UpRate), Seeds: max(0, t.SeedsNow), Peers: max(0, t.PeersNow), ETA: max(0, t.ETA), State: state, Detail: strconv.Itoa(t.Status)}
	for _, l := range t.Labels {
		if l != "" && !sameCategory(l, category) {
			j.Tags = append(j.Tags, l)
		}
	}
	if t.Error != 0 {
		j.Detail = fmt.Sprintf("%d; error %d", t.Status, t.Error)
		if detail := strings.Join(strings.Fields(t.ErrorString), " "); detail != "" {
			if runes := []rune(detail); len(runes) > 128 {
				detail = string(runes[:128])
			}
			j.Detail += ": " + detail
		}
	}
	if t.Recheck > 0 && t.Recheck < 1 {
		j.Detail += fmt.Sprintf("; checking %.0f%%", t.Recheck*100)
	}
	for i, f := range t.Files {
		p := float64(0)
		if f.Length > 0 {
			p = max(0, min(1, float64(f.Done)/float64(f.Length)))
		}
		priority := 1
		if i < len(t.Stats) && (t.Stats[i].Wanted == false || t.Stats[i].Wanted == 0.0) {
			priority = 0 // switched off
		}
		j.Files = append(j.Files, File{Name: f.Name, Size: max(0, f.Length), Progress: p, Priority: priority})
	}
	return j
}

func (tr *Transmission) get(ctx context.Context, id, category string) (Job, error) {
	id = strings.ToLower(id)
	if !validInfoHash(id) {
		return Job{}, errBadHash
	}
	ts, err := tr.torrents(ctx, id, true)
	if err != nil {
		return Job{}, err
	}
	for _, t := range ts {
		if !strings.EqualFold(t.Hash, id) {
			continue
		}
		cat := category
		if cat != "" && !hasCategory(t.Labels, cat) {
			return Job{}, errForeign
		}
		if cat == "" && len(t.Labels) > 0 {
			cat = t.Labels[0]
		}
		return t.job(cat), nil
	}
	return Job{}, ErrNotFound
}

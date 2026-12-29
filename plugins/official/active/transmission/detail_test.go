package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTabsReadFilesPeersAndTrackers(t *testing.T) {
	const hash = "0123456789012345678901234567890123456789"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"result":"success","tag":1,"arguments":{"torrents":[{"hashString":"` + hash + `",
			"files":[{"name":"a","length":10,"bytesCompleted":5},{"name":"b","length":0,"bytesCompleted":0}],
			"fileStats":[{"wanted":true,"priority":1},{"wanted":0,"priority":0}],
			"peers":[{"address":"::1","port":6881,"clientName":"qB","progress":0.5,"rateToClient":3,"rateToPeer":4}],
			"trackerStats":[{"announce":"https://t.example/abcdefabcdefabcdefabcdef/announce","tier":0,"announceState":1,"hasAnnounced":true,"lastAnnounceResult":"no https://t.example/a?passkey=secret","seederCount":-1,"leecherCount":2}]}]}}`))
	}))
	defer srv.Close()
	h := &Hook{Client: srv.Client()}
	for op, want := range map[string]string{
		"files":    `[{"index":0,"name":"a","size":10,"progress":0.5,"priority":6},{"index":1,"name":"b","size":0,"progress":1,"priority":0}]`,
		"peers":    `[{"address":"[::1]:6881","client":"qB","progress":0.5,"speed":3,"up_speed":4}]`,
		"trackers": `"url":"https://t.example","tier":0,"status":"not_working","message":"no https://t.example","seeds":-1,"peers":2`,
	} {
		got, err := h.Handle(context.Background(), op, json.RawMessage(`{"id":"`+hash+`","downloader":{"id":1,"url":"`+srv.URL+`"}}`))
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		b, _ := json.Marshal(got)
		if !strings.Contains(string(b), want) || strings.Contains(string(b), "secret") {
			t.Errorf("%s = %s", op, b)
		}
	}
}

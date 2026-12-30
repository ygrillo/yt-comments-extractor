package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseVideo(t *testing.T) {
	for _, s := range []string{"https://www.youtube.com/watch?v=abcdefghijk&t=1", "https://youtu.be/abcdefghijk", "https://youtube.com/shorts/abcdefghijk", "abcdefghijk"} {
		id, e := parseVideo(s)
		if e != nil || id != "abcdefghijk" {
			t.Fatalf("%s: %s %v", s, id, e)
		}
	}
	for _, s := range []string{"https://youtube.com.evil.test/watch?v=abcdefghijk", "https://youtu.be/invalid", "ftp://youtube.com/watch?v=abcdefghijk"} {
		if _, e := parseVideo(s); e == nil {
			t.Fatalf("accepted %s", s)
		}
	}
}
func TestPaginationAndReplies(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "test" {
			t.Error("missing key")
		}
		switch r.URL.Path {
		case "/commentThreads":
			if r.URL.Query().Get("pageToken") == "" {
				w.Write([]byte(`{"nextPageToken":"p2","items":[{"snippet":{"topLevelComment":{"id":"c1","snippet":{"textDisplay":"one"}},"totalReplyCount":2}}]}`))
			} else {
				w.Write([]byte(`{"items":[{"snippet":{"topLevelComment":{"id":"c2","snippet":{}},"totalReplyCount":0}}]}`))
			}
		case "/comments":
			if r.URL.Query().Get("parentId") != "c1" {
				t.Error("wrong parent")
			}
			if r.URL.Query().Get("pageToken") == "" {
				w.Write([]byte(`{"nextPageToken":"r2","items":[{"id":"r1","snippet":{}}]}`))
			} else {
				w.Write([]byte(`{"items":[{"id":"r2","snippet":{}}]}`))
			}
		default:
			t.Error("unexpected endpoint")
		}
	}))
	defer s.Close()
	o, e := extract(context.Background(), s.Client(), s.URL+"/", "abcdefghijk", "test", nil)
	if e != nil || len(o.Comments) != 2 || len(o.Comments[0].Replies) != 2 {
		t.Fatalf("%+v %v", o, e)
	}
}
func TestAPIError(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		w.Write([]byte(`{"error":{"message":"quota exceeded","errors":[{"reason":"quotaExceeded"}]}}`))
	}))
	defer s.Close()
	if _, e := extract(context.Background(), s.Client(), s.URL+"/", "abcdefghijk", "test", nil); e == nil {
		t.Fatal("expected error")
	}
}

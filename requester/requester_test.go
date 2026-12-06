// Copyright 2014 Google Inc. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package requester

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestN(t *testing.T) {
	var count int64
	handler := func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&count, int64(1))
	}
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()

	req, _ := http.NewRequest("GET", server.URL, nil)
	w := &Work{
		Request: req,
		N:       20,
		C:       2,
	}
	w.Run()
	if count != 20 {
		t.Errorf("Expected to send 20 requests, found %v", count)
	}
}

func TestQps(t *testing.T) {
	var wg sync.WaitGroup
	var count int64
	handler := func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&count, int64(1))
	}
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()

	req, _ := http.NewRequest("GET", server.URL, nil)
	w := &Work{
		Request: req,
		N:       20,
		C:       2,
		QPS:     1,
	}
	wg.Add(1)
	time.AfterFunc(time.Second, func() {
		if count > 2 {
			t.Errorf("Expected to work at most 2 times, found %v", count)
		}
		wg.Done()
	})
	go w.Run()
	wg.Wait()
}

func TestRequest(t *testing.T) {
	var uri, contentType, some, auth string
	handler := func(w http.ResponseWriter, r *http.Request) {
		uri = r.RequestURI
		contentType = r.Header.Get("Content-type")
		some = r.Header.Get("X-some")
		auth = r.Header.Get("Authorization")
	}
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()

	header := make(http.Header)
	header.Add("Content-type", "text/html")
	header.Add("X-some", "value")
	req, _ := http.NewRequest("GET", server.URL, nil)
	req.Header = header
	req.SetBasicAuth("username", "password")
	w := &Work{
		Request: req,
		N:       1,
		C:       1,
	}
	w.Run()
	if uri != "/" {
		t.Errorf("Uri is expected to be /, %v is found", uri)
	}
	if contentType != "text/html" {
		t.Errorf("Content type is expected to be text/html, %v is found", contentType)
	}
	if some != "value" {
		t.Errorf("X-some header is expected to be value, %v is found", some)
	}
	if auth != "Basic dXNlcm5hbWU6cGFzc3dvcmQ=" {
		t.Errorf("Basic authorization is not properly set")
	}
}

func TestReportSnapshotLatencyExtremes(t *testing.T) {
	results := make(chan *result, 3)
	results <- &result{
		duration:      3 * time.Second,
		connDuration:  1 * time.Second,
		dnsDuration:   2 * time.Second,
		reqDuration:   3 * time.Second,
		delayDuration: 4 * time.Second,
		resDuration:   5 * time.Second,
		statusCode:    200,
	}
	results <- &result{
		duration:      time.Second,
		connDuration:  3 * time.Second,
		dnsDuration:   time.Second,
		reqDuration:   2 * time.Second,
		delayDuration: 3 * time.Second,
		resDuration:   4 * time.Second,
		statusCode:    200,
	}
	results <- &result{
		duration:      2 * time.Second,
		connDuration:  2 * time.Second,
		dnsDuration:   3 * time.Second,
		reqDuration:   time.Second,
		delayDuration: 2 * time.Second,
		resDuration:   6 * time.Second,
		statusCode:    200,
	}
	close(results)

	r := newReport(&bytes.Buffer{}, results, "", 3)
	runReporter(r)
	got := r.snapshot()

	checks := []struct {
		name      string
		got, want float64
	}{
		{"ConnMax", got.ConnMax, 3},
		{"ConnMin", got.ConnMin, 1},
		{"DnsMax", got.DnsMax, 3},
		{"DnsMin", got.DnsMin, 1},
		{"ReqMax", got.ReqMax, 3},
		{"ReqMin", got.ReqMin, 1},
		{"DelayMax", got.DelayMax, 4},
		{"DelayMin", got.DelayMin, 2},
		{"ResMax", got.ResMax, 6},
		{"ResMin", got.ResMin, 4},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s = %4.4f; want %4.4f", check.name, check.got, check.want)
		}
	}
}

func TestBody(t *testing.T) {
	var count int64
	handler := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if string(body) == "Body" {
			atomic.AddInt64(&count, 1)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()

	req, _ := http.NewRequest("POST", server.URL, bytes.NewBuffer([]byte("Body")))
	w := &Work{
		Request:     req,
		RequestBody: []byte("Body"),
		N:           10,
		C:           1,
	}
	w.Run()
	if count != 10 {
		t.Errorf("Expected to work 10 times, found %v", count)
	}
}

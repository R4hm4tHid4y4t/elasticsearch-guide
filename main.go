package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// ──────────────────────────────────────────
//  ANSI Colors
// ──────────────────────────────────────────

const (
	Reset   = "\033[0m"
	Bold    = "\033[1m"
	Red     = "\033[31m"
	Green   = "\033[32m"
	Yellow  = "\033[33m"
	Blue    = "\033[34m"
	Magenta = "\033[35m"
	Cyan    = "\033[36m"
	White   = "\033[37m"
)

// ──────────────────────────────────────────
//  In-Memory Elasticsearch Simulator
// ──────────────────────────────────────────

type Document struct {
	ID     string                 `json:"_id"`
	Index  string                 `json:"_index"`
	Source map[string]interface{} `json:"_source"`
	Found  bool                   `json:"found"`
}

type Store struct {
	mu      sync.RWMutex
	indices map[string]map[string]map[string]interface{} // index -> id -> doc
}

var store = &Store{
	indices: make(map[string]map[string]map[string]interface{}),
}

func (s *Store) createIndex(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.indices[name]; exists {
		return false
	}
	s.indices[name] = make(map[string]map[string]interface{})
	return true
}

func (s *Store) deleteIndex(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.indices[name]; !exists {
		return false
	}
	delete(s.indices, name)
	return true
}

func (s *Store) indexExists(name string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.indices[name]
	return ok
}

func (s *Store) createDoc(index, id string, doc map[string]interface{}) (bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.indices[index]; !ok {
		s.indices[index] = make(map[string]map[string]interface{})
	}
	_, exists := s.indices[index][id]
	s.indices[index][id] = doc
	return true, exists
}

func (s *Store) getDoc(index, id string) (map[string]interface{}, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if idx, ok := s.indices[index]; ok {
		if doc, ok := idx[id]; ok {
			return doc, true
		}
	}
	return nil, false
}

func (s *Store) updateDoc(index, id string, fields map[string]interface{}) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx, ok := s.indices[index]; ok {
		if doc, ok := idx[id]; ok {
			for k, v := range fields {
				doc[k] = v
			}
			return true
		}
	}
	return false
}

func (s *Store) deleteDoc(index, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx, ok := s.indices[index]; ok {
		if _, ok := idx[id]; ok {
			delete(idx, id)
			return true
		}
	}
	return false
}

func (s *Store) search(index, field, value string) []map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var results []map[string]interface{}
	idx, ok := s.indices[index]
	if !ok {
		return results
	}
	for id, doc := range idx {
		if v, ok := doc[field]; ok {
			if strings.Contains(strings.ToLower(fmt.Sprintf("%v", v)), strings.ToLower(value)) {
				hit := map[string]interface{}{
					"_index":  index,
					"_id":     id,
					"_source": doc,
				}
				results = append(results, hit)
			}
		}
	}
	return results
}

func (s *Store) listIndices() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var names []string
	for name := range s.indices {
		names = append(names, name)
	}
	return names
}

// ──────────────────────────────────────────
//  JSON helper
// ──────────────────────────────────────────

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// ──────────────────────────────────────────
//  HTTP Handlers (ES-compatible responses)
// ──────────────────────────────────────────

func rootHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]interface{}{
		"name":        "es-guide-node",
		"cluster_name": "elasticsearch-guide",
		"version": map[string]interface{}{
			"number":        "8.13.0-simulated",
			"lucene_version": "9.10.0",
		},
		"tagline": "You Know, for Search (Simulated by Go)",
	})
}

func catIndicesHandler(w http.ResponseWriter, r *http.Request) {
	indices := store.listIndices()
	var rows []map[string]interface{}
	for _, name := range indices {
		rows = append(rows, map[string]interface{}{
			"health": "green",
			"status": "open",
			"index":  name,
			"docs.count": len(store.indices[name]),
		})
	}
	writeJSON(w, 200, rows)
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	// Extract index name
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 0 {
		writeJSON(w, 400, map[string]string{"error": "missing index name"})
		return
	}
	indexName := parts[0]

	switch r.Method {
	case http.MethodPut:
		if len(parts) == 1 {
			// Create index
			if store.createIndex(indexName) {
				writeJSON(w, 200, map[string]interface{}{
					"acknowledged":        true,
					"shards_acknowledged": true,
					"index":               indexName,
				})
			} else {
				writeJSON(w, 400, map[string]interface{}{
					"error": map[string]string{
						"type":   "resource_already_exists_exception",
						"reason": fmt.Sprintf("index [%s] already exists", indexName),
					},
				})
			}
		}

	case http.MethodGet:
		if len(parts) == 1 {
			// Get index info
			if !store.indexExists(indexName) {
				writeJSON(w, 404, map[string]interface{}{"error": "index_not_found_exception"})
				return
			}
			writeJSON(w, 200, map[string]interface{}{
				indexName: map[string]interface{}{
					"aliases":  map[string]interface{}{},
					"mappings": map[string]interface{}{},
					"settings": map[string]interface{}{
						"index": map[string]interface{}{
							"number_of_shards":   "1",
							"number_of_replicas": "1",
						},
					},
				},
			})
		} else if len(parts) >= 3 {
			docHandler(w, r, parts)
		}

	case http.MethodDelete:
		if len(parts) == 1 {
			if store.deleteIndex(indexName) {
				writeJSON(w, 200, map[string]interface{}{"acknowledged": true})
			} else {
				writeJSON(w, 404, map[string]interface{}{"error": "index_not_found_exception"})
			}
		} else if len(parts) >= 3 {
			docHandler(w, r, parts)
		}

	case http.MethodPost:
		if len(parts) >= 2 {
			docHandler(w, r, parts)
		}
	}
}

func docHandler(w http.ResponseWriter, r *http.Request, parts []string) {
	indexName := parts[0]

	// POST /<index>/_search
	if len(parts) == 2 && parts[1] == "_search" {
		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body)

		field, value := "", ""
		if q, ok := body["query"].(map[string]interface{}); ok {
			if m, ok := q["match"].(map[string]interface{}); ok {
				for k, v := range m {
					field = k
					value = fmt.Sprintf("%v", v)
				}
			}
		}

		var hits []map[string]interface{}
		if field != "" {
			hits = store.search(indexName, field, value)
		} else {
			// match_all
			for id, doc := range store.indices[indexName] {
				hits = append(hits, map[string]interface{}{
					"_index":  indexName,
					"_id":     id,
					"_source": doc,
				})
			}
		}

		from := 0
		size := 10
		if f, ok := body["from"].(float64); ok {
			from = int(f)
		}
		if s, ok := body["size"].(float64); ok {
			size = int(s)
		}
		if from > len(hits) {
			hits = nil
		} else if from+size < len(hits) {
			hits = hits[from : from+size]
		} else if from < len(hits) {
			hits = hits[from:]
		}

		writeJSON(w, 200, map[string]interface{}{
			"hits": map[string]interface{}{
				"total": map[string]interface{}{"value": len(hits)},
				"hits":  hits,
			},
		})
		return
	}

	// POST /<index>/_mget
	if len(parts) == 2 && parts[1] == "_mget" {
		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body)
		var docs []map[string]interface{}
		if ids, ok := body["ids"].([]interface{}); ok {
			for _, rawID := range ids {
				id := fmt.Sprintf("%v", rawID)
				doc, found := store.getDoc(indexName, id)
				entry := map[string]interface{}{
					"_index": indexName,
					"_id":    id,
					"found":  found,
				}
				if found {
					entry["_source"] = doc
				}
				docs = append(docs, entry)
			}
		}
		writeJSON(w, 200, map[string]interface{}{"docs": docs})
		return
	}

	if len(parts) < 3 {
		writeJSON(w, 400, map[string]string{"error": "invalid path"})
		return
	}

	operation := parts[1] // _create, _doc, _update, _source
	id := parts[2]

	switch r.Method {
	case http.MethodPost:
		if operation == "_create" {
			var body map[string]interface{}
			json.NewDecoder(r.Body).Decode(&body)
			_, exists := store.createDoc(indexName, id, body)
			if exists {
				writeJSON(w, 409, map[string]interface{}{
					"error": map[string]string{
						"type":   "version_conflict_engine_exception",
						"reason": fmt.Sprintf("document already exists, id=%s", id),
					},
				})
			} else {
				writeJSON(w, 201, map[string]interface{}{
					"_index":  indexName,
					"_id":     id,
					"result":  "created",
					"_shards": map[string]int{"total": 1, "successful": 1},
				})
			}
		} else if operation == "_update" {
			var body map[string]interface{}
			json.NewDecoder(r.Body).Decode(&body)
			doc, _ := body["doc"].(map[string]interface{})
			if store.updateDoc(indexName, id, doc) {
				writeJSON(w, 200, map[string]interface{}{
					"_index": indexName,
					"_id":    id,
					"result": "updated",
				})
			} else {
				writeJSON(w, 404, map[string]interface{}{"result": "not_found"})
			}
		}

	case http.MethodGet:
		doc, found := store.getDoc(indexName, id)
		if operation == "_source" {
			if found {
				writeJSON(w, 200, doc)
			} else {
				writeJSON(w, 404, map[string]interface{}{"found": false})
			}
		} else {
			writeJSON(w, 200, map[string]interface{}{
				"_index":  indexName,
				"_id":     id,
				"found":   found,
				"_source": doc,
			})
		}

	case http.MethodDelete:
		if store.deleteDoc(indexName, id) {
			writeJSON(w, 200, map[string]interface{}{
				"_index": indexName,
				"_id":    id,
				"result": "deleted",
			})
		} else {
			writeJSON(w, 404, map[string]interface{}{"result": "not_found"})
		}
	}
}

// ──────────────────────────────────────────
//  Banner
// ──────────────────────────────────────────

func printBanner() {
	fmt.Println(Yellow + `
  ███████╗██╗      █████╗ ███████╗████████╗██╗ ██████╗
  ██╔════╝██║     ██╔══██╗██╔════╝╚══██╔══╝██║██╔════╝
  █████╗  ██║     ███████║███████╗   ██║   ██║██║
  ██╔══╝  ██║     ██╔══██║╚════██║   ██║   ██║██║
  ███████╗███████╗██║  ██║███████║   ██║   ██║╚██████╗
  ╚══════╝╚══════╝╚═╝  ╚═╝╚══════╝   ╚═╝   ╚═╝ ╚═════╝` + Reset)
	fmt.Println(Bold + "  📖  Elasticsearch Learning Guide — Pertemuan 7 | Powered by Go" + Reset)
	fmt.Println(strings.Repeat("─", 68))
}

// ──────────────────────────────────────────
//  Mode 1 — Concepts
// ──────────────────────────────────────────

func showConcepts() {
	printBanner()
	fmt.Printf("\n%s🔍  WHAT IS ELASTICSEARCH?%s\n\n", Bold+Cyan, Reset)

	points := []struct{ icon, text string }{
		{"🗄️ ", "Database system yang menggunakan RESTful API"},
		{"⚡", "Dirancang untuk pencarian data yang sangat cepat"},
		{"🔓", "Open-source search and analytics engine"},
		{"📄", "Mendukung full-text search & analisis data skala besar secara real-time"},
		{"🏗️ ", "Dibangun di atas Apache Lucene"},
	}
	for _, p := range points {
		fmt.Printf("  %s  %s\n", p.icon, p.text)
	}

	fmt.Printf("\n%s🏛️  ARSITEKTUR ELASTICSEARCH%s\n\n", Bold+Green, Reset)
	fmt.Println(Cyan + `
  ┌──────────────────────────────────────────┐
  │           ELASTICSEARCH CLUSTER          │
  │                                          │
  │  ┌──────────┐ ┌──────────┐ ┌──────────┐ │
  │  │  NODE 1  │ │  NODE 2  │ │  NODE 3  │ │
  │  │ (Master) │ │  (Data)  │ │  (Data)  │ │
  │  └──────────┘ └──────────┘ └──────────┘ │
  │                                          │
  │  Setiap node menyimpan shard (pecahan    │
  │  data) dan bisa berperan sebagai master  │
  │  atau data node.                         │
  └──────────────────────────────────────────┘` + Reset)

	fmt.Printf("\n%s🔄  ELASTICSEARCH VS DATABASE%s\n\n", Bold+Yellow, Reset)
	headers := []string{"Database", "Elasticsearch"}
	rows := [][2]string{
		{"Database", "Index"},
		{"Tabel", "Index"},
		{"Column", "Field / Attribute"},
		{"Row / Record", "Document (JSON)"},
		{"Join", "Embedded Doc / Reference"},
		{"SQL", "JSON Query"},
	}
	fmt.Printf("  %s%-20s  %-25s%s\n", Bold, headers[0], headers[1], Reset)
	fmt.Println("  " + strings.Repeat("─", 48))
	for _, r := range rows {
		fmt.Printf("  %-20s  %s%-25s%s\n", r[0], Cyan, r[1], Reset)
	}
}

// ──────────────────────────────────────────
//  Mode 2 — Advantages & When to Use
// ──────────────────────────────────────────

func showAdvantages() {
	printBanner()
	fmt.Printf("\n%s✅  KEUNGGULAN ELASTICSEARCH%s\n\n", Bold+Green, Reset)

	advantages := []struct{ icon, title, desc string }{
		{"🔍", "Fast & Relevant Full-Text Search", "Pencarian teks penuh yang sangat cepat dan relevan"},
		{"📝", "Typo & Synonym Support", "Mendukung fuzzy search (typo) dan stemming"},
		{"📊", "Real-Time Analytics", "Analitik data secara real-time"},
		{"📡", "Horizontal Scalability", "Mudah discale secara horizontal"},
		{"🔧", "Complex & Flexible Queries", "Query yang kompleks dan fleksibel"},
		{"💪", "High Performance for Big Data", "Performa tinggi untuk volume data besar"},
	}
	for _, a := range advantages {
		fmt.Printf("  %s  %s%s%s\n      %s\n\n", a.icon, Bold+Cyan, a.title, Reset, a.desc)
	}

	fmt.Printf("%s🆚  ELASTICSEARCH VS MYSQL%s\n\n", Bold+Yellow, Reset)
	cols := []string{"Feature", "MySQL", "Elasticsearch"}
	rows := [][3]string{
		{"Full-text search", "Limited ❌", "Very powerful ✅"},
		{"Autocomplete", "Not native ❌", "Native support ✅"},
		{"Fuzzy search (typos)", "Difficult ❌", "Supported ✅"},
		{"Scalability", "Limited ❌", "Easy to scale ✅"},
		{"Text search performance", "Slower ❌", "Much faster ✅"},
	}
	fmt.Printf("  %s%-22s %-18s %-20s%s\n", Bold, cols[0], cols[1], cols[2], Reset)
	fmt.Println("  " + strings.Repeat("─", 62))
	for _, r := range rows {
		fmt.Printf("  %-22s %s%-18s%s %s%-20s%s\n", r[0], Red, r[1], Reset, Green, r[2], Reset)
	}

	fmt.Printf("\n\n%s🕐  KAPAN MENGGUNAKAN ELASTICSEARCH?%s\n\n", Bold+Magenta, Reset)
	cases := []struct{ icon, text string }{
		{"🛒", "Product search di e-commerce (Tokopedia, Bukalapak)"},
		{"📰", "Mesin pencari dokumen / artikel"},
		{"📈", "Monitoring dashboard & real-time analytics"},
		{"📋", "Log management (ELK Stack)"},
		{"💡", "Fitur autocomplete & search relevance"},
		{"🎬", "Movie/Video search (Netflix)"},
		{"❓", "Question search (StackOverflow)"},
	}
	for _, c := range cases {
		fmt.Printf("  %s  %s\n", c.icon, c.text)
	}
}

// ──────────────────────────────────────────
//  Mode 3 — Data Types
// ──────────────────────────────────────────

func showDataTypes() {
	printBanner()
	fmt.Printf("\n%s📦  TIPE DATA DI ELASTICSEARCH%s\n\n", Bold+Blue, Reset)

	types := []struct{ dtype, desc, example string }{
		{"String (text/keyword)", "Data teks untuk pencarian", `"name": "Buku Golang"`},
		{"Numeric (int/float/long)", "Angka: integer, long, float, double", `"price": 10000`},
		{"Date", "Tanggal dan waktu", `"created_at": "2024-04-19 23:01:10"`},
		{"Boolean", "Nilai true atau false", `"in_stock": true`},
		{"Geo-Point", "Data geospasial (lat, lon)", `"location": {"lat":1.09,"lon":104.01}`},
		{"Object", "Data nested/objek", `"address": {"city": "Jakarta"}`},
		{"Array", "Kumpulan nilai sejenis", `"tags": ["search","lucene"]`},
		{"Completion", "Optimized untuk autocomplete", `"suggest": {"input": ["Buku"]}`},
		{"Rank/Token", "Custom scoring & tokenisasi", `(advanced use)`},
	}

	fmt.Printf("  %s%-30s %-30s %-35s%s\n", Bold, "Type", "Deskripsi", "Contoh JSON", Reset)
	fmt.Println("  " + strings.Repeat("─", 96))
	for _, t := range types {
		fmt.Printf("  %s%-30s%s %-30s %s%-35s%s\n",
			Yellow, t.dtype, Reset, t.desc, Cyan, t.example, Reset)
	}

	fmt.Printf("\n%s🔄  DYNAMIC MAPPING (JSON → Elasticsearch)%s\n\n", Bold+Green, Reset)
	mappings := [][2]string{
		{"null", "Field tidak ditambahkan ke mapping"},
		{"true / false", "boolean"},
		{"double (angka desimal)", "float"},
		{"long (angka bulat)", "long"},
		{"array", "Tergantung tipe elemen pertama"},
		{"string (format tanggal)", "date (jika date_detection = true)"},
		{"string (angka)", "long/float (jika numeric_detection = true)"},
	}
	fmt.Printf("  %s%-30s → %s%s\n", Bold, "JSON Type", "Elasticsearch Type", Reset)
	fmt.Println("  " + strings.Repeat("─", 60))
	for _, m := range mappings {
		fmt.Printf("  %-30s %s→%s %s%s%s\n", m[0], Yellow, Reset, Cyan, m[1], Reset)
	}
}

// ──────────────────────────────────────────
//  Mode 4 — API Cheatsheet
// ──────────────────────────────────────────

func showAPICheatsheet() {
	printBanner()
	fmt.Printf("\n%s📋  ELASTICSEARCH REST API CHEATSHEET%s\n", Bold+Magenta, Reset)
	fmt.Printf("  %sBase URL: http://localhost:9200%s\n\n", White, Reset)

	type apiEntry struct {
		method, endpoint, desc, curl string
	}

	sections := []struct {
		title   string
		entries []apiEntry
	}{
		{
			"🗂️  INDEX API",
			[]apiEntry{
				{"PUT", "/{index}", "Buat index baru",
					`curl -X PUT 'http://localhost:9200/products'`},
				{"GET", "/{index}", "Info index",
					`curl 'http://localhost:9200/products'`},
				{"GET", "/_cat/indices?v", "List semua index",
					`curl 'http://localhost:9200/_cat/indices?v'`},
				{"DELETE", "/{index}", "Hapus index",
					`curl -X DELETE 'http://localhost:9200/products'`},
			},
		},
		{
			"📄  DOCUMENT API",
			[]apiEntry{
				{"POST", "/{index}/_create/{id}", "Tambah dokumen (aman)",
					`curl -X POST 'http://localhost:9200/products/_create/1' \` + "\n" +
						`       -H 'Content-Type: application/json' \` + "\n" +
						`       -d '{"name":"Buku","price":10000,"created_at":"2024-04-19 23:01:10"}'`},
				{"GET", "/{index}/_doc/{id}", "Ambil dokumen + metadata",
					`curl 'http://localhost:9200/products/_doc/1'`},
				{"GET", "/{index}/_source/{id}", "Ambil dokumen saja (tanpa metadata)",
					`curl 'http://localhost:9200/products/_source/1'`},
				{"POST", "/{index}/_mget", "Ambil banyak dokumen sekaligus",
					`curl -X POST 'http://localhost:9200/products/_mget' \` + "\n" +
						`       -H 'Content-Type: application/json' \` + "\n" +
						`       -d '{"ids":[1,2]}'`},
				{"POST", "/{index}/_update/{id}", "Update field tertentu",
					`curl -X POST 'http://localhost:9200/products/_update/1' \` + "\n" +
						`       -H 'Content-Type: application/json' \` + "\n" +
						`       -d '{"doc":{"price":5000}}'`},
				{"DELETE", "/{index}/_doc/{id}", "Hapus dokumen",
					`curl -X DELETE 'http://localhost:9200/products/_doc/1'`},
			},
		},
		{
			"🔍  SEARCH & PAGINATION API",
			[]apiEntry{
				{"POST", "/{index}/_search", "Search berdasarkan field",
					`curl -X POST 'http://localhost:9200/products/_search' \` + "\n" +
						`       -H 'Content-Type: application/json' \` + "\n" +
						`       -d '{"query":{"match":{"name":"Buku"}}}'`},
				{"POST", "/{index}/_search", "Search dengan pagination",
					`curl -X POST 'http://localhost:9200/products/_search' \` + "\n" +
						`       -H 'Content-Type: application/json' \` + "\n" +
						`       -d '{"query":{"match":{"name":"Buku"}},"from":0,"size":5}'`},
			},
		},
		{
			"⚙️  MAPPING API",
			[]apiEntry{
				{"PUT", "/{index}/_mapping", "Set date detection",
					`curl -X PUT 'http://localhost:9200/products/_mapping' \` + "\n" +
						`       -H 'Content-Type: application/json' \` + "\n" +
						`       -d '{"date_detection":true,"dynamic_date_formats":["YYYY-MM-dd HH:mm:ss"]}'`},
				{"PUT", "/{index}/_mapping", "Enable numeric detection",
					`curl -X PUT 'http://localhost:9200/products/_mapping' \` + "\n" +
						`       -H 'Content-Type: application/json' \` + "\n" +
						`       -d '{"numeric_detection":true}'`},
				{"GET", "/{index}/_mapping", "Lihat semua mapping",
					`curl 'http://localhost:9200/products/_mapping'`},
			},
		},
	}

	for _, section := range sections {
		fmt.Printf("\n%s%s%s\n", Bold+Green, section.title, Reset)
		fmt.Println("  " + strings.Repeat("─", 64))
		for _, e := range section.entries {
			var color string
			switch e.method {
			case "GET":
				color = Green
			case "POST":
				color = Yellow
			case "PUT":
				color = Blue
			case "DELETE":
				color = Red
			}
			fmt.Printf("\n  %s%s%-8s%s%s%s\n", Bold+color, "[", e.method, "]", Reset, " "+e.desc)
			fmt.Printf("  %s%s %s%s\n", White, e.method, e.endpoint, Reset)
			lines := strings.Split(e.curl, "\n")
			for i, line := range lines {
				if i == 0 {
					fmt.Printf("  %s$ %s%s\n", Cyan, line, Reset)
				} else {
					fmt.Printf("  %s  %s%s\n", Cyan, line, Reset)
				}
			}
		}
	}
}

// ──────────────────────────────────────────
//  Mode 5 — Simulate ES Server
// ──────────────────────────────────────────

func startSimulator(port string) {
	printBanner()
	fmt.Printf("\n%s🚀  ELASTICSEARCH SIMULATOR MODE%s\n\n", Bold+Yellow, Reset)
	fmt.Printf("  %sSimulator ini meniru Elasticsearch REST API tanpa perlu install ES!%s\n", White, Reset)
	fmt.Printf("  %sData disimpan di memory Go (in-memory store).%s\n\n", White, Reset)

	routes := []struct{ method, path, desc string }{
		{"GET", "/", "Cluster info"},
		{"GET", "/_cat/indices?v", "List semua index"},
		{"PUT", "/{index}", "Buat index"},
		{"DELETE", "/{index}", "Hapus index"},
		{"POST", "/{index}/_create/{id}", "Tambah dokumen"},
		{"GET", "/{index}/_doc/{id}", "Ambil dokumen"},
		{"GET", "/{index}/_source/{id}", "Ambil source saja"},
		{"POST", "/{index}/_mget", "Multi get dokumen"},
		{"POST", "/{index}/_update/{id}", "Update dokumen"},
		{"DELETE", "/{index}/_doc/{id}", "Hapus dokumen"},
		{"POST", "/{index}/_search", "Search dokumen"},
	}
	for _, r := range routes {
		var c string
		switch r.method {
		case "GET":
			c = Green
		case "POST":
			c = Yellow
		case "PUT":
			c = Blue
		case "DELETE":
			c = Red
		}
		fmt.Printf("  %s%-8s%s http://localhost:%s%s %s\n", Bold+c, r.method, Reset, port, r.path, r.desc)
	}

	fmt.Printf("\n  %s📡 Simulator berjalan di http://localhost:%s%s\n", Bold+Yellow, port, Reset)
	fmt.Printf("  %sCoba: curl -X PUT http://localhost:%s/products%s\n\n", Cyan, port, Reset)
	fmt.Printf("  Tekan %sCTRL+C%s untuk berhenti.\n\n", Bold, Reset)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" {
			rootHandler(w, r)
			return
		}
		if strings.HasPrefix(path, "/_cat/indices") {
			catIndicesHandler(w, r)
			return
		}
		indexHandler(w, r)
	})

	if err := http.ListenAndServe(":"+port, mux); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// ──────────────────────────────────────────
//  Mode 6 — Demo (auto test all APIs)
// ──────────────────────────────────────────

func runDemo(port string) {
	base := "http://localhost:" + port
	client := &http.Client{Timeout: 3 * time.Second}

	type step struct {
		desc, method, url, body string
	}
	steps := []step{
		{"Cek status cluster", "GET", base + "/", ""},
		{"Buat index 'products'", "PUT", base + "/products", ""},
		{"Tambah dokumen id=1", "POST", base + "/products/_create/1",
			`{"name":"Buku Golang","price":85000,"category":"programming","in_stock":true}`},
		{"Tambah dokumen id=2", "POST", base + "/products/_create/2",
			`{"name":"Laptop Gaming","price":15000000,"category":"electronics","in_stock":false}`},
		{"Tambah dokumen id=3", "POST", base + "/products/_create/3",
			`{"name":"Buku Python","price":75000,"category":"programming","in_stock":true}`},
		{"Get dokumen id=1", "GET", base + "/products/_doc/1", ""},
		{"Get source id=2", "GET", base + "/products/_source/2", ""},
		{"Multi get id=1,2", "POST", base + "/products/_mget", `{"ids":["1","2"]}`},
		{"Search 'Buku'", "POST", base + "/products/_search",
			`{"query":{"match":{"name":"Buku"}}}`},
		{"Search dengan pagination", "POST", base + "/products/_search",
			`{"query":{"match":{"name":"Buku"}},"from":0,"size":1}`},
		{"Update harga id=1", "POST", base + "/products/_update/1", `{"doc":{"price":79000}}`},
		{"Get id=1 setelah update", "GET", base + "/products/_doc/1", ""},
		{"Hapus dokumen id=2", "DELETE", base + "/products/_doc/2", ""},
		{"List semua index", "GET", base + "/_cat/indices?v", ""},
		{"Hapus index 'products'", "DELETE", base + "/products", ""},
	}

	printBanner()
	fmt.Printf("\n%s🤖  AUTO DEMO — Menguji semua API ke simulator%s\n", Bold+Cyan, Reset)
	fmt.Printf("  %sTarget: %s%s\n\n", White, base, Reset)

	for i, s := range steps {
		fmt.Printf("  %s[%2d]%s %s%s%s → %s\n", Bold+Magenta, i+1, Reset, Bold+Yellow, s.method, Reset, s.desc)

		var reqBody *strings.Reader
		if s.body != "" {
			reqBody = strings.NewReader(s.body)
		} else {
			reqBody = strings.NewReader("")
		}

		req, _ := http.NewRequest(s.method, s.url, reqBody)
		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			fmt.Printf("       %s❌ Error: %v%s\n\n", Red, err, Reset)
			continue
		}

		var result interface{}
		json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()

		pretty, _ := json.MarshalIndent(result, "       ", "  ")
		statusColor := Green
		if resp.StatusCode >= 400 {
			statusColor = Red
		}
		fmt.Printf("       %sHTTP %d%s\n", Bold+statusColor, resp.StatusCode, Reset)
		fmt.Printf("       %s%s%s\n\n", Cyan, string(pretty), Reset)
		time.Sleep(50 * time.Millisecond)
	}

	fmt.Println(strings.Repeat("─", 68))
	fmt.Printf("  %s✅ Demo selesai! Semua API Elasticsearch berhasil diuji.%s\n\n", Bold+Green, Reset)
}

// ──────────────────────────────────────────
//  Help
// ──────────────────────────────────────────

func showHelp() {
	printBanner()
	fmt.Printf("\n  %sUsage:%s  go run main.go [command]\n\n", Bold, Reset)
	cmds := []struct{ cmd, desc string }{
		{"concepts", "Apa itu Elasticsearch? Arsitektur & perbandingan dengan DB"},
		{"advantages", "Keunggulan ES, perbandingan dengan MySQL, kapan pakai ES"},
		{"datatypes", "Tipe data di Elasticsearch & Dynamic Mapping"},
		{"api", "Cheatsheet lengkap semua REST API + contoh curl"},
		{"simulate [port]", "Jalankan simulator Elasticsearch (default: 9200)"},
		{"demo [port]", "Auto-demo semua API ke simulator (jalankan simulate dulu)"},
		{"help", "Tampilkan bantuan ini"},
	}
	fmt.Println("  Commands:")
	for _, c := range cmds {
		fmt.Printf("    %s%-22s%s  %s\n", Cyan+Bold, c.cmd, Reset, c.desc)
	}
	fmt.Println()
	fmt.Println("  Contoh workflow lengkap:")
	fmt.Printf("    %s# Terminal 1 — jalankan simulator%s\n", Yellow, Reset)
	fmt.Printf("    %sgo run main.go simulate 9200%s\n\n", Yellow, Reset)
	fmt.Printf("    %s# Terminal 2 — jalankan demo otomatis%s\n", Yellow, Reset)
	fmt.Printf("    %sgo run main.go demo 9200%s\n\n", Yellow, Reset)
	fmt.Printf("    %s# Atau pakai curl manual:%s\n", Yellow, Reset)
	fmt.Printf("    %scurl -X PUT http://localhost:9200/products%s\n", Yellow, Reset)
	fmt.Printf("    %scurl -X POST http://localhost:9200/products/_create/1 -H 'Content-Type: application/json' -d '{\"name\":\"Buku\",\"price\":10000}' %s\n\n", Yellow, Reset)
}

// ──────────────────────────────────────────
//  Main
// ──────────────────────────────────────────

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		showHelp()
		return
	}

	getPort := func(defaultPort string) string {
		if len(args) > 1 {
			return args[1]
		}
		return defaultPort
	}

	switch args[0] {
	case "concepts":
		showConcepts()
	case "advantages":
		showAdvantages()
	case "datatypes":
		showDataTypes()
	case "api":
		showAPICheatsheet()
	case "simulate":
		startSimulator(getPort("9200"))
	case "demo":
		runDemo(getPort("9200"))
	case "help", "--help", "-h":
		showHelp()
	default:
		fmt.Printf("\n  %sUnknown command: %s%s\n", Red, args[0], Reset)
		showHelp()
		os.Exit(1)
	}
}
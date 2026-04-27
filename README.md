# 🔍 Elasticsearch Guide

> **Tugas Pertemuan 7** — Elasticsearch  
> Program CLI interaktif + **Elasticsearch Simulator** berbasis **Go (Golang)**

---

## 📖 Deskripsi

**Elasticsearch Guide** adalah program CLI + HTTP Server berbasis **Go** yang menjelaskan konsep Elasticsearch secara interaktif, sekaligus menyediakan **simulator Elasticsearch** yang bisa digunakan tanpa install Elasticsearch sungguhan.

> 💡 Program ini membuktikan keunggulan Go: built-in HTTP server, concurrency (sync.RWMutex), dan JSON encoding — semua tanpa library eksternal.

---

## 🎯 Fitur Utama

| Mode | Deskripsi |
|---|---|
| `concepts` | Apa itu ES? Arsitektur, perbandingan ES vs Database |
| `advantages` | Keunggulan ES, ES vs MySQL, kapan pakai ES |
| `datatypes` | Semua tipe data ES + Dynamic Mapping |
| `api` | Cheatsheet lengkap REST API + contoh curl |
| `simulate` | 🌟 **Fake ES server** yang merespons seperti Elasticsearch asli |
| `demo` | Auto-test semua API ke simulator secara otomatis |

---

## 🚀 Cara Menjalankan

### Prerequisites
- [Go](https://go.dev/dl/) versi 1.21+

### Clone & Run
```bash
git clone https://github.com/R4hm4tHid4y4t/elasticsearch-guide.git
cd elasticsearch-guide

go run main.go help
```

---

## 📋 Semua Perintah

```bash
go run main.go concepts       # Konsep dasar Elasticsearch
go run main.go advantages     # Keunggulan & perbandingan dengan MySQL
go run main.go datatypes      # Tipe data & Dynamic Mapping
go run main.go api            # Cheatsheet REST API lengkap
go run main.go simulate       # Jalankan ES Simulator (port 9200)
go run main.go simulate 9300  # ES Simulator di port custom
go run main.go demo           # Auto-demo semua API (butuh simulator aktif)
```

---

## 📸 Demo

### 1. Concepts
```bash
go run main.go concepts
```
> Output tersedia di: `assets/concepts.txt`

---

### 2. Advantages
```bash
go run main.go advantages
```
> Output tersedia di: `assets/advantages.txt`

---

### 3. Data Types
```bash
go run main.go datatypes
```
> Output tersedia di: `assets/datatypes.txt`

---

### 4. API Cheatsheet
```bash
go run main.go api
```
> Output tersedia di: `assets/api.txt`

---

### 5. Elasticsearch Simulator

**Terminal 1** — Jalankan simulator:
```bash
go run main.go simulate 9200
```
> Output tersedia di: `assets/Simulator.txt`

---

### 6. Auto Demo

**Terminal 2** — Jalankan auto-demo (simulator harus aktif):
```bash
go run main.go demo 9200
```
> Output tersedia di: `assets/Auto Demo.txt`

Demo ini secara otomatis menguji **15 operasi** sekaligus:
- Cek status cluster
- Buat index
- Tambah 3 dokumen
- Get dokumen & source
- Multi get
- Search & pagination
- Update dokumen
- Hapus dokumen
- List index
- Hapus index

---

### 7. Curl Manual Demo

**Windows (PowerShell) — gunakan `curl.exe`:**
```bash
# Buat index
curl.exe -X PUT http://localhost:9200/products

# Tambah dokumen (simpan JSON ke file terlebih dahulu)
curl.exe -X POST http://localhost:9200/products/_create/1 -H "Content-Type: application/json" -d "@doc1.json"

# Search
curl.exe -X POST http://localhost:9200/products/_search -H "Content-Type: application/json" -d "@search.json"

# Update
curl.exe -X POST http://localhost:9200/products/_update/1 -H "Content-Type: application/json" -d "@update.json"

# Hapus dokumen
curl.exe -X DELETE http://localhost:9200/products/_doc/2

# Get source
curl.exe http://localhost:9200/products/_source/1

# List index
curl.exe http://localhost:9200/_cat/indices?v
```
> Output tersedia di: `assets/curl-demo.txt`

> ⚠️ **Catatan Windows:** Di PowerShell, gunakan `curl.exe` (bukan `curl`) karena `curl` adalah alias dari `Invoke-WebRequest`. Untuk body JSON, simpan ke file `.json` lalu gunakan `-d "@namafile.json"`.

---

## 🌐 Elasticsearch Simulator Endpoints

Simulator berjalan di `http://localhost:9200` dan mendukung semua endpoint berikut:

| Method | Endpoint | Deskripsi |
|---|---|---|
| GET | `/` | Cluster info |
| GET | `/_cat/indices?v` | List semua index |
| PUT | `/{index}` | Buat index baru |
| DELETE | `/{index}` | Hapus index |
| POST | `/{index}/_create/{id}` | Tambah dokumen (aman) |
| GET | `/{index}/_doc/{id}` | Ambil dokumen + metadata |
| GET | `/{index}/_source/{id}` | Ambil source saja |
| POST | `/{index}/_mget` | Multi get dokumen |
| POST | `/{index}/_update/{id}` | Update field tertentu |
| DELETE | `/{index}/_doc/{id}` | Hapus dokumen |
| POST | `/{index}/_search` | Search dokumen |

---

## 🧩 Konsep Elasticsearch yang Dibahas

### Elasticsearch vs Database

| Database | Elasticsearch |
|---|---|
| Database | Index |
| Tabel | Index |
| Column | Field / Attribute |
| Row / Record | Document (JSON) |
| Join | Embedded Doc / Reference |
| SQL | JSON Query |

### Tipe Data Utama

| Tipe | Contoh |
|---|---|
| String (text) | `"name": "Buku Golang"` |
| Numeric (long/float) | `"price": 85000` |
| Date | `"created_at": "2024-04-19 23:01:10"` |
| Boolean | `"in_stock": true` |
| Geo-Point | `"location": {"lat": -6.2, "lon": 106.8}` |
| Object | `"address": {"city": "Jakarta"}` |
| Array | `"tags": ["search", "lucene"]` |

### Dynamic Mapping

Elasticsearch secara otomatis mendeteksi tipe data:

```
null                  → Field tidak ditambahkan ke mapping
true / false          → boolean
double (angka desimal)→ float
long (angka bulat)    → long
array                 → Tergantung tipe elemen pertama
string (tgl)          → date (jika date_detection = true)
string (angka)        → long/float (jika numeric_detection = true)
```

---

## 📁 Struktur Proyek

```
elasticsearch-guide/
├── assets/
│   ├── concepts.txt
│   ├── advantages.txt
│   ├── datatypes.txt
│   ├── api.txt
│   ├── Simulator.txt
│   ├── Auto Demo.txt
│   └── curl-demo.txt
├── main.go
├── go.mod
└── README.md
```

---

## 🏢 Real-World Use Cases (dari slide)

| Perusahaan | Penggunaan |
|---|---|
| **Tokopedia / Bukalapak** | Product search di e-commerce |
| **Netflix** | Movie & content search |
| **StackOverflow** | Question & answer search |
| **Kibana (ELK Stack)** | Log & metric visualization |

---

## 📚 Referensi

- [Elasticsearch Official Docs](https://elastic.co/docs/solutions/search)
- [Elastic YouTube Channel](https://www.youtube.com/@Elastic)
- [Programmer Zaman Now](https://www.youtube.com/@ProgrammerZamanNow)
- Slide Pertemuan 7: *Elasticsearch*

---

## 👨‍💻 Dibuat dengan ❤️ dan Go

```
"Elasticsearch is a distributed, RESTful search and analytics engine
 capable of solving a growing number of use cases." — Elastic.co
```
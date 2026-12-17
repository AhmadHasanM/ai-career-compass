# PRD: AI Career Compass

| | |
| --- | --- |
| Pemilik | Ahmad Hasan |
| Status | Draft v2. Fase 1 sudah dibangun, Fase 2 direncanakan. |
| Tanggal | 17 Desember 2026 |
| Cakupan | Role **AI Engineer**, lowongan di Indonesia |
| Basis kode | Branch `staging` (Sprint 1–7) |

## 1. Ringkasan

AI Career Compass membantu orang yang ingin menjadi AI Engineer di Indonesia menjawab dua pertanyaan: "Lowongan mana yang cocok untuk saya sekarang?" dan "Apa yang harus saya pelajari supaya lolos lowongan itu?".

User mengisi skill yang sudah dikuasai. Aplikasi menampilkan lowongan AI Engineer asli di Indonesia, masing-masing dengan link ke halaman lowongan aslinya. Di halaman detail lowongan, user menjalankan analisis gap: skill mana yang sudah cocok, mana yang perlu ditingkatkan, dan mana yang belum ada. Dari gap itu aplikasi menyusun urutan belajar. User juga bisa menempel link lowongan yang ditemukan sendiri untuk dianalisis dengan cara yang sama. Chat menjawab pertanyaan karier berdasarkan skill user, konteks yang user berikan, dan data lowongan, dengan sitasi ke lowongan sumbernya.

Prinsip utama: **setiap rekomendasi bisa ditelusuri ke lowongan asli.** Tidak ada lowongan karangan, dan tidak ada skill yang direkomendasikan tanpa bukti dari data.

## 2. Masalah

- Roadmap belajar AI di internet umumnya opini satu orang dan tidak mencerminkan apa yang diminta perusahaan di Indonesia.
- Lowongan AI Engineer tersebar di banyak platform. Untuk membandingkan skill sendiri dengan satu lowongan, orang harus membaca kualifikasi satu per satu dan menebak apa yang kurang.
- Setelah tahu skill yang kurang, orang masih bingung urutannya, misalnya belajar RAG sebelum paham embeddings dan Python.

## 3. Target pengguna

| Persona | Kondisi | Yang dibutuhkan |
| --- | --- | --- |
| Fresh graduate IT/SI | Bisa Python dasar, belum pernah kerja di AI | Lowongan level intern/junior, urutan belajar dari fondasi |
| Software engineer yang pindah jalur | Kuat di backend/web, lemah di ML/LLM | Gap yang spesifik ke skill LLM, materi yang tidak mengulang dasar pemrograman |
| Data analyst / data scientist | Kuat di data dan ML klasik | Gap ke LLM engineering, deployment, dan MLOps |

Persona utama adalah **fresh graduate**.

## 4. Kondisi saat ini (Fase 1, branch `staging`)

### Sudah dibangun

| Area | Isi | Lokasi utama |
| --- | --- | --- |
| Profil | Sesi anonim, pendidikan, pekerjaan, target role, jam belajar per minggu, skill dari taxonomy beserta level | `backend/internal/service/profile.go`, `frontend/app/page.tsx` |
| Market insight | Top skill per role dengan n lowongan, tanggal snapshot, filter level, dan daftar lowongan asal tiap persentase | `service/insights.go`, `frontend/app/dashboard` |
| Skill gap pasar | Skill dengan `demand_pct ≥ 20%` yang belum dimiliki, diurutkan skor prioritas | `ComputeGap` di `service/insights.go`, `frontend/app/gap` |
| Roadmap | Topological sort atas prasyarat (maksimal 20 node), LLM hanya menjelaskan, ada fallback saat LLM mati | `service/roadmap.go`, `service/toposort.go`, `frontend/app/roadmap` |
| Chat RAG | Hybrid retrieval (vektor + full-text, RRF), sitasi `[n]`, streaming SSE, riwayat | `ai-service/src/chat`, `service/chat.go`, `frontend/app/chat` |
| Ingestion | `add_job.py` (tempel teks di terminal) → `ingest_cli send` → `POST /api/admin/jobs` → ekstraksi LLM, normalisasi, chunking, embedding, refresh `skill_demand` | `ai-service/scripts`, `ai-service/src/ingestion` |
| Sumber belajar | 98 sumber terkurasi dengan URL yang sudah dicek | `data/resources/learning_resources.yaml` |
| Design system | Evidence Ledger | `frontend/DESIGN.md` |
| Test | 71 test Go, 77 test Python | |

### Celah yang ditutup Fase 2

1. **Tidak ada data lowongan asli.** `data/raw_jobs/` kosong. Data yang dipakai saat mengukur metrik di README kemungkinan hasil generate, jadi semua angka market insight dan metrik kualitas harus diukur ulang dengan data asli.
2. **Analisis gap hanya per role**, belum per lowongan.
3. **Tidak ada menu lowongan** maupun halaman detail lowongan.
4. **Menambah lowongan hanya lewat terminal** oleh admin.
5. **Chat belum memakai konteks bebas dari user** dan belum tahu lowongan mana yang sedang dibuka.
6. **Ekstraksi belum menyimpan kutipan bukti** untuk setiap skill.
7. **Link lowongan tidak pernah dicek ulang**, sehingga lowongan yang sudah ditutup tetap tampil.

## 5. Tujuan dan bukan tujuan Fase 2

### Tujuan

1. Minimal **100 lowongan AI Engineer asli di Indonesia** di database, semuanya dengan link sumber yang valid.
2. Menu lowongan dengan pencarian, filter, dan skor kecocokan dengan profil user.
3. Analisis gap dan roadmap **per lowongan**, dengan bukti kutipan dari teks lowongan.
4. User bisa menganalisis lowongan dari link yang ia temukan sendiri.
5. Chat memakai skill user, konteks bebas, dan lowongan yang sedang dibuka.
6. Metrik kualitas (akurasi ekstraksi, kualitas chat) diukur dengan data asli.

### Bukan tujuan

- Role selain AI Engineer di UI dan evaluasi.
- Melamar kerja dari dalam aplikasi. User selalu diarahkan ke lowongan asli.
- Akun dan login.
- Parsing CV otomatis.
- Scraping platform yang melarangnya (bagian 6.1).
- Connector Jooble, ditunda sampai aplikasi di-deploy (bagian 6.2).

## 6. Kebutuhan fungsional Fase 2

### 6.1 Sumber lowongan

**Temuan uji coba (17 Desember 2026).** API publik Greenhouse, Lever, dan Ashby dicoba pada sekitar 200 nama perusahaan teknologi lokal dan global. Hasilnya: 74 job board ditemukan, 24 lowongan berlokasi di Indonesia, dan **0 lowongan AI di Indonesia**. Lowongan AI remote yang terbuka untuk kawasan Asia hanya 5, dan hampir semuanya bukan AI Engineer. Perusahaan Indonesia umumnya memasang lowongan di JobStreet, Glints, LinkedIn, Kalibrr, atau situs karier sendiri. Connector ATS tetap dibuat (6.2a) karena gratis, legal, tanpa pendaftaran, dan memberi teks lengkap, tetapi hasilnya diperkirakan hanya beberapa lowongan remote per bulan.

**LinkedIn, JobStreet, dan Glints tidak bisa diambil otomatis.** Ketentuan layanan ketiganya melarang pengambilan data otomatis, dan tidak ada API publik untuk membaca lowongan. LinkedIn hanya menyediakan API untuk *memasang* lowongan bagi partner, dan sedang tidak menerima partner baru.

**Sumber yang dipakai**

| Sumber | Cara masuk | Isi | Peran |
| --- | --- | --- | --- |
| **Tempel link oleh user** (6.6) | User menempel URL, plus teks lowongan jika server tidak boleh atau tidak bisa membuka halamannya | Teks lengkap | Sumber utama analisis per lowongan. Lowongan bersifat pribadi sampai disetujui admin. |
| **Import cepat oleh admin** (6.8) | Form web: URL dan teks lowongan | Teks lengkap | Sumber utama daftar lowongan publik |
| **Job board ATS** (6.2a): Greenhouse, Lever, Ashby | `ingest_cli.py ats` atas daftar perusahaan di `data/ats/boards.yaml` | Teks lengkap, link ke halaman lowongan di job board perusahaan | Lowongan publik otomatis: AI/ML/data yang berlokasi di Indonesia atau remote terbuka untuk Asia/global |
| **Jooble REST API** (6.2, ditunda) | Pencarian terjadwal | Judul, perusahaan, lokasi, gaji, nama sumber asli, **cuplikan** deskripsi, link ke halaman lowongan **di Jooble** | Menemukan lowongan baru. Admin melengkapi teks untuk lowongan yang layak. |
| `add_job.py` dan `data/raw_jobs/` | Terminal (sudah ada) | Teks lengkap | Tetap didukung |

**Jooble REST API** (ditunda): gratis 100 request per hari per key dan satu key per negara. Pendaftaran key meminta website tempat hasil ditampilkan, jadi baru dilakukan setelah aplikasi di-deploy. Key didaftarkan sendiri oleh pemilik project lewat `id.jooble.org/api/about`. Ketentuan layanannya (atribusi, cara menampilkan hasil) harus dibaca sebelum integrasi.

### 6.2a Connector job board ATS

- **F-ATS-1.** `ingest_cli.py ats` membaca daftar job board dari `data/ats/boards.yaml` (`ats`, `board`, `company`) dan memanggil API publik resmi: Greenhouse Job Board API (`?content=true`), Lever Postings API, dan Ashby Posting API.
- **F-ATS-2.** Judul disaring dengan kata kunci AI/ML/data, dan judul non-teknis (sales, marketing, recruiter, legal, operations, dan sejenisnya) dibuang. Lokasi harus di Indonesia, atau remote dengan wilayah Asia/APAC/global.
- **F-ATS-3.** Lowongan yang lolos dikirim lewat `POST /api/admin/jobs` dengan `source_name` nama ATS, `company` dari daftar, dan `source_url` halaman lowongan di job board. Duplikat ditolak lewat `canonical_url`.
- **F-ATS-4.** `--dry-run` menampilkan lowongan yang relevan tanpa mengirim. Ringkasan run: jumlah diperiksa, dibuang per alasan, dibuat, dan duplikat. Penjadwalan harian menyusul di Sprint 12 bersama verifikasi link.
- Run pertama (17 Desember 2026): 63 job board, 10.487 lowongan diperiksa, 3 relevan.

### 6.2 Connector Jooble (ditunda)

- **F-JB-1.** Pencarian terjadwal sekali sehari dengan beberapa kata kunci (AI Engineer, Machine Learning Engineer, LLM Engineer, GenAI Engineer, dan sejenisnya) dan lokasi Indonesia. Target pemakaian di bawah 30 request per hari.
- **F-JB-2.** Hasil disimpan dengan `text_completeness = 'snippet'` dan `jooble_id` untuk deduplikasi.
- **F-JB-3.** Judul disaring dengan daftar kata kunci AI. Yang lolos masuk antrean admin "Perlu dilengkapi". Admin membuka link, menyalin teks lengkap, lalu lowongan diproses seperti import cepat.
- **F-JB-4.** Lowongan berstatus `snippet` tampil di menu lowongan dengan label "Ringkasan, baca detail di sumber asli", tapi tidak dipakai untuk statistik, analisis gap, maupun retrieval chat.
- **F-JB-5.** Setiap run dicatat di `ingestion_runs`: jumlah ditemukan, baru, duplikat, ditolak, gagal, dan durasi.
- **F-JB-6.** Atribusi "via Jooble" ditampilkan di setiap lowongan dari Jooble.

### 6.3 Menu lowongan

- **F-JL-1.** Halaman baru `/jobs` dengan item nav **Lowongan** di sidebar, setelah Profil.
- **F-JL-2.** Pencarian teks atas judul, perusahaan, dan isi lowongan. Versi pertama memakai pencocokan kata kunci (`ILIKE`), karena katalog masih kecil dan pencarian ini harus jalan tanpa ai-service. Hybrid search dipertimbangkan lagi setelah data mencapai ratusan lowongan.
- **F-JL-3.** Filter: lokasi, tipe kerja, level, skill tertentu, dan sumber.
- **F-JL-4.** Urutan: paling cocok dengan profil (default jika profil sudah diisi), terbaru, dan paling sedikit skill wajib yang belum dikuasai.
- **F-JL-5.** Setiap kartu menampilkan judul, perusahaan, lokasi, level, tanggal posting, skor kecocokan, tiga skill wajib teratas dengan status dimiliki/gap (gaya chip skill di `DESIGN.md`), dan tombol "Lihat lowongan asli".
- **F-JL-6.** Hanya lowongan publik, aktif, dan relevan yang tampil. Lowongan pribadi milik user tampil di tab terpisah "Lowongan saya".
- **F-JL-7. "Cari juga di…".** Tombol yang membuka pencarian dengan kata kunci yang sama di LinkedIn, JobStreet, dan Glints di tab baru, tanpa mengambil data apa pun. Di dekatnya ada ajakan: "Ketemu lowongan menarik? Tempel link-nya untuk dianalisis."

### 6.4 Detail lowongan

- **F-JD-1.** Halaman `/jobs/[id]` berisi teks lowongan apa adanya, metadata, sumber, label "Diverifikasi X jam lalu", dan tombol "Lihat lowongan asli" (tab baru).
- **F-JD-2.** Skill hasil ekstraksi tampil sebagai chip. Saat chip disorot, kutipan buktinya di teks lowongan ikut disorot.
- **F-JD-3.** Lowongan yang sudah `expired` diberi banner "Lowongan ini kemungkinan sudah ditutup". Analisis gap tetap bisa dipakai.
- **F-JD-4.** Tiga sampai lima lowongan serupa berdasarkan kemiripan set skill.
- **F-JD-5.** Tombol "Tanya tentang lowongan ini" membuka chat dengan konteks lowongan ini.

### 6.5 Analisis gap dan roadmap per lowongan

Analisis gap per role yang sudah ada tetap dipertahankan sebagai "Skill gap pasar". Fase 2 menambah analisis untuk satu lowongan.

**Level yang diharapkan** diturunkan dari level lowongan:

| Level lowongan | Level minimal untuk skill wajib |
| --- | --- |
| intern, junior | beginner |
| mid | intermediate |
| senior, lead | advanced |
| tidak diketahui | intermediate |

Untuk skill opsional, level apa pun dianggap cukup.

**Status per skill**

| Status | Kondisi |
| --- | --- |
| Sudah cocok | User punya skill ini dengan level minimal sama dengan yang diharapkan |
| Perlu ditingkatkan | User punya skill ini, tapi levelnya di bawah yang diharapkan |
| Belum dikuasai | User tidak punya skill ini |

**Skor kecocokan** (0–100): skill wajib berbobot 2 dan opsional berbobot 1. "Sudah cocok" bernilai 1, "perlu ditingkatkan" 0,5, dan "belum dikuasai" 0. Skor = Σ(nilai × bobot) ÷ Σ bobot × 100.

**Roadmap per lowongan**: target = skill "belum dikuasai" dan "perlu ditingkatkan" (maks. 15, wajib dulu lalu demand pasar), ditambah prasyarat yang belum dimiliki. Setiap node membawa catatan konteks (wajib/opsional, level sekarang vs yang diharapkan) ke LLM. Penjelasan LLM yang menyebut persentase untuk node tanpa data permintaan pasar ditolak dan diganti penjelasan bawaan.

**Kebutuhan**

- **F-GA-1.** Hasil dikelompokkan per status, dipisah wajib dan opsional, dengan skor kecocokan di atas.
- **F-GA-2.** Setiap skill menampilkan kutipan bukti dari lowongan dan `demand_pct` skill itu di seluruh lowongan AI Engineer, lengkap dengan n dan tanggal snapshot sesuai prinsip `DESIGN.md`.
- **F-GA-3.** Dihitung deterministik di backend tanpa LLM, < 300 ms. Skor kecocokan di menu lowongan memakai fungsi yang sama.
- **F-GA-4.** Tombol "Buat rencana belajar untuk lowongan ini".
- **F-RM-1.** Roadmap per lowongan memakai mesin roadmap yang sudah ada (`RoadmapService`). Bedanya, targetnya skill berstatus "belum dikuasai" dan "perlu ditingkatkan" dari lowongan itu, bukan gap pasar. Prasyarat yang belum dikuasai ikut ditambahkan.
- **F-RM-2.** Urutan target: wajib sebelum opsional, lalu `demand_pct` tertinggi. Batas 20 node tetap berlaku.
- **F-RM-3.** Halaman roadmap menampilkan pilihan: roadmap pasar atau roadmap untuk lowongan tertentu.
- **F-RM-4.** Status node bisa diubah (`todo`, `in_progress`, `done`). Node yang `done` menambah skill ke profil dengan level `beginner` jika belum ada.

### 6.6 Analisis dari link lowongan (dibawa user)

**Alur**

1. User menekan "Analisis lowongan dari link" dari menu lowongan, halaman gap, atau chat.
2. User menempel URL.
3. Sistem menentukan cara mengambil teks berdasarkan domain:
   - **Domain yang boleh dibuka** (halaman karier perusahaan dan ATS dengan halaman publik yang `robots.txt`-nya mengizinkan): server mengambil halaman sekali dan mengekstrak teks lowongan.
   - **Domain yang tidak dibuka server** (LinkedIn, JobStreet, Glints, dan daftar yang bisa diatur admin): form meminta user menempel teks lowongan, dengan petunjuk singkat cara menyalinnya.
   - **Pengambilan gagal** (butuh login, dirender JavaScript, timeout): form beralih ke mode tempel teks.
4. User melihat pratinjau judul, perusahaan, dan lokasi yang terdeteksi, lalu bisa mengoreksinya.
5. Sistem menjalankan ekstraksi, lalu menampilkan analisis gap dan tombol roadmap.

**Kebutuhan**

- **F-UL-1.** URL wajib, harus `https` dan valid. Teks minimal 300 karakter, sama dengan validator yang ada.
- **F-UL-2.** URL yang sudah ada di database (dicocokkan lewat `canonical_url`) memakai lowongan yang ada, tanpa duplikat.
- **F-UL-3.** Lowongan dari user bersifat **pribadi**: hanya terlihat oleh sesi pemiliknya, tidak muncul di menu publik, dan tidak dihitung di `skill_demand` maupun retrieval chat untuk user lain.
- **F-UL-4.** Jika hasil ekstraksi menyatakan bukan lowongan AI (`role = other`), user diberi tahu, tapi analisis gap tetap boleh dijalankan.
- **F-UL-5.** UI menandai "Ditambahkan oleh kamu" dan selalu menampilkan link sumber.
- **F-UL-6.** Pengambilan halaman oleh server: satu request per URL, timeout 10 detik, maksimal 2 MB, User-Agent yang jelas, hanya `http`/`https`, dan menolak alamat IP privat, loopback, atau internal, termasuk setelah redirect (perlindungan SSRF).
- **F-UL-7.** Teks dari user diperlakukan sebagai data, bukan instruksi. Prompt ekstraksi dan chat membungkus teks ini dengan pembatas yang jelas, dan output ekstraksi tetap divalidasi Pydantic dan taxonomy (perlindungan prompt injection).
- **F-UL-8.** Batas 10 lowongan baru per sesi per hari.
- **F-UL-9.** Admin bisa mempromosikan lowongan dari user ke daftar publik setelah dicek.
- **F-UL-10.** Hasil gap muncul < 20 detik setelah user mengirim link. Selama ekstraksi berjalan, UI menampilkan tahapannya (mengambil halaman, membaca skill, menghitung gap).

### 6.7 Chat

Chat yang ada dipertahankan. Bahan awalnya **skill user dan konteks yang user berikan**.

- **F-CH-1.** Profil mendapat kolom **konteks bebas** (maksimal 2.000 karakter), misalnya "Saya sudah pernah bikin chatbot pakai OpenAI API, mau fokus ke perusahaan fintech di Jakarta." Konteks ini masuk ke bagian profil di prompt chat.
- **F-CH-2.** Chat bisa dibuka dengan konteks halaman: lowongan tertentu (teks ringkas, skill, dan hasil gap) atau roadmap tertentu. Konteks halaman tampil sebagai chip di atas kolom input dan bisa dilepas.
- **F-CH-3.** Retrieval hanya mengambil lowongan publik ditambah lowongan pribadi milik sesi itu.
- **F-CH-4.** Aturan sitasi yang ada tetap berlaku: klaim tentang pasar atau lowongan wajib bersitasi, dan jika tidak ada bukti, chat menjawab bahwa datanya tidak tersedia.
- **F-CH-5.** Contoh pertanyaan yang harus bisa dijawab:
  - "Dengan skill saya sekarang, lowongan mana yang paling realistis saya lamar?"
  - "Untuk lowongan ini, apa yang harus saya pelajari dulu kalau cuma punya 5 jam seminggu?"
  - "Perusahaan fintech di Jakarta biasanya minta skill apa untuk AI Engineer?"
  - "Kenapa LangChain ada di urutan ke-3 roadmap saya?"

### 6.8 Admin

Halaman `/admin` sederhana, dilindungi `X-Admin-Token` (token dimasukkan sekali dan disimpan di `sessionStorage`).

- **F-AD-1. Import cepat.** Form: URL, teks lowongan, dan metadata yang tidak terdeteksi otomatis. Memakai `POST /api/admin/jobs` yang sudah ada. Target < 30 detik per lowongan.
- **F-AD-2. Antrean "Perlu dilengkapi"**: lowongan Jooble berstatus `snippet`. Admin membuka link, menempel teks lengkap, lalu lowongan diproses.
- **F-AD-3. Antrean review**: ekstraksi berstatus `review` atau `failed`, skill di `unmapped_skills`, dan lowongan dari user yang diajukan untuk dipublikasikan.
- **F-AD-4.** Riwayat run Jooble dan verifikasi link.
- **F-AD-5.** Progres menuju target 100 lowongan asli.

### 6.9 Validitas data

- **F-VD-1.** Setiap lowongan publik wajib punya URL sumber.
- **F-VD-2.** Verifikasi link harian untuk lowongan publik yang aktif. Untuk domain yang boleh dibuka server: request HTTP, dengan 404/410 atau teks penanda "lowongan ditutup" dianggap gagal. Untuk domain yang tidak dibuka server (LinkedIn, JobStreet, Glints): tidak dicek otomatis, dan lowongan dianggap kedaluwarsa 45 hari setelah `posted_date` atau `collected_at`. Admin bisa memperpanjang.
- **F-VD-3.** Lowongan yang gagal dua kali berturut-turut atau melewati batas umur ditandai `expired`, disembunyikan dari menu, tapi tetap dihitung di statistik historis.
- **F-VD-4.** Deduplikasi lewat `canonical_url` (URL tanpa parameter tracking seperti `utm_*`, `trk`, `refId`) dan kecocokan perusahaan + judul + lokasi.
- **F-VD-5.** Data lama yang dibuat dengan generate tidak boleh masuk database produksi. Sebelum mengukur ulang metrik, database dikosongkan dari data non-asli.

## 7. Perubahan teknis

### 7.1 Migrasi (lanjutan dari `000008`)

**`000009_job_sources_validity`** di `job_postings`:

- `origin` (`admin`, `user`, `jooble`); lowongan dari `add_job.py` dan import cepat sama-sama `admin`
- `visibility` (`public`, `private`), default `public`
- `submitted_by_session_id UUID NULL` (FK `user_sessions`, `ON DELETE CASCADE`)
- `canonical_url TEXT` dengan dua unique index parsial: per URL untuk lowongan publik, per (sesi, URL) untuk lowongan privat. Index lama `uq_job_postings_source_url` dihapus
- `external_id TEXT` dengan unique index `(origin, external_id)` untuk ID Jooble
- `text_completeness` (`full`, `snippet`), default `full`
- `listing_status` (`active`, `expired`), default `active`
- `last_verified_at`, `verify_fail_count`, `expires_at`

Tabel baru (dibuat di migrasi sprint yang memakainya):

- `ingestion_runs` (Sprint 12): `id`, `kind` (`jooble`, `verify`), `started_at`, `finished_at`, `status`, `found`, `inserted`, `duplicate`, `rejected`, `failed`, `error`
- `blocked_fetch_domains` (`000012`): isi awal `linkedin.com`, `jobstreet.com`, `jobstreet.co.id`, `glints.com`, `glints.id`, `kalibrr.com`, `kalibrr.id`, `indeed.com`, `jooble.org`. Subdomain ikut terblokir.

**`000010_job_skill_evidence`**: kolom `evidence TEXT` di `job_skills`; kolom `requirement_type` dan `evidence` di `unmapped_skills`.

**`000011_market_jobs`**: view `market_job_postings` (ekstraksi `done`, `visibility = 'public'`, `text_completeness = 'full'`). `skill_demand` dan query insight memakai view ini, begitu juga pencarian RAG untuk lowongan.

Nomor migrasi berikutnya bergeser sesuai urutan sprint.

**`000012_user_jobs_roadmap`** (Sprint 9–10): tabel `blocked_fetch_domains`, index `(submitted_by_session_id, created_at)` untuk kuota harian tempel link, dan kolom `job_id UUID NULL` di `roadmaps` (FK `job_postings`, `ON DELETE CASCADE`). Constraint unik diganti menjadi `(profile_id, role_id, job_id, version)` dengan `NULLS NOT DISTINCT`. Dipilih `CASCADE`, bukan `SET NULL`: roadmap lowongan yang lowongannya dihapus akan berubah menjadi roadmap pasar dan bentrok dengan nomor versinya.

**`000013_profile_context`** (Sprint 11): kolom `context TEXT` di `user_profiles` (maksimal 2.000 karakter, divalidasi di service).

**`000014_chat_context`** (Sprint 11): kolom `job_id UUID NULL` di `chat_messages`.

### 7.2 Ekstraksi

- `JobExtraction` ditambah kutipan bukti per skill: `required_skills` dan `preferred_skills` menjadi list objek `{name, evidence}`.
- Kutipan divalidasi: harus benar-benar ada di teks lowongan (pencocokan setelah normalisasi spasi). Kutipan yang tidak ditemukan dikosongkan, skill tetap disimpan.
- Teks lowongan dibungkus pembatas di prompt, dengan instruksi bahwa isinya data dan bukan perintah.
- Lowongan yang sudah diproses diproses ulang lewat `ingest_cli` setelah perubahan ini.

### 7.3 API baru

Mengikuti format error dan middleware yang ada.

**Publik / user**

| Method | Path | Auth | Fungsi |
| --- | --- | --- | --- |
| GET | `/api/jobs` | sesi opsional | Daftar lowongan publik: `q`, filter, `sort`, paginasi. Skor kecocokan jika ada sesi dan profil. |
| GET | `/api/jobs/mine` | sesi | Lowongan pribadi user |
| GET | `/api/jobs/:id` | sesi opsional | Detail, skill beserta bukti, sumber. Lowongan pribadi hanya untuk pemiliknya. |
| GET | `/api/jobs/:id/similar` | - | Lowongan serupa |
| GET | `/api/jobs/:id/gap` | sesi | Analisis gap untuk lowongan ini |
| POST | `/api/jobs/:id/roadmap` | sesi | Roadmap untuk lowongan ini |
| POST | `/api/jobs/from-link/preview` | sesi | Cek URL: sudah ada atau belum, boleh dibuka server atau tidak, metadata terdeteksi |
| POST | `/api/jobs/from-link` | sesi | Simpan lowongan dari user dan jalankan ekstraksi |
| GET | `/api/jobs/:id/status` | sesi | Status ekstraksi, untuk ditampilkan bertahap di UI |
| GET | `/api/roadmaps` | sesi | Roadmap terbaru per target (pasar dan per lowongan), untuk pemilih roadmap |
| PATCH | `/api/roadmap/nodes/:id` | sesi | Ubah status node |

Endpoint yang berubah: `PUT /api/profile` menerima `context`, `POST /api/chat` menerima `job_id` opsional, dan `GET /api/roadmap` menerima `job_id` opsional.

**Admin**

| Method | Path | Fungsi |
| --- | --- | --- |
| GET | `/api/admin/jobs?status=&q=&limit=&offset=` | Daftar lowongan, jumlah per status, dan progres menuju 100 lowongan pasar (Sprint 8). Antrean `snippet` dan `promote` menyusul di Sprint 12 |
| GET | `/api/admin/jobs/:id` | Detail lowongan dengan skill, kutipan bukti, dan skill tak terpetakan |
| PATCH | `/api/admin/jobs/:id` | Ubah metadata atau teks. Teks berubah: status kembali `pending` dan ekstraksi diulang. Terima/tolak, promosi, dan perpanjang masa aktif menyusul |
| POST | `/api/admin/jobs/:id/process` | Ekstraksi ulang |
| DELETE | `/api/admin/jobs/:id` | Hapus lowongan |
| GET | `/api/admin/unmapped-skills?status=` | Skill tak terpetakan dikelompokkan per nama |
| POST | `/api/admin/unmapped-skills/resolve` | `map` ke skill (opsional tambah alias) atau `ignore`. Lowongan `review` yang punya role dan kini punya skill menjadi `done` |
| POST | `/api/admin/runs` | Jalankan pencarian Jooble atau verifikasi link |
| GET | `/api/admin/runs` | Riwayat run |

**Internal ai-service**

| Method | Path | Fungsi |
| --- | --- | --- |
| POST | `/internal/fetch-page` | Ambil satu halaman lowongan dengan perlindungan SSRF, kembalikan teks bersih dan metadata |
| POST | `/internal/jooble/runs` | Jalankan pencarian Jooble |
| POST | `/internal/verify/runs` | Verifikasi link |

Penjadwalan harian dilakukan oleh backend (goroutine dengan ticker yang bisa dimatikan lewat env).

### 7.4 Frontend

- Nav baru: Profil · **Lowongan** · Market insight · Skill gap · Roadmap · Tanya.
- Halaman baru: `/jobs`, `/jobs/[id]`, `/jobs/new` (tempel link), `/admin`.
- Profil: textarea konteks bebas.
- Roadmap: pemilih "Pasar" atau lowongan tertentu.
- Chat: chip konteks lowongan.
- Semua mengikuti `frontend/DESIGN.md`.

## 8. Kebutuhan non-fungsional

| Area | Target |
| --- | --- |
| Latensi | Menu lowongan < 500 ms (p95). Gap per lowongan < 300 ms. Analisis dari link < 20 detik. Token pertama chat < 3 detik. |
| Validitas | 100% lowongan publik punya URL sumber. Link mati di menu aktif < 5%. |
| Biaya | Groq free tier tetap cukup: ekstraksi sekali per lowongan dan di-cache, batas per sesi untuk tempel link dan chat. Jooble < 30 request per hari. |
| Keamanan | SSRF dan prompt injection (F-UL-6, F-UL-7). Lowongan pribadi tidak bocor ke sesi lain, termasuk lewat retrieval chat. |
| Kepatuhan sumber | Tidak ada scraping platform yang melarangnya. Atribusi sumber selalu tampil. |
| Privasi | Tanpa login. Konteks bebas, lowongan pribadi, dan chat terhapus bersama sesi. |
| Aksesibilitas | Keyboard penuh, kontras WCAG AA, responsif dari 360 px. |
| Test | Setiap fitur baru punya test Go/Python. Test lama tetap lolos. |

## 9. Evaluasi kualitas

Diukur ulang dengan data asli. Dataset di `data/eval/`.

| Komponen | Dataset | Metrik | Target |
| --- | --- | --- | --- |
| Ekstraksi skill | 30 lowongan asli dilabeli manual (skill + wajib/opsional) | Precision, recall, F1 | F1 ≥ 0,85 |
| Kutipan bukti | 30 lowongan yang sama | % kutipan yang benar-benar ada di teks dan relevan | ≥ 95% |
| Relevansi role | 50 lowongan berlabel AI Engineer atau bukan | Precision | ≥ 0,9 |
| Chat | 20 pertanyaan di `chat_questions.yaml` + 10 pertanyaan per lowongan | Faithfulness, sitasi valid | Faithfulness ≥ 0,9, 100% sitasi menunjuk sumber yang diambil |
| Gap per lowongan | 10 pasangan profil × lowongan dihitung manual | Kecocokan dengan hasil sistem | 100% |

## 10. Metrik keberhasilan produk

- Persentase user yang menyelesaikan profil sampai melihat gap per lowongan pertama.
- Persentase analisis gap yang dilanjutkan menjadi roadmap.
- Klik "Lihat lowongan asli" per sesi.
- Jumlah lowongan yang ditempel user per minggu.
- Node roadmap yang ditandai `done` per minggu.

## 11. Rencana sprint Fase 2

| Sprint | Fokus | Hasil yang bisa didemokan |
| --- | --- | --- |
| 8 | Fondasi data: migrasi `000009`–`000011`, kutipan bukti di ekstraksi, `canonical_url`, halaman admin dengan import cepat dan antrean review | Admin bisa memasukkan lowongan asli lewat browser, dan skill tampil beserta buktinya |
| 9 | Menu dan detail lowongan, gap dan skor kecocokan per lowongan | User membuka lowongan, melihat gap, dan skor kecocokan di daftar |
| 10 | Tempel link oleh user (fetch dengan SSRF guard, mode tempel teks, lowongan pribadi), roadmap per lowongan, "Cari juga di…" | Alur penuh dari link lowongan luar sampai roadmap |
| 11 | Chat: konteks bebas profil, konteks lowongan, filter lowongan pribadi di retrieval | Chat menjawab tentang lowongan yang sedang dibuka |
| 12 | Jadwal harian connector ATS, verifikasi link harian, masa aktif lowongan, riwayat run. Jooble menunggu deploy. | Lowongan baru muncul otomatis, dan lowongan mati tersembunyi |
| 13 | Pengumpulan 100 lowongan asli, evaluasi ulang semua metrik, perbaikan kualitas, update README | Angka di README berasal dari data asli |

Pengumpulan lowongan asli lewat import cepat bisa dimulai sejak akhir Sprint 8 dan berjalan paralel.

## 12. Risiko

| Risiko | Dampak | Mitigasi |
| --- | --- | --- |
| Target 100 lowongan asli butuh banyak kerja manual | Data sedikit, statistik demand lemah | Import cepat < 30 detik per lowongan. Jooble untuk menemukan lowongan. Tanda `small_sample` yang sudah ada tetap tampil jika n < 30. |
| Ketentuan Jooble tidak mengizinkan pemakaian ini | Kehilangan sumber otomatis | Import cepat dan tempel link tetap berjalan sendiri |
| LLM salah ekstrak atau mengarang skill | Gap menyesatkan | Kutipan bukti wajib dan divalidasi, evaluasi F1, antrean review |
| Teks lowongan berisi instruksi tersembunyi | Ekstraksi atau chat dimanipulasi | F-UL-7, validasi skema, lowongan user tidak masuk statistik |
| Halaman karier dirender JavaScript | Fetch link gagal | Otomatis beralih ke mode tempel teks |
| Lowongan LinkedIn/JobStreet/Glints tidak bisa dicek otomatis | Lowongan ditutup masih tampil | Batas umur 45 hari, dan admin bisa menandai ditutup |
| Penilaian level skill oleh user tidak konsisten | Skor kecocokan bias | Deskripsi konkret per level di profil |

## 13. Pertanyaan terbuka

1. Jooble ditunda sampai aplikasi di-deploy, karena pendaftaran key meminta website.
2. Perlukah halaman admin dilindungi lebih dari token, misalnya hanya bisa diakses dari jaringan tertentu saat deploy?
3. Batas umur 45 hari untuk lowongan yang tidak bisa diverifikasi otomatis: sudah sesuai, atau perlu diubah?
4. Di mana aplikasi akan di-deploy untuk demo publik?

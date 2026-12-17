-- Kutipan kalimat lowongan yang menjadi bukti sebuah skill (PRD Fase 2, bagian 7.2).
-- NULL jika LLM tidak memberi kutipan atau kutipannya tidak ditemukan di teks lowongan.
ALTER TABLE job_skills ADD COLUMN evidence TEXT;

-- Skill yang belum terpetakan menyimpan konteks yang sama, supaya saat admin memetakannya
-- job_skills bisa diisi tanpa memproses ulang lowongan.
ALTER TABLE unmapped_skills
    ADD COLUMN requirement_type TEXT CHECK (requirement_type IN ('required', 'preferred')),
    ADD COLUMN evidence TEXT;

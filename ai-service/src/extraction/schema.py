"""Skema output ekstraksi lowongan. Output LLM wajib lolos validasi ini sebelum ditulis ke database."""

from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field, ValidationInfo, field_validator, model_validator

Level = Literal["intern", "junior", "mid", "senior", "lead"]
WorkType = Literal["onsite", "remote", "hybrid"]

MAX_SKILLS = 40
MAX_EVIDENCE_CHARS = 300
_EMPTY_VALUES = {"", "null", "none", "unknown", "-", "n/a"}


def _split_skill_objects(values, evidence: dict[str, str]):
    """Ubah item {"name", "evidence"} menjadi nama skill, dan catat kutipannya per nama (huruf kecil).

    Item berupa string tetap diterima (format lama, tanpa kutipan). Tipe lain dibiarkan agar
    validator field yang menolaknya dengan pesan yang jelas.
    """
    if not isinstance(values, list):
        return values
    names = []
    for item in values:
        if isinstance(item, dict):
            name = item.get("name")
            quote = item.get("evidence")
            if isinstance(name, str) and isinstance(quote, str):
                key = " ".join(name.split()).strip(" .,;:-").lower()
                quote = " ".join(quote.split())
                if key and quote and key not in evidence:
                    evidence[key] = quote[:MAX_EVIDENCE_CHARS]
            names.append(name if isinstance(name, str) else "")
        else:
            names.append(item)
    return names


def _clean_skill_list(values: list[str]) -> list[str]:
    seen: set[str] = set()
    out: list[str] = []
    for v in values:
        v = " ".join(str(v).split()).strip(" .,;:-")
        if v and len(v) <= 80 and v.lower() not in seen:
            seen.add(v.lower())
            out.append(v)
    return out[:MAX_SKILLS]


class JobExtraction(BaseModel):
    model_config = {"extra": "ignore"}

    role: str = Field(description="slug role dari daftar yang diberikan, atau 'other'")
    level: Level | None = None
    location: str | None = Field(default=None, max_length=120)
    work_type: WorkType | None = None
    required_skills: list[str] = Field(default_factory=list)
    preferred_skills: list[str] = Field(default_factory=list)
    # nama skill (huruf kecil) -> kutipan kalimat lowongan yang menjadi buktinya
    evidence: dict[str, str] = Field(default_factory=dict)

    @model_validator(mode="before")
    @classmethod
    def _collect_evidence(cls, data):
        if not isinstance(data, dict):
            return data
        data = dict(data)
        evidence: dict[str, str] = {}
        for key in ("required_skills", "preferred_skills"):
            if key in data:
                data[key] = _split_skill_objects(data[key], evidence)
        data["evidence"] = evidence
        return data

    def evidence_for(self, name: str) -> str | None:
        return self.evidence.get(" ".join(name.split()).strip(" .,;:-").lower())

    @field_validator("required_skills", "preferred_skills", mode="before")
    @classmethod
    def _skills(cls, v):
        if v is None:
            return []
        if not isinstance(v, list):
            raise ValueError("harus berupa list string")
        return _clean_skill_list(v)

    @field_validator("level", "work_type", "location", mode="before")
    @classmethod
    def _normalize_optional(cls, v, info: ValidationInfo):
        if not isinstance(v, str):
            return v
        s = v.strip()
        if s.lower() in _EMPTY_VALUES:
            return None
        # level dan work_type berupa enum lowercase; lokasi dibiarkan apa adanya.
        return s if info.field_name == "location" else s.lower()

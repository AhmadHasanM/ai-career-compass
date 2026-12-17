from uuid import UUID

from fastapi import APIRouter, BackgroundTasks, Depends, HTTPException, status
from pydantic import BaseModel, Field

from src.api.deps import get_page_fetcher, get_processor, get_resource_embedder, verify_internal_token
from src.fetch import FetchError, PageFetcher
from src.ingestion.pipeline import JobProcessor
from src.ingestion.resources import ResourceEmbedder

router = APIRouter(prefix="/internal", dependencies=[Depends(verify_internal_token)])


@router.post("/jobs/{job_id}/process", status_code=status.HTTP_202_ACCEPTED)
async def process_job(
    job_id: UUID,
    background: BackgroundTasks,
    processor: JobProcessor = Depends(get_processor),
) -> dict:
    """Ekstraksi, chunking, dan embedding berjalan di background; hasilnya di job_postings.extraction_status."""
    if not await processor.job_exists(job_id):
        raise HTTPException(status_code=404, detail="lowongan tidak ditemukan")
    if not processor.claim(job_id):
        return {"job_id": str(job_id), "status": "already_processing"}
    background.add_task(processor.run_claimed, job_id)
    return {"job_id": str(job_id), "status": "accepted"}


@router.post("/resources/{resource_id}/embed", status_code=status.HTTP_202_ACCEPTED)
async def embed_resource(
    resource_id: UUID,
    background: BackgroundTasks,
    embedder: ResourceEmbedder = Depends(get_resource_embedder),
) -> dict:
    if not await embedder.exists(resource_id):
        raise HTTPException(status_code=404, detail="sumber belajar tidak ditemukan")
    background.add_task(embedder.run, resource_id)
    return {"resource_id": str(resource_id), "status": "accepted"}


class FetchPageRequest(BaseModel):
    url: str = Field(min_length=1, max_length=2000)


@router.post("/fetch-page")
async def fetch_page(req: FetchPageRequest, fetcher: PageFetcher = Depends(get_page_fetcher)) -> dict:
    """Mengambil halaman lowongan publik untuk alur tempel link. Gagal = 422 {detail: {code, message}}."""
    try:
        page = await fetcher.fetch(req.url)
    except FetchError as e:
        raise HTTPException(status_code=422, detail={"code": e.code, "message": e.message}) from e
    return {
        "final_url": page.final_url,
        "title": page.title,
        "company": page.company,
        "location": page.location,
        "text": page.text,
    }

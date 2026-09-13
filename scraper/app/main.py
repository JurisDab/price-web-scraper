from typing import Optional

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from app.adapters.baitukas import BaitukasAdapter
from app.adapters.skytech import SkytechAdapter
from app.adapters.topocentras import TopocentrasAdapter, catalog_url
from app.adapters.varle import VarleAdapter

app = FastAPI()

ADAPTERS = {
    "varle": VarleAdapter(),
    "skytech": SkytechAdapter(),
    "baitukas": BaitukasAdapter(),
    "topocentras": TopocentrasAdapter(),
}

DEFAULT_LISTING_URLS = {
    "varle": "https://www.varle.lt/ispardavimas/",
    "skytech": "https://www.skytech.lt/akcijos.html",
    "baitukas": "https://baitukas.lt/index.php?route=product/selection&type=171",
    "topocentras": catalog_url(510, page_size=40),
}


class ScrapeRequest(BaseModel):
    url: str
    site_type: str


class ScrapeResponse(BaseModel):
    title: str
    price: float
    currency: str
    in_stock: bool


@app.post("/scrape", response_model=ScrapeResponse)
def scrape(req: ScrapeRequest) -> ScrapeResponse:
    adapter = ADAPTERS.get(req.site_type)
    if adapter is None:
        raise HTTPException(status_code=400, detail=f"unknown site_type: {req.site_type}")

    try:
        deal = adapter.scrape_product(req.url)
    except Exception as exc:
        raise HTTPException(status_code=502, detail=f"scrape failed: {exc}") from exc

    if deal is None:
        raise HTTPException(status_code=502, detail="could not parse product from page")

    in_stock = deal.in_stock
    if in_stock is None:
        in_stock = True

    return ScrapeResponse(
        title=deal.title,
        price=float(deal.price),
        currency=deal.currency,
        in_stock=in_stock,
    )


class DealResponse(BaseModel):
    title: str
    url: str
    price: float
    currency: str
    in_stock: Optional[bool] = None
    old_price: Optional[float] = None
    discount_pct: Optional[int] = None
    image_url: Optional[str] = None


@app.get("/listings/{site_type}", response_model=list[DealResponse])
def listings(site_type: str) -> list[DealResponse]:
    adapter = ADAPTERS.get(site_type)
    url = DEFAULT_LISTING_URLS.get(site_type)
    if adapter is None or url is None:
        raise HTTPException(status_code=400, detail=f"unknown site_type: {site_type}")

    try:
        deals = adapter.scrape(url)
    except Exception as exc:
        raise HTTPException(status_code=502, detail=f"listing scrape failed: {exc}") from exc

    # Same reason as /scrape: Decimal (ProductDeal's price type, for exact
    # arithmetic while scraping) serializes to JSON as a string, which
    # Go's float64 can't unmarshal — this response model converts to plain
    # floats, matching the wire format Go actually expects.
    responses = []
    for d in deals:
        old_price = None
        if d.old_price is not None:
            old_price = float(d.old_price)
        responses.append(
            DealResponse(
                title=d.title,
                url=d.url,
                price=float(d.price),
                currency=d.currency,
                in_stock=d.in_stock,
                old_price=old_price,
                discount_pct=d.discount_pct,
                image_url=d.image_url,
            )
        )
    return responses

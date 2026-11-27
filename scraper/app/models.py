from decimal import Decimal

from pydantic import BaseModel


class ProductDeal(BaseModel):
    """A single discounted product as found on a site's deals page."""

    title: str
    url: str
    price: Decimal
    currency: str = "EUR"
    in_stock: bool | None = None
    old_price: Decimal | None = None
    discount_pct: int | None = None
    unit_info: str | None = None
    valid_to: str | None = None
    image_url: str | None = None

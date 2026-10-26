from pydantic import BaseModel, Field, validator
from typing import List, Optional, Dict, Any

class SourceGrounding(BaseModel):
    source_name: str = Field(..., description="Название источника")
    url: str = Field(..., description="Ссылка на источник")
    relevance_proof: str = Field(..., description="Обоснование релевантности")

class BankProductOffer(BaseModel):
    product_name: str = Field(..., description="Название банковского продукта")
    benefit: str = Field(..., description="Польза для клиента")

class InsightResponse(BaseModel):
    title: str = Field(default="Бизнес-инсайт")
    event_facts: str = Field(default="")
    relevance_reason: str = Field(default="")
    potential_risks: str = Field(default="")
    potential_opportunities: str = Field(default="")
    alfa_bank_position: str = Field(default="")

    # Строгая типизация для списков
    recommended_actions: List[str] = Field(default_factory=list)
    bank_product_offers: List[BankProductOffer] = Field(default_factory=list)
    sources_grounding: List[SourceGrounding] = Field(default_factory=list)

    @validator('recommended_actions', pre=True, always=True)
    def ensure_actions_list(cls, v):
        if isinstance(v, str):
            # Если LLM прислал строку вместо списка, пытаемся разбить или оборачиваем
            return [v] if v else []
        if not isinstance(v, list):
            return []
        return [str(item) for item in v if item]

    @validator('bank_product_offers', pre=True, always=True)
    def ensure_offers_list(cls, v):
        if isinstance(v, dict):
            return [v]
        if isinstance(v, str):
            return []
        if not isinstance(v, list):
            return []
        # Фильтруем элементы, которые не соответствуют модели
        valid_offers = []
        for item in v:
            try:
                if isinstance(item, dict):
                    valid_offers.append(BankProductOffer(**item))
            except Exception:
                continue
        return valid_offers

    @validator('sources_grounding', pre=True, always=True)
    def ensure_sources_list(cls, v):
        if isinstance(v, dict):
            return [v]
        if isinstance(v, str):
            return []
        if not isinstance(v, list):
            return []
        valid_sources = []
        for item in v:
            try:
                if isinstance(item, dict):
                    valid_sources.append(SourceGrounding(**item))
            except Exception:
                continue
        return valid_sources
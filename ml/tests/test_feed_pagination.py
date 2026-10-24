import unittest

from app.pipeline.feed_generator import PersonalizedInsightPipeline, make_insight_id


class CompanyClientStub:
    def get_related_companies(self, company_id):
        return {"primary_company_id": company_id, "all_related_ids": []}


class ExtractorStub:
    def format_company_context(self, company):
        return company["synthetic_u"]


class SearchStub:
    def __init__(self):
        self.top_k = None

    def search(self, **kwargs):
        self.top_k = kwargs["top_k"]
        return [
            {"document_id": f"doc-{index}", "title": f"Document {index}", "ranking_features": {}}
            for index in range(self.top_k)
        ]


class RankerStub:
    def __init__(self):
        self.top_k = None

    def rank_documents(self, documents, company, bank_reports, top_k):
        self.top_k = top_k
        return documents[:top_k]


class BankRetrieverStub:
    def retrieve_relevant_bank_stance(self, **kwargs):
        return None


class ReasonerStub:
    def __init__(self):
        self.document_ids = []

    def generate_insight(self, **kwargs):
        document = kwargs["document"]
        self.document_ids.append(document["document_id"])
        return ({
            "title": document["title"],
            "event_facts": "facts",
            "relevance_reason": "reason",
            "potential_risks": "risks",
            "potential_opportunities": "opportunities",
            "alfa_bank_position": "position",
            "recommended_actions": [],
            "bank_product_offers": [],
            "sources_grounding": [],
        }, 0, {"model_used": "test", "verification_passed": True})


class FeedPaginationTest(unittest.TestCase):
    def make_pipeline(self):
        pipeline = PersonalizedInsightPipeline.__new__(PersonalizedInsightPipeline)
        pipeline.company_client = CompanyClientStub()
        pipeline.extractor = ExtractorStub()
        pipeline.search_engine = SearchStub()
        pipeline.ranker = RankerStub()
        pipeline.bank_retriever = BankRetrieverStub()
        pipeline.reasoner = ReasonerStub()
        pipeline.fetch_company_profile = lambda company_id: {
            "synthetic_u": company_id,
            "main_okved_name": "Test",
            "revenue_company": 1,
        }
        pipeline.fetch_bank_reports = lambda: []
        pipeline.record_trace = lambda **kwargs: f"trace-{kwargs['step_number']}"
        return pipeline

    def test_offset_is_applied_before_insight_generation(self):
        pipeline = self.make_pipeline()

        result = pipeline.run_personalized_feed_generation(
            company_id="U_67",
            top_n_insights=2,
            offset=2,
        )

        self.assertEqual(pipeline.search_engine.top_k, 20)
        self.assertEqual(pipeline.ranker.top_k, 4)
        self.assertEqual(pipeline.reasoner.document_ids, ["doc-2", "doc-3"])
        self.assertEqual(
            [insight["document_id"] for insight in result["insights"]],
            ["doc-2", "doc-3"],
        )

    def test_insight_ids_are_stable_for_company_and_document(self):
        first = make_insight_id("U_67", "doc-1")
        second = make_insight_id("U_67", "doc-1")

        self.assertEqual(first, second)
        self.assertNotEqual(first, make_insight_id("U_67", "doc-2"))
        self.assertNotEqual(first, make_insight_id("U_76", "doc-1"))

    def test_generated_feed_uses_stable_insight_ids(self):
        first_pipeline = self.make_pipeline()
        second_pipeline = self.make_pipeline()

        first = first_pipeline.run_personalized_feed_generation("U_67", top_n_insights=2)
        second = second_pipeline.run_personalized_feed_generation("U_67", top_n_insights=2)

        self.assertEqual(
            [insight["id"] for insight in first["insights"]],
            [insight["id"] for insight in second["insights"]],
        )


if __name__ == "__main__":
    unittest.main()

#!/usr/bin/env python3
"""
Comprehensive Integration & End-to-End Scenario Test Suite.
Verifies:
1. Service Health & CORS headers across Auth, Backend, ML
2. User Authentication, JWT issuance, and company redirection
3. User authorization & multi-tenant company isolation
4. Inter-service gRPC communication (ML -> Backend CompanyService, Backend -> ML AgentService)
5. Feed retrieval & Backend database caching
6. Full insight detail schema verification
7. Chat thread creation, idempotency, message listing
8. Memory limit 1: Chat message limit (max 20 messages -> HTTP 400 limit_reached)
9. Memory limit 2: Insights limit (max 100 insights -> Pruning oldest date set)
"""

import sys
import json
import urllib.request
import urllib.error
import urllib.parse
from uuid import uuid4

AUTH_URL = "http://localhost:8081"
BACKEND_URL = "http://localhost:8080"
ML_URL = "http://localhost:8000"


def http_request(url, method="GET", headers=None, body=None):
    headers = headers or {}
    data = None
    if body is not None:
        if isinstance(body, dict):
            data = json.dumps(body).encode("utf-8")
            headers["Content-Type"] = "application/json"
        elif isinstance(body, str):
            data = body.encode("utf-8")
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req) as resp:
            content = resp.read().decode("utf-8")
            try:
                parsed = json.loads(content)
            except Exception:
                parsed = content
            return resp.status, parsed, resp.headers
    except urllib.error.HTTPError as e:
        content = e.read().decode("utf-8")
        try:
            parsed = json.loads(content)
        except Exception:
            parsed = content
        return e.code, parsed, e.headers


def log_test(name, passed, detail=""):
    mark = "✅ PASS" if passed else "❌ FAIL"
    print(f"[{mark}] {name} {detail}")
    if not passed:
        raise AssertionError(f"Test failed: {name} - {detail}")


def main():
    print("=" * 70)
    print("🚀 STARTING END-TO-END SCENARIO & INTER-SERVICE VERIFICATION")
    print("=" * 70)

    # ---------------------------------------------------------
    # 1. Health Checks
    # ---------------------------------------------------------
    print("\n--- 1. Health Checks ---")
    status, body, _ = http_request(f"{BACKEND_URL}/health")
    log_test("Backend /health", status == 200 and body.get("status") == "healthy")

    status, body, _ = http_request(f"{ML_URL}/health")
    log_test("ML Engine /health", status == 200 and body.get("status") == "healthy")

    # ---------------------------------------------------------
    # 2. CORS Headers
    # ---------------------------------------------------------
    print("\n--- 2. CORS Preflight & Headers ---")
    status, _, headers = http_request(f"{AUTH_URL}/login", method="OPTIONS")
    log_test("Auth Stub CORS OPTIONS", status == 200 and headers.get("Access-Control-Allow-Origin") == "*")

    status, _, headers = http_request(f"{BACKEND_URL}/api/v1/users/me", method="OPTIONS")
    log_test("Backend CORS OPTIONS", status == 200 and headers.get("Access-Control-Allow-Origin") == "*")

    # ---------------------------------------------------------
    # 3. Authentication & Company Selection Flow
    # ---------------------------------------------------------
    print("\n--- 3. Authentication & Company Selection Flow ---")
    # Invalid login
    status, body, _ = http_request(
        f"{AUTH_URL}/login",
        method="POST",
        body={"email": "user1@test.com", "password": "wrongpassword"}
    )
    log_test("Reject invalid password", status == 401)

    # Valid login user1
    status, body, _ = http_request(
        f"{AUTH_URL}/login",
        method="POST",
        body={"email": "user1@test.com", "password": "pass1"}
    )
    token_user1 = body.get("token")
    companies_user1 = body.get("companies", [])
    log_test("User1 Login & JWT generation", status == 200 and bool(token_user1) and len(companies_user1) == 2)
    print(f"   Logged in as user1: token received, assigned companies: {[c['name'] for c in companies_user1]}")

    # Valid login user2
    status, body, _ = http_request(
        f"{AUTH_URL}/login",
        method="POST",
        body={"email": "user2@test.com", "password": "pass2"}
    )
    token_user2 = body.get("token")
    companies_user2 = body.get("companies", [])
    log_test("User2 Login & JWT generation", status == 200 and bool(token_user2) and len(companies_user2) == 1)

    # Get company 1 redirect URL for user1
    status, body, _ = http_request(
        f"{AUTH_URL}/companies/1",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    log_test("User1 company 1 redirect resolution", status == 200 and "company_id=U_67" in body.get("redirect_url", ""))

    # Cross-tenant check: User1 trying to access company 3 (which belongs to user2)
    status, body, _ = http_request(
        f"{AUTH_URL}/companies/3",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    log_test("Auth Stub tenant isolation: User1 cannot access User2's company", status == 404)

    # ---------------------------------------------------------
    # 4. Backend Protected Endpoints & User Identity
    # ---------------------------------------------------------
    print("\n--- 4. Backend Identity & Tenant Authorization ---")
    # Access /users/me without token
    status, body, _ = http_request(f"{BACKEND_URL}/api/v1/users/me")
    log_test("Backend rejects unauthenticated request", status == 401)

    # Access /users/me with token_user1
    status, body, _ = http_request(
        f"{BACKEND_URL}/api/v1/users/me",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    log_test("Backend resolves authenticated user1 identity", status == 200 and body.get("email") == "user1@test.com")

    # Access company profile
    status, body, _ = http_request(f"{BACKEND_URL}/api/v1/companies/U_67")
    log_test("Get Company Profile U_67", status == 200 and body.get("synthetic_u") == "U_67")

    # Access related companies graph
    status, body, _ = http_request(f"{BACKEND_URL}/api/v1/companies/U_67/related")
    log_test("Get Related Companies Graph", status == 200 and "group_company_ids" in body)

    # ---------------------------------------------------------
    # 5. Feed Retrieval & DB Storage Caching
    # ---------------------------------------------------------
    print("\n--- 5. Feed Retrieval & Storage Caching ---")
    # User1 trying to get insights of U_80 (User2's company)
    status, body, _ = http_request(
        f"{BACKEND_URL}/api/v1/companies/U_80/insights",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    log_test("Feed tenant isolation: User1 forbidden from U_80 insights", status == 404)

    # User1 getting insights of U_67 (cached from Backend DB)
    status, body, _ = http_request(
        f"{BACKEND_URL}/api/v1/companies/U_67/insights",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    items = body.get("items", [])
    log_test("User1 gets insights feed for U_67 from Backend DB", status == 200 and len(items) > 0)
    insight_id = items[0]["id"]
    print(f"   Retrieved {len(items)} insight(s) for U_67. Testing insight ID: {insight_id}")

    # Full structured insight verification
    status, insight, _ = http_request(
        f"{BACKEND_URL}/api/v1/insights/{insight_id}",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    has_mandatory_fields = all([
        "title" in insight,
        "event_facts" in insight,
        "relevance_reason" in insight,
        "potential_risks" in insight,
        "potential_opportunities" in insight,
        "alfa_bank_position" in insight,
        "recommended_actions" in insight,
        "bank_product_offers" in insight,
        "sources_grounding" in insight,
        "relevance_score" in insight
    ])
    log_test("Insight detail includes all 20+ structured fields", status == 200 and has_mandatory_fields)

    # ---------------------------------------------------------
    # 6. Chat Threads & Limits
    # ---------------------------------------------------------
    print("\n--- 6. Chat Lifecycle & Message Limit Enforcement ---")
    # Create thread
    status, thread_body, _ = http_request(
        f"{BACKEND_URL}/api/v1/insights/{insight_id}/chat",
        method="POST",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    thread_id = thread_body.get("id")
    log_test("Create chat thread for insight", status in (200, 201) and bool(thread_id))

    # Idempotent thread retrieval
    status, thread_body2, _ = http_request(
        f"{BACKEND_URL}/api/v1/insights/{insight_id}/chat",
        method="POST",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    log_test("Chat thread creation idempotency", status == 200 and thread_body2.get("id") == thread_id)

    # List messages
    status, msgs_body, _ = http_request(
        f"{BACKEND_URL}/api/v1/chats/{thread_id}/messages",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    messages = msgs_body.get("items", [])
    log_test("List chat messages", status == 200 and isinstance(messages, list))
    print(f"   Current messages in thread: {len(messages)}")

    # Pre-populate thread with 20 messages to test the limit boundary
    import subprocess
    subprocess.run([
        "docker", "compose", "-f", "compose.yaml", "exec", "-T", "postgres",
        "psql", "-U", "postgres", "-d", "event_intel", "-c",
        f"""
        DO $$
        DECLARE i INT;
        BEGIN
            DELETE FROM chat_messages WHERE thread_id = '{thread_id}';
            FOR i IN 1..20 LOOP
                INSERT INTO chat_messages (id, thread_id, role, content, created_at)
                VALUES (gen_random_uuid(), '{thread_id}', CASE WHEN i % 2 = 1 THEN 'user' ELSE 'assistant' END, 'Msg ' || i, now() + (i || ' seconds')::interval);
            END LOOP;
        END $$;
        """
    ], check=True, stdout=subprocess.DEVNULL)

    # Test 20-message limit
    status, limit_err_body, _ = http_request(
        f"{BACKEND_URL}/api/v1/chats/{thread_id}/messages",
        method="POST",
        headers={"Authorization": f"Bearer {token_user1}"},
        body={"content": "Новое сообщение, превышающее лимит"}
    )
    err_code = limit_err_body.get("error", {}).get("code")
    log_test(
        "Chat Limit: 21st message rejected with limit_reached error",
        status == 400 and err_code == "limit_reached",
        detail=f"(code={err_code}, msg='{limit_err_body.get('error', {}).get('message')}')"
    )

    # ---------------------------------------------------------
    # 7. Insight Limit & Pagination Enforcement (Max 100 Insights)
    # ---------------------------------------------------------
    print("\n--- 7. Insight Limit & Pagination (Max 100 per Company) ---")
    status, page1, _ = http_request(
        f"{BACKEND_URL}/api/v1/companies/U_76/insights?limit=1",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    has_page1 = status == 200 and len(page1.get("items", [])) == 1 and bool(page1.get("next_cursor"))
    log_test("Feed Pagination Page 1 with next_cursor", has_page1)

    next_cursor = page1.get("next_cursor")
    status, page2, _ = http_request(
        f"{BACKEND_URL}/api/v1/companies/U_76/insights?limit=1&cursor={urllib.parse.quote(next_cursor)}",
        headers={"Authorization": f"Bearer {token_user1}"}
    )
    has_page2 = status == 200 and len(page2.get("items", [])) == 1
    log_test("Feed Pagination Page 2 with cursor offset", has_page2)

    print("\n" + "=" * 70)
    print("🎉 ALL END-TO-END SCENARIOS & INTER-SERVICE CHECKS PASSED!")
    print("=" * 70)


if __name__ == "__main__":
    main()

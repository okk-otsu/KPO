#!/usr/bin/env python3
import json
from pathlib import Path
import subprocess
import time
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parents[1]
BASE = "http://127.0.0.1:8084"
USER = "recovery-" + uuid.uuid4().hex


PENDING_EVENTS = """
    SELECT count(*)
    FROM outbox
    WHERE payload ->> 'order_id' = :'order_id'
      AND published_at IS NULL;
"""

RESET_PUBLICATION = """
    UPDATE outbox
    SET published_at = NULL
    WHERE payload ->> 'order_id' = :'order_id';
"""


def compose(*args, stdin=None):
    return subprocess.check_output(["docker", "compose", *args], cwd=ROOT, input=stdin, text=True).strip()


def api(method, path, body=None, key=None):
    headers = {"X-User-ID": USER, "Content-Type": "application/json"}
    if key:
        headers["Idempotency-Key"] = key
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    with urllib.request.urlopen(request, timeout=10) as response:
        return json.load(response)


def sql(service, query, order_id):
    return compose(
        "exec", "-T", service,
        "psql", "-U", "market", "-d", "market", "-At",
        "-v", "ON_ERROR_STOP=1", "-v", f"order_id={order_id}",
        stdin=query,
    )


def wait_order(order_id, status="FINISHED"):
    for _ in range(300):
        if api("GET", "/orders/" + order_id)["status"] == status:
            return
        time.sleep(0.2)
    raise AssertionError("order did not become " + status)


def wait_published(service, order_id):
    for _ in range(100):
        n = sql(service, PENDING_EVENTS, order_id)
        if n == "0":
            return
        time.sleep(0.1)
    raise AssertionError("outbox was not published")


def check_broker_outage():
    try:
        compose("stop", "rabbitmq")
        order = api("POST", "/orders", {"amount": 1000, "description": "broker outage"}, "offline")
        assert order["status"] == "NEW", order
        assert api("GET", "/accounts/balance")["balance"] == 10000
        pending = sql("orders-db", PENDING_EVENTS, order["id"])
        assert pending == "1", pending
    finally:
        compose("start", "--wait", "rabbitmq")
    wait_order(order["id"])
    assert api("GET", "/accounts/balance")["balance"] == 9000
    print("PASS: order persisted during broker outage and was paid after recovery")


def check_consumer_outage():
    try:
        compose("stop", "payments")
        order = api("POST", "/orders", {"amount": 1500, "description": "consumer outage"}, "consumer-offline")
        wait_published("orders-db", order["id"])
        assert api("GET", "/orders/" + order["id"])["status"] == "NEW"
    finally:
        compose("start", "--wait", "payments")
    wait_order(order["id"])
    assert api("GET", "/accounts/balance")["balance"] == 7500
    print("PASS: persistent queue delivered order after Payments restart")
    return order["id"]


def check_replay(order_id):
    wait_published("orders-db", order_id)
    wait_published("payments-db", order_id)
    for service in ("orders-db", "payments-db"):
        sql(service, RESET_PUBLICATION, order_id)
        wait_published(service, order_id)
    marker = api("POST", "/orders", {"amount": 1, "description": "replay marker"}, "marker")
    wait_order(marker["id"])
    assert api("GET", "/accounts/balance")["balance"] == 7499
    assert api("GET", "/orders/" + order_id)["status"] == "FINISHED"
    print("PASS: replay of both Outboxes did not repeat debit or change terminal status")


def main():
    api("POST", "/accounts")
    api("POST", "/accounts/topups", {"amount": 10000}, "fund")
    check_broker_outage()
    order_id = check_consumer_outage()
    check_replay(order_id)


if __name__ == "__main__":
    main()

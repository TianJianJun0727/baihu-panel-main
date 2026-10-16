"""Baihu Webhook example; run it using a Webhook task, not the manual Run button."""
import json
import os
from pathlib import Path

def main() -> None:
    body_path = os.environ.get("BAIHU_WEBHOOK_BODY_FILE")
    context_path = os.environ.get("BAIHU_WEBHOOK_CONTEXT_FILE")
    if not body_path or not context_path:
        raise RuntimeError("This task requires a native Webhook execution context")
    raw = Path(body_path).read_bytes()
    payload = json.loads(raw) if raw else None
    context = json.loads(Path(context_path).read_text(encoding="utf-8"))
    # Do not log raw headers/body or use request values in shell commands.
    order_id = payload.get("orderId") if isinstance(payload, dict) else None
    print(json.dumps({"delivery_id": context["delivery_id"], "order_id": order_id}, ensure_ascii=False))

if __name__ == "__main__":
    main()

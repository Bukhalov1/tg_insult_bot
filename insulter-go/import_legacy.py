"""One-time, offline import from the deployed main.py. Never execute bot code."""
import ast
import json
import os
import sys
from pathlib import Path

tree = ast.parse(Path(sys.argv[1]).read_text(encoding="utf-8"))
fields = {
    "my_group_id": "owner", "JOKE_CHATS": "jokes", "kind_messages": "kind",
    "morning_greetings": "morning", "yes_list": "yes", "no_list": "no",
    "info_text": "help", "tex": "limit",
}
out = {}
prompts = []
for node in sorted((n for n in ast.walk(tree) if isinstance(n, ast.Assign)), key=lambda n: n.lineno):
    name = getattr(node.targets[0], "id", "")
    if name in fields and isinstance(node.value, (ast.Constant, ast.List, ast.Dict)):
        value = ast.literal_eval(node.value)
        if value:
            out[fields[name]] = list(value) if name == "JOKE_CHATS" else value
    if name == "group_id" and isinstance(node.value, ast.Constant):
        out["announce"] = int(node.value.value)
    if name == "system_prompt" and isinstance(node.value, ast.Constant):
        prompts.append(node.value.value)
if set(fields.values()) - out.keys() or "announce" not in out or len(prompts) != 3:
    raise SystemExit("Unexpected legacy format: inspect source before switching")
out["prompts"] = dict(zip(("китаец", "быков", "малыш"), prompts))
os.umask(0o077)
with open(sys.argv[2], "x", encoding="utf-8") as f:
    json.dump(out, f, ensure_ascii=False, indent=2)

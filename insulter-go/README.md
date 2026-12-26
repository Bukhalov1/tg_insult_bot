# Insulter Go

Run from the existing bot data directory. Keep .env (TOKEN, DEEPSEEK_API_KEY),
list_of_groups.csv, list_of_insults.csv and joke_collector_bot/data/jokes.db
on the server, not in this source directory. The CSV dictionary is shared by
all groups. The help footer counts nonempty entries, not CSV rows.

Build: go test ./... && go vet ./... && CGO_ENABLED=0 go build -trimpath -o insult-go .

One-time migration from the current production Python implementation:
python3 import_legacy.py main.py insult-settings.json
The importer reads literal settings, not credentials. It does not execute
main.py. The output contains private IDs: keep it outside version control.
The old archived main.py in Git may not match the deployed version.

Set TZ=Europe/Moscow. Run ./insult-go --check before replacing PM2 process
insult. This does not send messages or poll. Never run two pollers at once.
Keep the old interpreter, main.py and PM2 configuration for rollback.
The Go binary reads credentials and settings at startup; no Python runtime
is needed for normal operation. Kind mode and inactivity timers are in memory
as in the Python version. Logs go to PM2, not to bot.log.

#!/usr/bin/env python3
"""Publish a release once per existing account, after a successful deployment."""
import argparse
import pathlib
import subprocess
import uuid

def publish(release_id, body):
    if not release_id or not body.strip() or len(body) > 5000:
        raise ValueError("Provide a release ID and 1–5000 characters of release notes")
    command = ["docker", "exec", "-i", "famigo-db-1", "psql", "-U", "famigo", "-d", "famigo", "-v", "ON_ERROR_STOP=1", "-At"]
    result = subprocess.run(command, input="SELECT id FROM users;\n", text=True, encoding="utf-8", capture_output=True, check=True)
    ids = [uuid.UUID(line) for line in result.stdout.splitlines() if line.strip()]
    rows = []
    for user_id in ids:
        notification_id = uuid.uuid5(uuid.NAMESPACE_URL, f"famigo-release:{release_id}:{user_id}")
        rows.append(f"('{notification_id}','{user_id}','family','Famigo','{body.replace(chr(39), chr(39)*2)}','/notifications')")
    if not rows:
        print("Release notifications: 0 accounts")
        return
    sql = "INSERT INTO notifications(id,user_id,type,title,body,link) VALUES " + ",".join(rows) + " ON CONFLICT (id) DO NOTHING;\n"
    # A single atomic statement; the notification trigger also respects normal
    # per-device push subscriptions and category settings at delivery time.
    result = subprocess.run(command, input=sql, text=True, encoding="utf-8", capture_output=True, check=True)
    print("Release notification result:", result.stdout.strip())

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("release_id")
    parser.add_argument("notes_file", type=pathlib.Path)
    args = parser.parse_args()
    publish(args.release_id, args.notes_file.read_text(encoding="utf-8-sig").strip())

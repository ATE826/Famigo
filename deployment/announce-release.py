#!/usr/bin/env python3
"""Save a release notification for the owner to review in /admin."""
import argparse
import pathlib
import subprocess

def queue_release(release_id, body):
    if not 1 <= len(release_id) <= 128 or not 1 <= len(body) <= 5000:
        raise ValueError("Provide a release ID (1–128 characters) and release notes (1–5000 characters)")
    command = ["docker", "exec", "-i", "famigo-db-1", "psql", "-U", "famigo", "-d", "famigo", "-v", "ON_ERROR_STOP=1", "-At"]
    key_hex = release_id.encode("utf-8").hex()
    body_hex = body.encode("utf-8").hex()
    sql = f"""
        INSERT INTO site_release_notifications (release_key, body)
        VALUES (convert_from(decode('{key_hex}', 'hex'), 'UTF8'), convert_from(decode('{body_hex}', 'hex'), 'UTF8'))
        ON CONFLICT (release_key) DO NOTHING;
    """
    subprocess.run(command, input=sql, text=True, encoding="utf-8", check=True)
    print("Review release notifications in /admin.")

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("release_id")
    parser.add_argument("notes_file", type=pathlib.Path)
    args = parser.parse_args()
    queue_release(args.release_id.strip(), args.notes_file.read_text(encoding="utf-8-sig").strip())

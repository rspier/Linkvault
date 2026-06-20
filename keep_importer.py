#!/usr/bin/env python3
import sys
import os
import json
import re
import subprocess
import shlex
from datetime import datetime, timezone
import urllib.request
import urllib.parse
import urllib.error


def extract_links(entry):
    """
    Extracts all links from a Google Keep JSON entry.
    Returns a list of dicts: [{'url': ..., 'title': ..., 'date': ...}]
    """
    if entry.get("isTrashed", False):
        return []

    # Filter out entries with the "GitHub" label
    labels = entry.get("labels", [])
    if isinstance(labels, list):
        if any(label.get("name", "").lower() == "github" for label in labels):
            return []

    # Get timestamp
    timestamp_usec = entry.get("userEditedTimestampUsec") or entry.get("createdTimestampUsec") or 0
    if timestamp_usec:
        seconds = timestamp_usec / 1000000.0
        # Format as YYYY-MM-DD
        date_str = datetime.fromtimestamp(seconds, tz=timezone.utc).strftime('%Y-%m-%d')
    else:
        date_str = datetime.now(timezone.utc).strftime('%Y-%m-%d')

    extracted = []
    seen_urls = set()

    # 1. Look at annotations
    annotations = entry.get("annotations", [])
    if isinstance(annotations, list):
        for ann in annotations:
            url = ann.get("url")
            if url and url.startswith("http"):
                # Clean URL trailing/leading whitespace
                url = url.strip()
                if url not in seen_urls:
                    # Prefer annotation title, fallback to note title
                    title = ann.get("title") or entry.get("title") or ""
                    # If annotation description is present, we can append it or use it
                    desc = ann.get("description") or ""
                    notes = title.strip()
                    if desc and desc.strip():
                        notes = f"{notes} - {desc.strip()}" if notes else desc.strip()
                    
                    seen_urls.add(url)
                    extracted.append({
                        "url": url,
                        "notes": notes,
                        "date": date_str,
                        "timestamp": timestamp_usec
                    })

    # 2. Look at text content for raw URLs not found in annotations
    text_content = entry.get("textContent") or ""
    if text_content:
        # Regex to find http/https URLs
        urls = re.findall(r'https?://[^\s]+', text_content)
        for url in urls:
            # Clean trailing punctuation commonly captured by regex
            url = url.strip().rstrip(".,;)\"']")
            if url and url not in seen_urls:
                # Use the note title as the base note/title
                note_title = entry.get("title") or ""
                seen_urls.add(url)
                extracted.append({
                    "url": url,
                    "notes": note_title.strip(),
                    "date": date_str,
                    "timestamp": timestamp_usec
                })

    return extracted

def resolve_url(url):
    """
    Resolves link shortener URLs (e.g. share.google) to their final destination.
    """
    parsed = urllib.parse.urlparse(url)
    hostname = parsed.hostname or ""
    hostname = hostname.lower()
    
    # Common shortener domains
    shorteners = {
        "share.google", "search.app", "bit.ly", "tinyurl.com", "t.co", "goo.gl", 
        "rebrand.ly", "is.gd", "buff.ly", "ow.ly", "t.ly", "lnkd.in", 
        "db.tt", "qr.ae", "adf.ly", "bit.do", "cur.lv", "tiny.cc"
    }
    
    is_shortener = False
    for s in shorteners:
        if hostname == s or hostname.endswith("." + s):
            is_shortener = True
            break
            
    if not is_shortener:
        return url
        
    try:
        req = urllib.request.Request(
            url,
            headers={'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36'}
        )
        # Try HEAD request first for efficiency
        try:
            req.method = "HEAD"
            with urllib.request.urlopen(req, timeout=5) as response:
                return response.geturl()
        except Exception:
            # Fallback to GET if HEAD fails
            req.method = "GET"
            with urllib.request.urlopen(req, timeout=5) as response:
                return response.geturl()
    except Exception as e:
        print(f"Warning: Failed to resolve shortener URL {url}: {e}", file=sys.stderr)
        return url

def main():
    import argparse
    parser = argparse.ArgumentParser(description="Select links from Keep combined.json using fzf and output linkvault import commands.")
    parser.add_argument("-i", "--input", default="combined.json", help="Path to combined.json input file")
    parser.add_argument("-o", "--output", default="import_commands.sh", help="Path to output bash script file")
    parser.add_argument("-r", "--resolve-shorteners", action="store_true", help="Resolve link shorteners (like share.google) to their target URLs before saving")
    args = parser.parse_args()

    if not os.path.exists(args.input):
        # Check if the file is one level up or down
        if os.path.exists(os.path.join("..", args.input)):
            args.input = os.path.join("..", args.input)

    if not os.path.exists(args.input):
        print(f"Error: Input file '{args.input}' not found.", file=sys.stderr)
        sys.exit(1)

    print(f"Loading {args.input}...")
    try:
        with open(args.input, "r", encoding="utf-8") as f:
            data = json.load(f)
    except Exception as e:
        print(f"Error reading JSON: {e}", file=sys.stderr)
        sys.exit(1)

    if not isinstance(data, list):
        # Google Keep export could sometimes be a list or a dict of files, combined.json is a list
        print("Error: JSON top-level structure is not a list.", file=sys.stderr)
        sys.exit(1)

    # Extract all links
    all_links = []
    for entry in data:
        all_links.extend(extract_links(entry))

    # Sort all_links by modified/edited timestamp in descending order (most recently modified first)
    all_links.sort(key=lambda x: x.get("timestamp", 0), reverse=True)

    if not all_links:
        print("No links found in the input file.", file=sys.stderr)
        sys.exit(0)

    print(f"Found {len(all_links)} links. Preparing fzf list...")

    # Format entries for fzf: YYYY-MM-DD | Notes | URL
    # We use ANSI colors to make it look premium:
    # Date in Cyan (36), Notes in Bold White (1;37), URL in Green (32)
    choices = []
    for link in all_links:
        date_part = f"\033[36m{link['date']}\033[0m"
        notes_clean = link["notes"].replace("\n", " ").replace("\r", "")
        # Limit notes length for readability in TUI
        if len(notes_clean) > 60:
            notes_clean = notes_clean[:57] + "..."
        notes_part = f"\033[1;37m{notes_clean}\033[0m"
        url_part = f"\033[32m{link['url']}\033[0m"
        
        choice_line = f"{date_part} | {notes_part} | {url_part}"
        choices.append((choice_line, link))

    # Prepare fzf command
    fzf_cmd = [
        "fzf",
        "--ansi",
        "--multi",
        "--exact",
        "--no-sort",
        "--header=Select links to import (Tab: Select/Deselect, Enter: Confirm, Ctrl-A: Select All)",
        "--prompt=Search links: ",
        "--layout=reverse",
        "--border"
    ]

    # Run fzf with stdin
    try:
        # Join selection lines with newline
        input_data = "\n".join(c[0] for c in choices).encode("utf-8")
        process = subprocess.Popen(fzf_cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        stdout, _ = process.communicate(input=input_data)
    except FileNotFoundError:
        print("Error: 'fzf' command not found. Please install fzf.", file=sys.stderr)
        sys.exit(1)

    if process.returncode != 0:
        print("Selection cancelled or failed.", file=sys.stderr)
        sys.exit(0)

    selected_lines = stdout.decode("utf-8").splitlines()
    if not selected_lines:
        print("No items selected.", file=sys.stderr)
        sys.exit(0)

    # Match selected lines back to the links
    # Since ANSI escape sequences are preserved, we can strip them or compare exactly.
    # Comparing exactly is safest.
    choice_map = {c[0]: c[1] for c in choices}
    selected_links = []
    for line in selected_lines:
        if line in choice_map:
            selected_links.append(choice_map[line])
        else:
            # Fallback in case formatting changed or terminal stripped something
            # Let's try matching clean URLs
            ansi_escape = re.compile(r'\x1B(?:[@-Z\\-_]|\[[0-?]*[ -/]*[@-~])')
            clean_line = ansi_escape.sub('', line)
            parts = clean_line.split(" | ")
            if len(parts) >= 3:
                clean_url = parts[-1].strip()
                for c_line, c_link in choices:
                    if c_link["url"] == clean_url:
                        selected_links.append(c_link)
                        break

    if not selected_links:
        print("Could not map selections back to links.", file=sys.stderr)
        sys.exit(1)

    # Resolve shorteners if requested
    if args.resolve_shorteners:
        print("Resolving link shorteners...")
        for link in selected_links:
            orig_url = link["url"]
            resolved_url = resolve_url(orig_url)
            if resolved_url != orig_url:
                print(f"Resolved: {orig_url} -> {resolved_url}")
                link["url"] = resolved_url

    # Format commands
    commands = []
    # If the output file already exists, check if it has a shebang, else write it
    write_header = not os.path.exists(args.output) or os.path.getsize(args.output) == 0

    with open(args.output, "a", encoding="utf-8") as out:
        if write_header:
            out.write("#!/bin/bash\n")
            out.write("# LinkVault import commands generated by keep_importer.py\n")
            out.write("# Ensure LINKVAULT_TOKEN is set in your environment before running this script.\n\n")
        
        for link in selected_links:
            url_esc = shlex.quote(link["url"])
            notes_esc = shlex.quote(link["notes"])
            date_esc = shlex.quote(link["date"])
            cmd = f'./cli/linkvault-cli add {url_esc} -n {notes_esc} -d {date_esc}\n'
            out.write(cmd)
            commands.append(cmd)

    # Make the output file executable
    try:
        os.chmod(args.output, 0o755)
    except Exception:
        pass

    print(f"\nSuccessfully appended {len(selected_links)} commands to '{args.output}'.")
    print("Example command generated:")
    print(f"  {commands[0].strip()}")

if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Deterministic local HTTP server for the AdhamGet download test.

Serves one file with HTTP Range support so the app's multi-connection
downloader is exercised. /health returns the size and sha256 of the file.
"""
import argparse, hashlib, json, os, re, sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

SIZE = 0
NAME = "test.bin"
PATH = ""
DIGEST = ""
PATTERN = bytes(range(256)) * 4096  # 1 MiB block, deterministic


def build(path, size):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    if os.path.exists(path) and os.path.getsize(path) == size:
        return
    with open(path, "wb") as f:
        left = size
        while left > 0:
            chunk = PATTERN[: min(left, len(PATTERN))]
            f.write(chunk)
            left -= len(chunk)


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt, *args):
        sys.stderr.write("%s - %s\n" % (self.address_string(), fmt % args))

    def _send_common(self):
        self.send_header("Accept-Ranges", "bytes")
        self.send_header("Content-Type", "application/octet-stream")

    def do_HEAD(self):
        if self.path.startswith("/health"):
            body = json.dumps({"name": NAME, "size": SIZE, "sha256": DIGEST}).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            return
        self.send_response(200)
        self._send_common()
        self.send_header("Content-Length", str(SIZE))
        self.end_headers()

    def do_GET(self):
        if self.path.startswith("/health"):
            body = json.dumps({"name": NAME, "size": SIZE, "sha256": DIGEST}).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path.split("?")[0] != "/" + NAME:
            self.send_error(404)
            return
        rng = self.headers.get("Range")
        start, end = 0, SIZE - 1
        partial = False
        if rng:
            m = re.match(r"bytes=(\d*)-(\d*)$", rng.strip())
            if m:
                if m.group(1) == "" and m.group(2):
                    start = max(0, SIZE - int(m.group(2)))
                else:
                    start = int(m.group(1) or 0)
                    if m.group(2):
                        end = min(SIZE - 1, int(m.group(2)))
                if start > end or start >= SIZE:
                    self.send_response(416)
                    self.send_header("Content-Range", "bytes */%d" % SIZE)
                    self.send_header("Content-Length", "0")
                    self.end_headers()
                    return
                partial = True
        length = end - start + 1
        self.send_response(206 if partial else 200)
        self._send_common()
        if partial:
            self.send_header("Content-Range", "bytes %d-%d/%d" % (start, end, SIZE))
        self.send_header("Content-Length", str(length))
        self.end_headers()
        with open(PATH, "rb") as f:
            f.seek(start)
            left = length
            while left > 0:
                chunk = f.read(min(262144, left))
                if not chunk:
                    break
                try:
                    self.wfile.write(chunk)
                except (BrokenPipeError, ConnectionResetError):
                    return
                left -= len(chunk)


def main():
    global SIZE, NAME, PATH, DIGEST
    ap = argparse.ArgumentParser()
    ap.add_argument("--port", type=int, default=8099)
    ap.add_argument("--size", type=int, default=5 * 1024 * 1024)
    ap.add_argument("--name", default="test.bin")
    ap.add_argument("--out", required=True)
    a = ap.parse_args()
    SIZE, NAME, PATH = a.size, a.name, a.out
    build(PATH, SIZE)
    h = hashlib.sha256()
    with open(PATH, "rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
    DIGEST = h.hexdigest()
    print("serving %s (%d bytes, sha256 %s) on 127.0.0.1:%d" % (PATH, SIZE, DIGEST, a.port), flush=True)
    ThreadingHTTPServer(("127.0.0.1", a.port), Handler).serve_forever()


if __name__ == "__main__":
    main()

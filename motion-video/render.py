#!/usr/bin/env python3
"""
Deterministic headless Chromium -> ffmpeg renderer for motion-video/index.html.

Usage:
  python3 motion-video/render.py --keyframes   # Quick visual check PNGs (8 scenes)
  python3 motion-video/render.py               # Full 1920x1080 @ 30fps MP4 with audio
"""

import argparse
import functools
import http.server
import os
import socketserver
import subprocess
import sys
import threading
import time
from pathlib import Path
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent
DURATION = 44.0
FPS = 30
WIDTH = 1920
HEIGHT = 1080

KEYFRAMES = [
    ("00-intro.png",     2.2),
    ("01-collect.png",   7.2),
    ("02-triage.png",    13.2),
    ("03-insights.png",  19.2),
    ("04-acp.png",       24.2),
    ("05-sentiment.png", 28.0),
    ("05b-risk.png",     30.6),
    ("06-suite.png",     35.5),
    ("07-outro.png",     41.0),
]

class QuietHandler(http.server.SimpleHTTPRequestHandler):
    def log_message(self, format, *args):
        pass

def start_server(directory: Path):
    handler = functools.partial(QuietHandler, directory=str(directory))
    httpd = socketserver.TCPServer(("127.0.0.1", 0), handler)
    port = httpd.server_address[1]
    thread = threading.Thread(target=httpd.serve_forever, daemon=True)
    thread.start()
    return httpd, port

def wait_ready(page):
    page.evaluate("""async () => {
        await document.fonts.ready;
        const imgs = Array.from(document.querySelectorAll('img'));
        await Promise.all(imgs.map(img => {
            if (img.complete && img.naturalWidth > 0) return Promise.resolve();
            return new Promise((res) => {
                img.addEventListener('load', res, { once: true });
                img.addEventListener('error', res, { once: true });
            });
        }));
    }""")

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--keyframes", action="store_true", help="Render scene keyframe PNGs only")
    parser.add_argument("--out", default=str(ROOT / "discoursa-intro.mp4"), help="Output MP4 path")
    parser.add_argument("--audio", default=str(ROOT / "soundtrack.wav"), help="Input WAV audio path")
    args = parser.parse_args()

    httpd, port = start_server(ROOT)
    url = f"http://127.0.0.1:{port}/index.html?render=1"
    t_start = time.time()

    try:
        with sync_playwright() as p:
            browser = p.chromium.launch(headless=True)
            context = browser.new_context(viewport={"width": WIDTH, "height": HEIGHT}, device_scale_factor=1)
            page = context.new_page()
            page.goto(url, wait_until="networkidle")
            wait_ready(page)

            if args.keyframes:
                kf_dir = ROOT / "keyframes"
                kf_dir.mkdir(exist_ok=True)
                for name, ts in KEYFRAMES:
                    page.evaluate("t => window.setTime(t)", ts)
                    # Wait 2 RAF ticks so browser paints the deterministic frame
                    page.evaluate("() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))")
                    out_file = kf_dir / name
                    page.screenshot(path=str(out_file), type="png")
                    print(f"Saved keyframe {out_file} @ {ts:.1f}s")
                browser.close()
                return

            total_frames = int(round(DURATION * FPS))
            audio_path = Path(args.audio)
            ffmpeg_cmd = [
                "ffmpeg", "-y",
                "-f", "image2pipe",
                "-vcodec", "mjpeg",
                "-r", str(FPS),
                "-i", "-",
            ]
            if audio_path.exists():
                ffmpeg_cmd += ["-i", str(audio_path)]
            ffmpeg_cmd += [
                "-c:v", "libx264",
                "-preset", "medium",
                "-crf", "18",
                "-pix_fmt", "yuv420p",
                "-movflags", "+faststart",
            ]
            if audio_path.exists():
                ffmpeg_cmd += ["-c:a", "aac", "-b:a", "192k", "-shortest"]
            ffmpeg_cmd += [args.out]

            print(f"Rendering {total_frames} frames ({DURATION}s @ {FPS}fps) -> {args.out}")
            proc = subprocess.Popen(ffmpeg_cmd, stdin=subprocess.PIPE)

            try:
                for i in range(total_frames):
                    ts = i / FPS
                    page.evaluate("t => window.setTime(t)", ts)
                    frame_bytes = page.screenshot(type="jpeg", quality=94)
                    proc.stdin.write(frame_bytes)
                    if (i + 1) % 150 == 0 or i + 1 == total_frames:
                        elapsed = time.time() - t_start
                        rate = (i + 1) / max(0.01, elapsed)
                        print(f"  Frame {i+1}/{total_frames} ({(i+1)/total_frames*100:.1f}%) — {rate:.1f} fps", flush=True)
            finally:
                if proc.stdin:
                    proc.stdin.close()
                rc = proc.wait()

            browser.close()
            if rc != 0:
                print(f"ffmpeg failed with exit code {rc}", file=sys.stderr)
                sys.exit(rc)

            # Save poster frame from intro peak
            poster_path = ROOT / "poster.jpg"
            subprocess.run([
                "ffmpeg", "-y", "-ss", "2.4", "-i", args.out,
                "-frames:v", "1", "-q:v", "2", str(poster_path)
            ], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

            size_mb = os.path.getsize(args.out) / (1024 * 1024)
            print(f"Done! {args.out} ({size_mb:.2f} MB) in {time.time() - t_start:.1f}s")
    finally:
        httpd.shutdown()

if __name__ == "__main__":
    main()

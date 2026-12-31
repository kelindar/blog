"""Syndicate one reviewed, live blog article. Never scan or bulk-publish posts."""
import argparse
import hashlib
import io
import json
import os
import re
import subprocess
import time
import xml.etree.ElementTree as ET
from datetime import date, datetime, timezone
from html.parser import HTMLParser
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import unquote, urljoin, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener

import yaml

BLOG = "https://kelindar.dev/"
API = "https://dev.to/api"
MANIFEST = Path("syndication/dev.json")
DISCLOSURE_TAG = "abotwrotethis"
ARTICLE_PATH = re.compile(r"content/posts/\d{4}/\d{2}/[a-z0-9-]+/index\.md")
INLINE = re.compile(r"(\]\(\s*)(<[^>\n]+>|[^\s()]+)(\s*(?:[\"'][^\"'\n]*[\"']\s*)?\))")
IMAGE = re.compile(r"(!\[[^\]\n]*\]\(\s*)(<[^>\n]+>|[^\s()]+)(\s*(?:[\"'][^\"'\n]*[\"']\s*)?\))")
REFERENCE = re.compile(r"(^ {0,3}\[[^]\n]+\]:\s*)(<[^>\n]+>|[^\s]+)")
FENCE = re.compile(r"^ {0,3}(\x60{3,}|~{3,})(.*)$")
CODE = re.compile(r"(\x60+)(.+?)\1")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def timestamp(value):
    if isinstance(value, datetime):
        return value if value.tzinfo else value.replace(tzinfo=timezone.utc)
    if isinstance(value, date):
        return datetime(value.year, value.month, value.day, tzinfo=timezone.utc)
    return timestamp(datetime.fromisoformat(value))


def rewrite_links(body, canonical, raster_sources=None):
    local_urls = set()

    def absolute(value, image=False):
        bracketed = value.startswith("<")
        url = value[1:-1] if bracketed else value
        parts = urlsplit(url)
        if not parts.scheme:
            url = urljoin(canonical, url)
        target = urlsplit(url)
        require(target.scheme in ("https", "http"), "Unsupported link scheme")
        if image and target.path.lower().endswith(".svg"):
            require(url.startswith(canonical) and not target.fragment and not target.query,
                    "SVG images need a sibling PNG in this post bundle")
            original = url
            url = target._replace(path=target.path[:-4] + ".dev.png").geturl()
            if raster_sources is not None:
                raster_sources[url] = original
        if url.startswith(BLOG) and (image or not parts.scheme and not parts.netloc):
            local_urls.add(url.split("#", 1)[0])
        return f"<{url}>" if bracketed else url

    def rewrite(text):
        require(text.count("![") == len(IMAGE.findall(text)), "Use inline Markdown image syntax")
        text = IMAGE.sub(lambda m: m[1] + absolute(m[2], image=True) + m[3], text)
        text = INLINE.sub(lambda m: m[1] + absolute(m[2]) + m[3], text)
        text = REFERENCE.sub(lambda m: m[1] + absolute(m[2]), text)
        # Unsupported Markdown destinations and Hugo-specific rendering need an editorial review.
        require(text.count("](") == len(INLINE.findall(text)), "Unsupported Markdown link")
        require(not re.search(r"{{[<%]|<(?:img|a|source)\b", text, re.I), "Unsupported HTML or shortcode")
        return text

    lines = []
    fence = None
    for line in body.splitlines(keepends=True):
        marker = FENCE.match(line)
        if fence:
            lines.append(line)
            if marker and marker[1][0] == fence[0] and len(marker[1]) >= len(fence) and not marker[2].strip():
                fence = None
            continue
        if marker:
            fence = marker[1]
            lines.append(line)
            continue
        if line.startswith(("    ", "\t")):
            lines.append(line)
            continue
        parts = []
        start = 0
        for match in CODE.finditer(line):
            parts.extend((rewrite(line[start:match.start()]), match[0]))
            start = match.end()
        parts.append(rewrite(line[start:]))
        lines.append("".join(parts))
    require(fence is None, "Unclosed Markdown code fence")
    return "".join(lines), local_urls


def prepare(source, article_path, tags, now, raster_sources=None):
    require(ARTICLE_PATH.fullmatch(article_path), "Select a dated post's index.md")
    require(isinstance(tags, list) and 1 <= len(tags) <= 4 and len(set(tags)) == len(tags)
            and all(isinstance(tag, str) and re.fullmatch(r"[a-z0-9][a-z0-9-]{0,29}", tag) for tag in tags),
            "Supply one to four relevant DEV tags")
    tags = [tag for tag in tags if tag != DISCLOSURE_TAG]
    require(1 <= len(tags) <= 3, "Supply one to three topic tags; DEV reserves one for disclosure")
    tags.append(DISCLOSURE_TAG)
    match = re.fullmatch(r"---\n(.*?)\n---\n(.*)", source, re.S)
    require(match, "Expected YAML front matter")
    meta = yaml.safe_load(match[1])
    require(isinstance(meta, dict), "Invalid front matter")
    meta = {key.lower(): value for key, value in meta.items()}
    require(meta.get("draft") is False, "Only explicitly published posts are allowed")
    require("date" in meta and timestamp(meta["date"]) <= now, "Post date is in the future or missing")
    if meta.get("publishdate"):
        require(timestamp(meta["publishdate"]) <= now, "Post publishDate is in the future")
    if meta.get("expirydate"):
        require(timestamp(meta["expirydate"]) > now, "Post has expired")
    require(not any(meta.get(key) for key in ("url", "slug", "canonicalurl")), "Custom post URLs need review")
    require(isinstance(meta.get("title"), str) and meta["title"].strip(), "Post title is missing")
    canonical = BLOG + article_path.removeprefix("content/").removesuffix("index.md")
    body, local_urls = rewrite_links(match[2].lstrip("\n"), canonical, raster_sources)
    require(body.strip(), "Empty post")
    require(not body.startswith("---"), "Nested front matter must be removed")
    article = {
        "title": meta["title"],
        "body_markdown": body.rstrip() + "\n",
        "canonical_url": canonical,
        "tags": tags,
        "ai_disclosure_level": "some_ai",
        "published": False,
    }
    return article, local_urls


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def read_url(url, method="GET", payload=None, key=None):
    headers = {"User-Agent": "kelindar-blog-syndication"}
    if key:
        headers.update({"api-key": key, "Accept": "application/vnd.forem.api-v1+json"})
    data = None
    if payload is not None:
        headers["Content-Type"] = "application/json"
        data = json.dumps(payload).encode()
    req = Request(url, data=data, headers=headers, method=method)
    try:
        with build_opener(NoRedirect).open(req, timeout=25) as response:
            if method == "GET":
                require(response.status == 200, f"GET {url}: HTTP {response.status}")
            return response.read()
    except HTTPError as exc:
        raise ValueError(f"{method} {url}: HTTP {exc.code}; check before retrying") from None


class PageMetadata(HTMLParser):
    def __init__(self):
        super().__init__()
        self.canonical = []
        self.title = []

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "link" and "canonical" in attrs.get("rel", "").split():
            self.canonical.append(attrs.get("href"))
        if tag == "meta" and attrs.get("property") == "og:title":
            self.title.append(attrs.get("content"))


def png_dimensions(data):
    require(data.startswith(b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
            and data.endswith(b"\x00\x00\x00\x00IEND\xaeB\x60\x82"),
            "Invalid or incomplete PNG")
    width = int.from_bytes(data[16:20], "big")
    height = int.from_bytes(data[20:24], "big")
    require(width > 0 and height > 0, "Invalid PNG dimensions")
    return width, height


def same_png(expected, deployed):
    if expected == deployed:
        return True
    # CDN lossless optimization may change compression and invisible RGB values.
    # This must not accept a resized, visibly different, or color-profile-altered image.
    from PIL import Image
    try:
        if png_dimensions(expected) != png_dimensions(deployed):
            return False
        with Image.open(io.BytesIO(expected)) as a, Image.open(io.BytesIO(deployed)) as b:
            if any(a.info.get(k) != b.info.get(k) for k in ("icc_profile", "gamma", "srgb", "chromaticity")):
                return False
            a, b = a.convert("RGBA"), b.convert("RGBA")
        if a.getchannel("A").tobytes() != b.getchannel("A").tobytes():
            return False
        # Compare the appearance on both extremes; transparent RGB differences are invisible.
        for color in ("black", "white"):
            background = Image.new("RGBA", a.size, color)
            if Image.alpha_composite(background, a).tobytes() != Image.alpha_composite(background, b).tobytes():
                return False
        return True
    except (ValueError, OSError):
        return False


def svg_dimensions(data):
    root = ET.fromstring(data)
    require(root.tag == "{http://www.w3.org/2000/svg}svg", "Not an SVG")
    viewbox = root.attrib.get("viewBox", "").split()
    require(len(viewbox) == 4, "SVG needs a viewBox")
    width, height = (round(2 * float(value)) for value in viewbox[2:])
    require(0 < width <= 10000 and 0 < height <= 10000, "Unsupported SVG dimensions")
    return width, height


def render_diagram(svg, dimensions):
    result = subprocess.run(
        ["inkscape", "--pipe", "--export-type=png", f"--export-width={dimensions[0]}", "--export-filename=-"],
        input=svg, capture_output=True, check=True,
    )
    require(png_dimensions(result.stdout) == dimensions, "Raster dimensions do not match 2x SVG viewBox")
    return result.stdout


def diagram_assets(bundle, canonical, raster_sources, render=False):
    assets = {}
    canonical_path = urlsplit(canonical).path
    for png_url, svg_url in sorted(raster_sources.items()):
        relative = Path(unquote(urlsplit(svg_url).path.removeprefix(canonical_path)))
        require(not relative.is_absolute() and ".." not in relative.parts
                and re.fullmatch(r"(?:[A-Za-z0-9_.-]+/)*[A-Za-z0-9_.-]+\.svg", relative.as_posix()),
                "Unsupported SVG path")
        svg_path = bundle / relative
        png_path = svg_path.with_suffix(".dev.png")
        require(svg_path.resolve().is_relative_to(bundle.resolve())
                and png_path.resolve().is_relative_to(bundle.resolve())
                and not svg_path.is_symlink() and not png_path.is_symlink(),
                "Diagram outside selected post bundle")
        svg = svg_path.read_bytes()
        dimensions = svg_dimensions(svg)
        if render:
            data = render_diagram(svg, dimensions)
            if not png_path.exists() or png_path.read_bytes() != data:
                png_path.write_bytes(data)
                # The workflow stages exactly these paths, never the whole working tree.
                print(png_path)
        png = png_path.read_bytes()
        require(png_dimensions(png) == dimensions, f"Wrong dimensions: {png_path}; render a new draft")
        assets[png_url] = (svg, png)
    return assets


def verify_live(article, local_urls, fetch=read_url, assets=None):
    page = PageMetadata()
    page.feed(fetch(article["canonical_url"]).decode("utf-8"))
    require(page.canonical == [article["canonical_url"]], "Live canonical URL not verified")
    require(page.title == [article["title"]], "Live article title not verified")
    for url in sorted(local_urls - {article["canonical_url"]}):
        data = fetch(url)
        if urlsplit(url).path.lower().endswith(".png"):
            png_dimensions(data)
        if assets and url in assets:
            require(same_png(assets[url][1], data), f"Deployed PNG differs: {url}")


def wait_for_live(article, local_urls, assets):
    deadline = time.monotonic() + 480
    while True:
        try:
            verify_live(article, local_urls, assets=assets)
            return
        except (ValueError, URLError, TimeoutError) as exc:
            if not assets or not os.environ.get("EXPECTED_MAIN_SHA") or time.monotonic() >= deadline:
                raise
            print(f"Waiting for deployment: {exc}", flush=True)
            time.sleep(15)


def verify_main():
    expected = os.environ.get("EXPECTED_MAIN_SHA")
    if expected:
        actual = subprocess.check_output(["git", "ls-remote", "origin", "refs/heads/main"], text=True).split()[0]
        require(actual == expected, "Main changed; rerun the current manifest")


def api_call(key, method, path, payload=None):
    return json.loads(read_url(API + path, method, payload, key))


def payload_sha(article, assets=None):
    payload = article
    if assets:
        payload = {"article": article, "diagrams": {
            url: [hashlib.sha256(data).hexdigest() for data in pair]
            for url, pair in assets.items()
        }}
    return hashlib.sha256(json.dumps(payload, sort_keys=True, ensure_ascii=False).encode()).hexdigest()


def reconcile(call, username, article, action, preview_id=None, preview_sha=None, assets=None):
    require(action in ("draft", "publish"), "Unknown action")
    require(call("GET", "/users/me").get("username") == username, "DEV account does not match manifest")

    def current():
        rows = []
        page = 1
        while True:
            batch = call("GET", f"/articles/me/all?page={page}&per_page=30")
            require(isinstance(batch, list), "Invalid DEV articles response")
            if not batch:
                break
            ids = {row["id"] for row in rows}
            require(all(row["id"] not in ids for row in batch), "DEV pagination repeated")
            rows.extend(batch)
            page += 1
        canonical = article["canonical_url"].rstrip("/")
        matches = [row for row in rows if (row.get("canonical_url") or "").rstrip("/") == canonical]
        require(len(matches) <= 1, "Multiple DEV articles have this canonical URL")
        require(not any(row.get("title") == article["title"] and row not in matches for row in rows),
                "A DEV article has the same title but a different canonical URL")
        return matches[0] if matches else None

    def same(row):
        # /articles/me/all emits the Markdown body and tag_list as an array.
        # The create/update detail's string tag_list is not used here.
        canonical = row.get("canonical_url")
        body = row.get("body_markdown")
        tags = row.get("tag_list")
        return (isinstance(canonical, str) and canonical.rstrip("/") == article["canonical_url"].rstrip("/")
                and row.get("title") == article["title"]
                and isinstance(body, str) and body.rstrip("\n") == article["body_markdown"].rstrip("\n")
                and isinstance(tags, list) and all(isinstance(tag, str) for tag in tags)
                and set(tags) == set(article["tags"]))

    existing = current()
    if action == "publish":
        require(type(preview_id) is int and preview_id > 0 and preview_sha == payload_sha(article, assets),
                "Publish requires the reviewed DEV draft ID and exact preview SHA")
        require(existing and existing["id"] == preview_id and same(existing), "Reviewed DEV draft not found or changed")
    if existing and existing.get("published") is True:
        require(same(existing), "Published DEV article differs; review manually")
        return existing, "already published"
    require(not existing or existing.get("published") is False, "DEV publication state unknown")
    if action == "draft" and existing and same(existing):
        return existing, "draft unchanged"

    payload = {"article": dict(article, published=action == "publish")}
    if existing:
        result = call("PUT", f"/articles/{existing['id']}", payload)
    else:
        require(action == "draft", "Create and review a draft first")
        result = call("POST", "/articles", payload)
    verified = current()
    require(verified and verified["id"] == result["id"] and same(verified)
            and verified.get("published") is (action == "publish"), "DEV write not verified; inspect dashboard")
    return verified, action + " saved"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--dry-run", action="store_true", help="Verify source and live links without DEV API calls")
    mode.add_argument("--render-diagrams", action="store_true", help="Render only selected draft SVGs to PNG; no DEV API calls")
    args = parser.parse_args()
    if not MANIFEST.exists():
        if not args.render_diagrams:
            print("No syndication manifest; nothing to do.")
        return
    config = json.loads(MANIFEST.read_text())
    if config.get("action") == "none":
        if not args.render_diagrams:
            print("Syndication disabled.")
        return
    require(config.get("action") in ("draft", "publish"), "Manifest action must be draft or publish")
    path = config["article"]
    require(ARTICLE_PATH.fullmatch(path), "Select a dated post's index.md")
    source_path = Path(path)
    require(source_path.resolve().is_relative_to(Path.cwd() / "content/posts"), "Post outside content/posts")
    raster_sources = {}
    article, local_urls = prepare(source_path.read_text(), path, config["tags"], datetime.now(timezone.utc), raster_sources)
    if args.render_diagrams and config["action"] == "draft":
        verify_live(article, set())
    assets = diagram_assets(source_path.parent, article["canonical_url"], raster_sources,
                            render=args.render_diagrams and config["action"] == "draft")
    if args.render_diagrams:
        return
    wait_for_live(article, local_urls, assets)
    print(article["canonical_url"])
    print("Preview SHA:", payload_sha(article, assets))
    if args.dry_run:
        print("Dry run; no DEV API calls.")
        return
    key = os.environ.get("DEVTO_API_KEY")
    require(key, "Set DEVTO_API_KEY in repository Actions secrets; never commit the key")
    username = config.get("username")
    require(isinstance(username, str) and re.fullmatch(r"[a-zA-Z0-9_-]+", username), "Supply verified DEV username")
    verify_main()
    row, outcome = reconcile(lambda *a: api_call(key, *a), username, article, config["action"],
                             config.get("preview_id"), config.get("preview_sha"), assets)
    print(outcome, "DEV article ID:", row["id"], "URL:", row["url"])


if __name__ == "__main__":
    main()

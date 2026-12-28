"""Syndicate one reviewed, live blog article. Never scan or bulk-publish posts."""
import argparse
import hashlib
import json
import os
import re
from datetime import date, datetime, timezone
from html.parser import HTMLParser
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urljoin, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener

import yaml

BLOG = "https://kelindar.dev/"
API = "https://dev.to/api"
MANIFEST = Path("syndication/dev.json")
DISCLOSURE = "This article was drafted with AI assistance and reviewed before publication."
ARTICLE_PATH = re.compile(r"content/posts/\d{4}/\d{2}/[a-z0-9-]+/index\.md")
INLINE = re.compile(r"(\]\(\s*)(<[^>\n]+>|[^\s()]+)(\s*(?:[\"'][^\"'\n]*[\"']\s*)?\))")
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


def rewrite_links(body, canonical):
    local_urls = set()

    def absolute(value):
        bracketed = value.startswith("<")
        url = value[1:-1] if bracketed else value
        parts = urlsplit(url)
        if not parts.scheme:
            url = urljoin(canonical, url)
        require(urlsplit(url).scheme in ("https", "http"), "Unsupported link scheme")
        if url.startswith(BLOG) and not parts.scheme and not parts.netloc:
            local_urls.add(url.split("#", 1)[0])
        return f"<{url}>" if bracketed else url

    def rewrite(text):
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


def prepare(source, article_path, tags, now):
    require(ARTICLE_PATH.fullmatch(article_path), "Select a dated post's index.md")
    require(isinstance(tags, list) and 1 <= len(tags) <= 4 and len(set(tags)) == len(tags)
            and all(isinstance(tag, str) and re.fullmatch(r"[a-z0-9][a-z0-9-]{0,29}", tag) for tag in tags),
            "Supply one to four relevant DEV tags")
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
    body, local_urls = rewrite_links(match[2].lstrip("\n"), canonical)
    require(body.strip(), "Empty post")
    require(not body.startswith("---"), "Nested front matter must be removed")
    article = {
        "title": meta["title"],
        "body_markdown": body.rstrip() + "\n\n---\n\n" + DISCLOSURE + "\n",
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


def verify_live(article, local_urls, fetch=read_url):
    page = PageMetadata()
    page.feed(fetch(article["canonical_url"]).decode("utf-8"))
    require(page.canonical == [article["canonical_url"]], "Live canonical URL not verified")
    require(page.title == [article["title"]], "Live article title not verified")
    for url in sorted(local_urls - {article["canonical_url"]}):
        fetch(url)


def api_call(key, method, path, payload=None):
    return json.loads(read_url(API + path, method, payload, key))


def payload_sha(article):
    return hashlib.sha256(json.dumps(article, sort_keys=True, ensure_ascii=False).encode()).hexdigest()


def reconcile(call, username, article, action, preview_id=None, preview_sha=None):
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
        require(type(preview_id) is int and preview_id > 0 and preview_sha == payload_sha(article),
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
    parser.add_argument("--dry-run", action="store_true", help="Verify source and live links without DEV API calls")
    args = parser.parse_args()
    if not MANIFEST.exists():
        print("No syndication manifest; nothing to do.")
        return
    config = json.loads(MANIFEST.read_text())
    if config.get("action") == "none":
        print("Syndication disabled.")
        return
    require(config.get("action") in ("draft", "publish"), "Manifest action must be draft or publish")
    path = config["article"]
    require(ARTICLE_PATH.fullmatch(path), "Select a dated post's index.md")
    source_path = Path(path)
    require(source_path.resolve().is_relative_to(Path.cwd() / "content/posts"), "Post outside content/posts")
    article, local_urls = prepare(source_path.read_text(), path, config["tags"], datetime.now(timezone.utc))
    verify_live(article, local_urls)
    print(article["canonical_url"])
    print("Preview SHA:", payload_sha(article))
    if args.dry_run:
        print("Dry run; no DEV API calls.")
        return
    key = os.environ.get("DEVTO_API_KEY")
    require(key, "Set DEVTO_API_KEY in repository Actions secrets; never commit the key")
    username = config.get("username")
    require(isinstance(username, str) and re.fullmatch(r"[a-zA-Z0-9_-]+", username), "Supply verified DEV username")
    row, outcome = reconcile(lambda *a: api_call(key, *a), username, article, config["action"],
                             config.get("preview_id"), config.get("preview_sha"))
    print(outcome, "DEV article ID:", row["id"], "URL:", row["url"])


if __name__ == "__main__":
    main()

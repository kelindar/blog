"""Share one selected, live blog article through the owner's Buffer channel."""
import base64
import hashlib
import json
import os
import re
import subprocess
import time
from datetime import datetime, timezone
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import Request, build_opener

import yaml

from dev_syndication import (ARTICLE_PATH, BLOG, NoRedirect, PageMetadata, png_dimensions,
                             read_url, require, same_png, timestamp)

API = "https://api.buffer.com"
MANIFEST = Path("syndication/x.json")
HISTORY = Path("syndication/x-history.json")
HANDLE = "kel_"
POST_FIELDS = "id channelId text status externalLink schedulingType assets { id mimeType }"


def digest(value):
    return hashlib.sha256(value.encode()).hexdigest()


def prepare(config, source, now, copy_limit=255):
    fields = {"action", "article", "source_sha256", "text"}
    if config.get("action") == "replace":
        fields.add("replaces")
        require(isinstance(config.get("replaces"), str)
                and re.fullmatch(r"https://x\.com/" + HANDLE + r"/status/\d+", config["replaces"], re.I),
                "Specify the exact deleted X permalink")
    require(set(config) == fields, "Invalid X manifest")
    path = config["article"]
    require(ARTICLE_PATH.fullmatch(path), "Select one dated article")
    require(digest(source) == config["source_sha256"], "Selected article changed; verify the reviewed source")
    match = re.fullmatch(r"---\n(.*?)\n---\n(.*)", source, re.S)
    require(match, "Expected YAML front matter")
    meta = {k.lower(): v for k, v in yaml.safe_load(match[1]).items()}
    require(meta.get("draft") is False, "Only published posts are allowed")
    require("date" in meta and timestamp(meta["date"]) <= now, "Article is not published yet")
    require(not meta.get("publishdate") or timestamp(meta["publishdate"]) <= now, "Future publish date")
    require(not meta.get("expirydate") or timestamp(meta["expirydate"]) > now, "Expired article")
    require(not any(meta.get(k) for k in ("url", "slug", "canonicalurl")), "Custom URL needs review")
    title = meta.get("title")
    require(isinstance(title, str) and title.strip(), "Missing title")
    canonical = BLOG + path.removeprefix("content/").removesuffix("index.md")
    copy = config["text"]
    # shortcut: English ASCII copy only; use twitter-text if multilingual posts are needed.
    allowed = r"[ -~]" if copy_limit == 255 else r"[ -~\n]"
    require(isinstance(copy, str) and 1 <= len(copy) <= copy_limit
            and re.fullmatch(allowed + "+", copy) and copy == copy.strip(),
            f"Use 1–{copy_limit} ASCII characters of commentary")
    require(not re.search(r"https?://|www\.|@", copy, re.I), "Use commentary without extra links or mentions")
    cover = meta.get("cover") or {}
    image = cover.get("image", "")
    require(cover.get("relative") is True and isinstance(image, str)
            and re.fullmatch(r"(?:[A-Za-z0-9_-]+/)*[A-Za-z0-9_.-]+\.png", image),
            "Use a bundle-relative raster PNG cover before sharing")
    return {"title": title, "canonical_url": canonical, "cover": image}, copy + (" " if copy_limit == 255 else "\n\n") + canonical



class CardMetadata(PageMetadata):
    def __init__(self):
        super().__init__()
        self.cards = {"twitter:image": [], "og:image": []}

    def handle_starttag(self, tag, attrs):
        super().handle_starttag(tag, attrs)
        if tag == "meta":
            attrs = dict(attrs)
            key = attrs.get("name") or attrs.get("property")
            if key in self.cards:
                self.cards[key].append(attrs.get("content"))


def verify_card(article, source_path, fetch=read_url):
    canonical = article["canonical_url"]
    card_url = canonical + article["cover"]
    bundle = source_path.parent.resolve()
    asset = bundle / article["cover"]
    require(asset.resolve().is_relative_to(bundle) and not asset.is_symlink(), "Invalid card asset")
    png = asset.read_bytes()
    png_dimensions(png)
    page = CardMetadata()
    page.feed(fetch(canonical).decode("utf-8"))
    require(page.canonical == [canonical] and page.title == [article["title"]], "Live article not verified")
    require(all(images == [card_url] for images in page.cards.values()), "Live X/Open Graph raster metadata differs")
    require(same_png(png, fetch(card_url)), "Deployed card PNG differs")

def graphql(key, query, variables=None):
    request = Request(API, method="POST", data=json.dumps({"query": query, "variables": variables or {}}).encode(),
                      headers={"Authorization": f"Bearer {key}", "Content-Type": "application/json"})
    try:
        with build_opener(NoRedirect).open(request, timeout=30) as response:
            body = json.load(response)
    except HTTPError as exc:
        raise ValueError(f"Buffer HTTP {exc.code}; check connection or key") from None
    require(not body.get("errors") and isinstance(body.get("data"), dict), "Buffer GraphQL error")
    return body["data"]


def find_channel(call):
    orgs = call("query { account { organizations { id } } }")["account"]["organizations"]
    matches = []
    for org in orgs:
        channels = call("query { channels(input: { organizationId: " + json.dumps(org["id"]) + " }) "
                        "{ id name service externalLink isDisconnected isLocked isQueuePaused } }")["channels"]
        for row in channels:
            if row["service"] != "twitter" or row["name"].lstrip("@").lower() != HANDLE:
                continue
            matches.append((org["id"], row))
    require(len(matches) == 1, "Connect exactly one @" + HANDLE + " X channel in Buffer")
    org, row = matches[0]
    if row.get("externalLink"):
        link = urlsplit(row["externalLink"])
        require(link.scheme == "https" and link.hostname in ("x.com", "twitter.com", "www.x.com", "www.twitter.com")
                and link.path.strip("/").lower() == HANDLE, "X profile URL differs")
    require(not any(row[k] for k in ("isDisconnected", "isLocked", "isQueuePaused")),
            "X channel is disconnected, locked or paused")
    return org, row["id"]


def posts(call, org, channel):
    after = None
    # shortcut: stop safely rather than scanning an unbounded personal archive.
    for _ in range(40):
        cursor = ", after: " + json.dumps(after) if after else ""
        page = call("query { posts(first: 50" + cursor + ", input: { organizationId: " + json.dumps(org)
                    + ", filter: { channelIds: [" + json.dumps(channel)
                    + "], status: [draft, scheduled, sending, sent, error] } }) "
                    + "{ edges { node { " + POST_FIELDS + " } } pageInfo { hasNextPage endCursor } } }")["posts"]
        for edge in page["edges"]:
            row = edge["node"]
            require(row["channelId"] == channel, "Buffer returned an unexpected channel")
            yield row
        if not page["pageInfo"]["hasNextPage"]:
            return
        cursor = page["pageInfo"]["endCursor"]
        require(cursor and cursor != after, "Buffer pagination did not advance")
        after = cursor
    raise ValueError("Too many Buffer posts to verify absence; inspect manually")


def has_url(text, canonical):
    for candidate in re.findall(r"https?://[^\s<>]+", text):
        parts = urlsplit(candidate.rstrip(".,);"))
        if (parts.scheme, parts.netloc.lower(), parts.path.rstrip("/")) == (
            "https", "kelindar.dev", urlsplit(canonical).path.rstrip("/")
        ):
            return True
    return False


def permalink(row):
    link = urlsplit(row.get("externalLink") or "")
    require(row["status"] == "sent" and row["schedulingType"] == "automatic"
            and link.scheme == "https" and link.netloc.lower() in ("x.com", "twitter.com", "www.x.com", "www.twitter.com")
            and re.fullmatch(r"/" + HANDLE + r"/status/\d+/?", link.path, re.I),
            "Buffer has not verified an actual X permalink")
    return "https://x.com" + link.path.rstrip("/")


def create(call, channel, text, asset=None):
    result = call("mutation Create($input: CreatePostInput!) { createPost(input: $input) { "
                  "... on PostActionSuccess { post { " + POST_FIELDS + " } } ... on MutationError { message } } }",
                  {"input": {"channelId": channel, "text": text, "mode": "shareNow",
                             "schedulingType": "automatic", "assets": [{"image": {"id": asset}}] if asset else [], "needsApproval": False,
                             "saveToDraft": False, "aiAssisted": True}})["createPost"]
    require(isinstance(result.get("post"), dict) and result["post"].get("id"), "Buffer did not accept the post")
    return result["post"]


def upload_cover(key, org, path):
    png = path.read_bytes()
    png_dimensions(png)
    require(len(png) <= 5 * 1024 * 1024, "X attachment exceeds 5 MB")
    def encode(value):
        return base64.b64encode(value.encode()).decode()
    metadata = "filename " + encode(path.name) + ",organizationId " + encode(org)
    request = Request("https://uploads.buffer.com/uploads", method="POST", data=png,
                      headers={"Authorization": f"Bearer {key}", "Tus-Resumable": "1.0.0",
                               "Content-Type": "application/offset+octet-stream",
                               "Upload-Length": str(len(png)), "Upload-Metadata": metadata})
    try:
        with build_opener(NoRedirect).open(request, timeout=60) as response:
            require(response.status == 201, "Unexpected Buffer upload status")
            asset = json.load(response)
    except HTTPError as exc:
        raise ValueError(f"Buffer image upload HTTP {exc.code}; verify assets:write scope") from None
    require(asset.get("status") == "ready" and asset.get("type") == "image" and asset.get("id"),
            "Buffer image asset is not ready")
    return asset["id"]


def is_replaced(row, previous, previous_copy=None):
    if not previous or row.get("status") != "sent":
        return False
    link = urlsplit(row.get("externalLink") or "")
    post_id = urlsplit(previous).path.rsplit("/", 1)[-1]
    if (link.hostname in ("x.com", "twitter.com", "www.x.com", "www.twitter.com")
            and re.search(r"/status/" + re.escape(post_id) + r"/?$", link.path)):
        return True
    # Buffer may retain a deleted sent record without a usable external URL.
    # Only accept the exact prior payload on this verified channel as fallback.
    try:
        permalink(row)
    except ValueError:
        return bool(previous_copy and digest(row.get("text", "")) == previous_copy)
    return False


def get_post(call, post_id):
    return call("query { post(input: { id: " + json.dumps(post_id) + " }) { " + POST_FIELDS + " } }")["post"]


def reconcile(call, org, channel, canonical, text, history, save, before_send, sleep=time.sleep,
              replace=None, upload=None, send_image=False, post_permalink=permalink):
    record = history.get(canonical)
    previous_copy = None
    channel_hash = digest(channel)
    if record:
        require(record["channel"] == channel_hash, "Channel changed; inspect existing X receipt")
    if replace:
        require(record and upload, "Replacement requires a recorded deleted post and image")
        if record.get("replaces") == replace:
            previous_copy = record.get("replaced_copy")
            if record["status"] == "sent":
                return record["url"]
        else:
            require(record["status"] == "sent" and record["url"] == replace and not record.get("replaces"),
                    "Replacement must name the exact previous sent receipt")
            previous_copy = record["copy"]
            record = None
    elif record and record["status"] == "sent":
        return record["url"]
    if record:
        require(record["status"] == "pending" and record.get("replaces") == replace,
                "Prior X attempt is unresolved; preserve its manifest")
        require(record["copy"] == digest(text), "Pending X attempt uses different copy; reconcile manually")

    matches = [r for r in posts(call, org, channel) if not is_replaced(r, replace, previous_copy)
               and (has_url(r["text"], canonical) or (record and record.get("receipt") == digest(r["id"])))]
    require(len(matches) <= 1, "Multiple Buffer posts for this article; inspect manually")
    if matches:
        row = matches[0]
        require(row["status"] != "draft", "An existing Buffer draft needs manual review")
    else:
        require(not record, "Prior X attempt is unresolved. Check Buffer/X before any retry.")
        asset = upload() if replace or send_image else None
        record = {"channel": channel_hash, "copy": digest(text), "status": "pending"}
        if replace:
            record["replaces"] = replace
            record["replaced_copy"] = previous_copy
        history[canonical] = record
        save(history)  # The receipt must be durable before the irreversible create.
        before_send()
        row = create(call, channel, text, asset)
    require(row["channelId"] == channel and row.get("id"), "Unexpected Buffer receipt")
    if record and record.get("receipt") != digest(row["id"]):
        record["receipt"] = digest(row["id"])
        save(history)
    for _ in range(12):
        if row["status"] == "sent" and row.get("externalLink"):
            url = post_permalink(row)
            if replace or send_image:
                require(any(a.get("mimeType", "").startswith("image/") for a in row.get("assets", [])),
                        "The post is sent but its raster attachment is unverified")
            history[canonical] = {"channel": channel_hash, "copy": digest(text), "status": "sent", "url": url}
            if replace:
                history[canonical]["replaces"] = replace
            save(history)
            return url
        require(row["status"] in ("scheduled", "sending", "sent"), "Buffer did not publish; inspect manually")
        sleep(10)
        post_id = row["id"]
        row = get_post(call, post_id)
        require(row["id"] == post_id and row["channelId"] == channel, "Buffer receipt changed")
    raise ValueError("Buffer publication not yet verified; rerun only to reconcile")


def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()


def current_main():
    require(git("rev-parse", "HEAD") == git("ls-remote", "origin", "refs/heads/main").split()[0],
            "Main changed; rerun the current X manifest")


def persist(history, path=HISTORY):
    current_main()
    path.write_text(json.dumps(history, sort_keys=True, indent=2) + "\n")
    git("add", "--", str(path))
    git("-c", "user.name=github-actions[bot]", "-c",
        "user.email=41898282+github-actions[bot]@users.noreply.github.com",
        "commit", "-m", f"Record {path.stem} syndication attempt")
    git("push", "origin", "HEAD:refs/heads/main")


def main():
    config = json.loads(MANIFEST.read_text())
    action = config["action"]
    if action == "none":
        return
    require(action in ("check", "publish", "replace"), "Unknown action")
    key = os.environ.get("BUFFER_API_KEY")
    require(key, "Set BUFFER_API_KEY in repository Actions secrets")
    current_main()
    call = lambda query, variables=None: graphql(key, query, variables)
    org, channel = find_channel(call)
    if action == "check":
        print("Verified @kel_ X channel; no post created")
        return
    path = config["article"]
    require(ARTICLE_PATH.fullmatch(path) and Path(path).resolve().is_relative_to(Path.cwd() / "content/posts"),
            "Invalid article path")
    article, text = prepare(config, Path(path).read_bytes().decode("utf-8"), datetime.now(timezone.utc))
    verify_card(article, Path(path))
    history = json.loads(HISTORY.read_text())
    url = reconcile(call, org, channel, article["canonical_url"], text, history, persist, current_main,
                    replace=config.get("replaces"), send_image=True,
                    upload=lambda: upload_cover(key, org, Path(path).parent / article["cover"]))
    print("Verified X post:", url)


if __name__ == "__main__":
    main()

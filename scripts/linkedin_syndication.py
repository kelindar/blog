"""Share one approved, live article on Roman's personal LinkedIn profile."""
import json
import os
import re
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import unquote, urlsplit

from x_syndication import (ARTICLE_PATH, current_main, graphql, persist, prepare, reconcile,
                           require, upload_cover, verify_card)

MANIFEST = Path("syndication/linkedin.json")
HISTORY = Path("syndication/linkedin-history.json")
PROFILE = "atachiants"


def find_channel(call):
    matches = []
    for org in call("query { account { organizations { id } } }")["account"]["organizations"]:
        rows = call("query { channels(input: { organizationId: " + json.dumps(org["id"]) + " }) "
                    "{ id name displayName service type externalLink isDisconnected isLocked isQueuePaused } }")["channels"]
        for row in rows:
            if row["service"] != "linkedin" or row["type"] != "profile":
                continue
            link = urlsplit(row.get("externalLink") or "")
            name = (row.get("displayName") or row.get("name") or "").strip().lower()
            if link.netloc:
                correct = (link.scheme == "https" and (link.hostname == "linkedin.com"
                           or link.hostname.endswith(".linkedin.com"))
                           and link.path.rstrip("/").lower() == "/in/" + PROFILE)
            else:
                correct = name == "roman atachiants" or row.get("name", "").lower() == PROFILE
            if correct:
                matches.append((org["id"], row))
    require(len(matches) == 1, "Connect exactly one Roman Atachiants personal LinkedIn profile")
    org, row = matches[0]
    require(not any(row[k] for k in ("isDisconnected", "isLocked", "isQueuePaused")),
            "LinkedIn profile is disconnected, locked or paused")
    return org, row["id"]


def permalink(row):
    link = urlsplit(row.get("externalLink") or "")
    path = unquote(link.path)
    require(row["status"] == "sent" and row["schedulingType"] == "automatic"
            and link.scheme == "https" and link.hostname in ("www.linkedin.com", "linkedin.com")
            and (re.fullmatch(r"/feed/update/urn:li:(?:activity|share|ugcPost):\d+/?", path)
                 or re.fullmatch(r"/posts/[^/]+-activity-\d+[^/]*/?", path)),
            "Buffer has not verified an actual LinkedIn post permalink")
    return "https://www.linkedin.com" + link.path


def main():
    config = json.loads(MANIFEST.read_text())
    action = config["action"]
    if action == "none":
        return
    require(action in ("check", "publish"), "Unknown LinkedIn action")
    key = os.environ.get("BUFFER_API_KEY")
    require(key, "Set BUFFER_API_KEY in repository Actions secrets")
    current_main()
    call = lambda query, variables=None: graphql(key, query, variables)
    org, channel = find_channel(call)
    if action == "check":
        print("Verified Roman Atachiants personal LinkedIn profile; no post created")
        return
    path = Path(config["article"])
    require(ARTICLE_PATH.fullmatch(str(path)) and path.resolve().is_relative_to(Path.cwd() / "content/posts"),
            "Invalid article path")
    article, text = prepare(config, path.read_bytes().decode("utf-8"), datetime.now(timezone.utc),
                            copy_limit=1000)
    verify_card(article, path)
    url = reconcile(call, org, channel, article["canonical_url"], text, json.loads(HISTORY.read_text()),
                    lambda h: persist(h, HISTORY), current_main,
                    send_image=True, post_permalink=permalink,
                    upload=lambda: upload_cover(key, org, path.parent / article["cover"]))
    print("Verified LinkedIn post:", url)


if __name__ == "__main__":
    main()

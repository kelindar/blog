import copy
import unittest
from datetime import datetime, timezone

import dev_syndication as dev

PATH = "content/posts/2026/12/example/index.md"
NOW = datetime(2026, 12, 28, tzinfo=timezone.utc)
SOURCE = """---
title: An example
date: 2026-12-27T10:00:00+04:00
draft: false
---

A [local article](/posts/2021/06/column/), [example](example.go),
![diagram](img/local.svg) and [repo](https://github.com/kelindar/table).
[ref]: evidence.txt

\x60\x60\x60go
literal := "[x](not-a-link)"
\x60\x60\x60

Inline code: \x60[x](not-a-link)\x60.
"""


class PrepareTest(unittest.TestCase):
    def test_links_and_disclosure(self):
        article, urls = dev.prepare(SOURCE, PATH, ["go"], NOW)
        base = "https://kelindar.dev/posts/2026/12/example/"
        self.assertEqual(article["canonical_url"], base)
        for path in ("example.go", "img/local.svg", "evidence.txt"):
            self.assertIn(base + path, article["body_markdown"])
            self.assertIn(base + path, urls)
        self.assertIn("https://kelindar.dev/posts/2021/06/column/", urls)
        self.assertIn("https://github.com/kelindar/table", article["body_markdown"])
        self.assertIn('literal := "[x](not-a-link)"', article["body_markdown"])
        self.assertIn("\x60[x](not-a-link)\x60", article["body_markdown"])
        self.assertIn(dev.DISCLOSURE, article["body_markdown"])
        self.assertFalse(article["published"])
        self.assertFalse(article["body_markdown"].startswith("---"))

    def test_reject_unpublished_and_future(self):
        for source in (SOURCE.replace("draft: false", "draft: true"),
                       SOURCE.replace("draft: false", ""),
                       SOURCE.replace("2026-12-27", "2027-01-01"),
                       SOURCE.replace("draft: false", "draft: false\npublishdate: 2027-01-01"),
                       SOURCE.replace("draft: false", "draft: false\nexpiryDate: 2026-12-26")):
            with self.subTest(source=source), self.assertRaises(ValueError):
                dev.prepare(source, PATH, ["go"], NOW)

    def test_reject_paths_and_unsupported_content(self):
        for source, path in ((SOURCE, "../index.md"),
                             (SOURCE, "content/posts/2026/12/../index.md"),
                             (SOURCE.replace("draft: false", "draft: false\nurl: /elsewhere/"), PATH),
                             (SOURCE + "\n<img src=\"relative.png\">\n", PATH),
                             (SOURCE + "\n{{< figure src=\"relative.png\" >}}\n", PATH)):
            with self.subTest(path=path), self.assertRaises(ValueError):
                dev.prepare(source, path, ["go"], NOW)

    def test_live_metadata_and_links(self):
        article, urls = dev.prepare(SOURCE, PATH, ["go"], NOW)
        seen = []

        def fetch(url):
            seen.append(url)
            return f'<link rel="canonical" href="{article["canonical_url"]}"><meta property="og:title" content="{article["title"]}">'.encode()

        dev.verify_live(article, urls, fetch)
        self.assertEqual(set(seen), urls | {article["canonical_url"]})
        for html in (b"<html>not published</html>", b'<link rel="canonical" href="https://elsewhere.com/">'):
            with self.assertRaises(ValueError):
                dev.verify_live(article, urls, lambda _: html)


class Fake:
    def __init__(self, rows=(), username="roman"):
        self.rows = list(copy.deepcopy(rows))
        self.username = username
        self.writes = []

    def __call__(self, method, path, payload=None):
        if path == "/users/me":
            return {"username": self.username}
        if path.startswith("/articles/me/all?page="):
            page = int(path.split("=")[1].split("&")[0])
            return copy.deepcopy(self.rows[(page - 1) * 30: page * 30])
        self.writes.append((method, path, payload))
        assert method in ("POST", "PUT")
        article = copy.deepcopy(payload["article"])
        assert isinstance(article["tags"], list)
        assert article["ai_disclosure_level"] == "some_ai"
        row = {
            "type_of": "article",
            "id": 1000 if method == "POST" else int(path.rsplit("/", 1)[-1]),
            "title": article["title"],
            "body_markdown": article["body_markdown"],
            "published": article["published"],
            "canonical_url": article["canonical_url"],
            "tag_list": article["tags"],
            "url": "https://dev.to/roman/example-123",
            "user": {"username": self.username},
        }
        self.rows = [r for r in self.rows if r["id"] != row["id"]] + [row]
        # Unlike /articles/me/all, the create/update detail does not have published
        # and uses a string tag_list, plus a separate array of tags.
        detail = {key: value for key, value in row.items() if key != "published"}
        detail["tags"] = row["tag_list"]
        detail["tag_list"] = ", ".join(row["tag_list"])
        detail["ai_disclosure_level"] = article["ai_disclosure_level"]
        return detail


class ReconcileTest(unittest.TestCase):
    def setUp(self):
        self.article, _ = dev.prepare(SOURCE, PATH, ["go"], NOW)

    def draft(self, fake):
        return dev.reconcile(fake, "roman", self.article, "draft")

    def publish(self, fake, row):
        return dev.reconcile(fake, "roman", self.article, "publish", row["id"], dev.payload_sha(self.article))

    def test_create_draft_once_and_publish_only_reviewed(self):
        fake = Fake()
        row, _ = self.draft(fake)
        self.assertFalse(row["published"])
        self.assertEqual(len(fake.writes), 1)
        self.draft(fake)
        self.assertEqual(len(fake.writes), 1)
        row, _ = self.publish(fake, row)
        self.assertTrue(row["published"])
        self.assertEqual(len(fake.writes), 2)
        self.draft(fake)
        self.publish(fake, row)
        self.assertEqual(len(fake.writes), 2)

    def test_account_duplicate_title_and_uuid_guard(self):
        with self.assertRaises(ValueError):
            self.draft(Fake(username="other"))
        fake = Fake([{"id": 1, "title": self.article["title"], "canonical_url": "https://other.example/"}])
        with self.assertRaises(ValueError):
            self.draft(fake)
        self.assertFalse(fake.writes)
        fake = Fake([{"id": 1, "canonical_url": self.article["canonical_url"]},
                     {"id": 2, "canonical_url": self.article["canonical_url"].rstrip("/")}])
        with self.assertRaises(ValueError):
            self.draft(fake)
        self.assertFalse(fake.writes)

    def test_dedup_across_pages(self):
        fake = Fake([{"id": i, "canonical_url": f"https://other.example/{i}"} for i in range(35)])
        row, _ = self.draft(fake)
        self.assertEqual(row["id"], 1000)
        self.draft(fake)
        self.assertEqual(len(fake.writes), 1)

    def test_stale_preview_or_missing_draft_never_publishes(self):
        fake = Fake()
        with self.assertRaises(ValueError):
            self.publish(fake, {"id": 1000})
        self.assertFalse(fake.writes)
        row, _ = self.draft(fake)
        with self.assertRaises(ValueError):
            dev.reconcile(fake, "roman", self.article, "publish", row["id"], "wrong")
        fake.rows[0]["body_markdown"] += "Changed after preview."
        with self.assertRaises(ValueError):
            self.publish(fake, row)
        self.assertEqual(len(fake.writes), 1)

    def test_authenticated_list_requires_complete_body_and_tags(self):
        self.article["tags"] = ["go", "database"]
        fake = Fake()
        row, _ = self.draft(fake)
        fake.rows[0]["tag_list"] = ["database", "go"]
        self.draft(fake)
        self.assertEqual(len(fake.writes), 1)
        fake.rows[0]["tag_list"] = "database, go"
        with self.assertRaises(ValueError):
            self.publish(fake, row)
        fake.rows[0]["tag_list"] = ["go", "database"]
        fake.rows[0]["body_markdown"] = "---\npublished: false\n---\n" + self.article["body_markdown"]
        with self.assertRaises(ValueError):
            self.publish(fake, row)
        fake.rows[0]["body_markdown"] = None
        with self.assertRaises(ValueError):
            self.publish(fake, row)
        self.assertEqual(len(fake.writes), 1)

    def test_default_updates_existing_draft_but_not_published(self):
        fake = Fake()
        row, _ = self.draft(fake)
        self.article["body_markdown"] += "\nSource changed."
        row, _ = self.draft(fake)
        self.assertFalse(row["published"])
        self.assertEqual(fake.writes[-1][0], "PUT")
        self.publish(fake, row)
        self.article["title"] += " updated"
        with self.assertRaises(ValueError):
            self.draft(fake)
        self.assertEqual(len(fake.writes), 3)


if __name__ == "__main__":
    unittest.main()

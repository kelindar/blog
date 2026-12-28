import copy
import io
import struct
import unittest
import zlib
from contextlib import redirect_stdout
from pathlib import Path
from unittest.mock import patch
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
![diagram](img/local.svg), [SVG source](img/local.svg) and [repo](https://github.com/kelindar/table).
[ref]: evidence.txt

\x60\x60\x60go
literal := "[x](not-a-link)"
\x60\x60\x60

Inline code: \x60[x](not-a-link)\x60.
"""


SVG = b'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1"/></svg>'


def png(pixel=0):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 2, 2, 8, 0, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(bytes([0, pixel, pixel, 0, pixel, pixel])))
            + chunk(b"IEND", b""))


class PrepareTest(unittest.TestCase):
    def test_links_and_disclosure(self):
        sources = {}
        article, urls = dev.prepare(SOURCE, PATH, ["go"], NOW, sources)
        base = "https://kelindar.dev/posts/2026/12/example/"
        self.assertEqual(article["canonical_url"], base)
        for path in ("example.go", "img/local.svg", "img/local.dev.png", "evidence.txt"):
            self.assertIn(base + path, article["body_markdown"])
            self.assertIn(base + path, urls)
        self.assertIn(f"![diagram]({base}img/local.dev.png)", article["body_markdown"])
        self.assertIn(f"[SVG source]({base}img/local.svg)", article["body_markdown"])
        self.assertEqual(sources, {base + "img/local.dev.png": base + "img/local.svg"})
        self.assertIn("https://kelindar.dev/posts/2021/06/column/", urls)
        self.assertIn("https://github.com/kelindar/table", article["body_markdown"])
        self.assertIn('literal := "[x](not-a-link)"', article["body_markdown"])
        self.assertIn("\x60[x](not-a-link)\x60", article["body_markdown"])
        self.assertTrue(article["body_markdown"].endswith("Inline code: \x60[x](not-a-link)\x60.\n"))
        self.assertEqual(article["tags"], ["go", dev.DISCLOSURE_TAG])
        self.assertEqual(article["ai_disclosure_level"], "some_ai")
        self.assertFalse(article["published"])
        self.assertFalse(article["body_markdown"].startswith("---"))

    def test_disclosure_tag_reserves_one_slot(self):
        tags = ["go", "database", "performance"]
        article, _ = dev.prepare(SOURCE, PATH, tags, NOW)
        self.assertEqual(article["tags"], tags + [dev.DISCLOSURE_TAG])
        article, _ = dev.prepare(SOURCE, PATH, tags + [dev.DISCLOSURE_TAG], NOW)
        self.assertEqual(article["tags"], tags + [dev.DISCLOSURE_TAG])
        with self.assertRaises(ValueError):
            dev.prepare(SOURCE, PATH, tags + ["architecture"], NOW)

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
                             (SOURCE + "\n{{< figure src=\"relative.png\" >}}\n", PATH),
                             (SOURCE + "\n![external](https://other.example/img.svg)\n", PATH),
                             (SOURCE + "\n![ref][diagram]\n[diagram]: img/reference.svg\n", PATH)):
            with self.subTest(path=path), self.assertRaises(ValueError):
                dev.prepare(source, path, ["go"], NOW)

    def test_live_metadata_and_links(self):
        article, urls = dev.prepare(SOURCE, PATH, ["go"], NOW)
        seen = []

        def fetch(url):
            seen.append(url)
            if url.endswith(".png"):
                return png()
            return f'<link rel="canonical" href="{article["canonical_url"]}"><meta property="og:title" content="{article["title"]}">'.encode()

        png_url = article["canonical_url"] + "img/local.dev.png"
        dev.verify_live(article, urls, fetch, {png_url: (SVG, png())})
        for invalid in (b"<html>404</html>", png(255), png()[:-4]):
            with self.assertRaises(ValueError):
                dev.verify_live(article, urls, lambda url: invalid if url == png_url else fetch(url),
                                {png_url: (SVG, png())})
        self.assertEqual(set(seen), urls | {article["canonical_url"]})
        for html in (b"<html>not published</html>", b'<link rel="canonical" href="https://elsewhere.com/">'):
            with self.assertRaises(ValueError):
                dev.verify_live(article, urls, lambda _: html)


class DiagramTest(unittest.TestCase):
    def test_render_only_sibling_png_and_reuse_existing(self):
        sources = {}
        article, _ = dev.prepare(SOURCE, PATH, ["go"], NOW, sources)
        bundle = Path(PATH).parent
        svg_path = bundle / "img/local.svg"
        png_path = bundle / "img/local.dev.png"
        ordinary = bundle / "img/local.png"
        files = {svg_path: SVG, ordinary: b"existing blog image"}
        out = io.StringIO()
        with patch.object(dev.Path, "read_bytes", lambda path: files[path]), \
             patch.object(dev.Path, "exists", lambda path: path in files), \
             patch.object(dev.Path, "write_bytes", lambda path, data: files.update({path: data})), \
             patch.object(dev, "render_diagram", return_value=png()) as render, redirect_stdout(out):
            assets = dev.diagram_assets(bundle, article["canonical_url"], sources, render=True)
            self.assertEqual(out.getvalue(), str(png_path) + "\n")
            self.assertEqual(files[svg_path], SVG)
            self.assertEqual(files[ordinary], b"existing blog image")
            self.assertEqual(files[png_path], png())
            self.assertEqual(assets[article["canonical_url"] + "img/local.dev.png"], (SVG, png()))
            out.truncate(0)
            out.seek(0)
            dev.diagram_assets(bundle, article["canonical_url"], sources, render=True)
            self.assertEqual(out.getvalue(), "")
            render.reset_mock()
            dev.diagram_assets(bundle, article["canonical_url"], sources, render=False)
            render.assert_not_called()

    def test_dimensions_and_asset_hash(self):
        self.assertEqual(dev.svg_dimensions(SVG), (2, 2))
        self.assertEqual(dev.png_dimensions(png()), (2, 2))
        article, _ = dev.prepare(SOURCE, PATH, ["go"], NOW)
        url = article["canonical_url"] + "img/local.dev.png"
        sha = dev.payload_sha(article, {url: (SVG, png())})
        self.assertNotEqual(sha, dev.payload_sha(article, {url: (SVG + b" ", png())}))
        self.assertNotEqual(sha, dev.payload_sha(article, {url: (SVG, png(255))}))
        with patch.object(dev.subprocess, "run") as execute:
            execute.return_value.stdout = png()
            self.assertEqual(dev.render_diagram(SVG, (2, 2)), png())
            self.assertIn("--export-width=2", execute.call_args.args[0])
            with self.assertRaises(ValueError):
                dev.render_diagram(SVG, (4, 4))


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

    def test_changed_diagram_cannot_publish_old_preview(self):
        fake = Fake()
        row, _ = self.draft(fake)
        url = self.article["canonical_url"] + "img/local.dev.png"
        sha = dev.payload_sha(self.article, {url: (SVG, png())})
        with self.assertRaises(ValueError):
            dev.reconcile(fake, "roman", self.article, "publish", row["id"], sha,
                          {url: (SVG, png(255))})
        self.assertEqual(len(fake.writes), 1)

    def test_authenticated_list_requires_complete_body_and_tags(self):
        self.article["tags"] = ["go", "database", dev.DISCLOSURE_TAG]
        fake = Fake()
        row, _ = self.draft(fake)
        fake.rows[0]["tag_list"] = ["database", "go", dev.DISCLOSURE_TAG]
        self.draft(fake)
        self.assertEqual(len(fake.writes), 1)
        fake.rows[0]["tag_list"] = "database, go"
        with self.assertRaises(ValueError):
            self.publish(fake, row)
        fake.rows[0]["tag_list"] = ["go", "database"]
        with self.assertRaises(ValueError):
            self.publish(fake, row)
        fake.rows[0]["tag_list"] = ["go", "database", dev.DISCLOSURE_TAG]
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

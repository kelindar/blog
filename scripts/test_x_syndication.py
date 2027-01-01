import json
import os
from contextlib import chdir
import tempfile
import unittest
from pathlib import Path
from datetime import datetime, timezone
from unittest.mock import Mock, patch

import x_syndication as x

SOURCE = "---\ntitle: Example\ndate: 2026-12-31\ndraft: false\ncover:\n  image: img/cover.dev.png\n  relative: true\n---\nEvidence.\n"
PATH = "content/posts/2026/12/example/index.md"
CANONICAL = "https://kelindar.dev/posts/2026/12/example/"
COPY = "How I tested a new memory system. " + CANONICAL
CHANNEL = "test-channel"
POST = {
    "id": "internal-post", "channelId": CHANNEL, "text": COPY,
    "status": "sent", "externalLink": "https://twitter.com/kel_/status/123",
    "schedulingType": "automatic",
}


def channel(name="kel_", **extra):
    return dict({"id": CHANNEL, "service": "twitter", "name": name,
                 "externalLink": "https://x.com/kel_", "isDisconnected": False,
                 "isLocked": False, "isQueuePaused": False}, **extra)


def page(rows, has_next=False, cursor=None):
    return {"posts": {"edges": [{"node": r} for r in rows],
                      "pageInfo": {"hasNextPage": has_next, "endCursor": cursor}}}


def run(call, history, save=Mock(), before=Mock()):
    return x.reconcile(call, "org", CHANNEL, CANONICAL, COPY, history, save, before, sleep=lambda _: None)


class PrepareTest(unittest.TestCase):
    def prepare(self, source=SOURCE, **extra):
        config = dict({"action": "publish", "article": PATH, "source_sha256": x.digest(source),
                       "text": "How I tested a new memory system."}, **extra)
        return x.prepare(config, source, datetime(2026, 12, 31, 12, tzinfo=timezone.utc))

    def test_prepare(self):
        article, text = self.prepare()
        self.assertEqual(article, {"title": "Example", "canonical_url": CANONICAL, "cover": "img/cover.dev.png"})
        self.assertEqual(text, COPY)

    def test_reject_draft_future_hash_path_and_copy(self):
        for source in (SOURCE.replace("false", "true"), SOURCE.replace("2026-12-31", "2027-01-01")):
            with self.assertRaises(ValueError):
                self.prepare(source)
        for extra in ({"source_sha256": "bad"}, {"article": "../secret"}, {"text": "https://example.com"},
                      {"text": "@someone"}, {"text": "a" * 256}):
            with self.assertRaises(ValueError):
                self.prepare(**extra)

    def test_cover_must_be_bundle_relative_png(self):
        for source in (SOURCE.replace("cover.dev.png", "cover.svg"),
                       SOURCE.replace("relative: true", "relative: false"),
                       SOURCE.replace("img/cover.dev.png", "../cover.png")):
            with self.assertRaises(ValueError):
                self.prepare(source)

    def test_card_matches_live_png(self):
        article, _ = self.prepare()
        url = CANONICAL + article["cover"]
        html = f'<link rel="canonical" href="{CANONICAL}"><meta property="og:title" content="Example"><meta property="og:image" content="{url}"><meta name="twitter:image" content="{url}">'
        # Minimal signature, IHDR dimensions and IEND checked by the shared validator.
        png = bytes.fromhex("89504e470d0a1a0a0000000d4948445200000001000000010000000049454e44ae426082")
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "index.md"
            asset = p.parent / article["cover"]
            asset.parent.mkdir()
            asset.write_bytes(png)
            x.verify_card(article, p, lambda u: html.encode() if u == CANONICAL else png)
            with self.assertRaises(ValueError):
                x.verify_card(article, p, lambda u: html.replace(url, "https://kelindar.dev/cover.svg").encode())
            with self.assertRaises(ValueError):
                x.verify_card(article, p, lambda u: html.encode() if u == CANONICAL else b"bad")

    def test_url_matches_only_canonical(self):
        self.assertTrue(x.has_url(COPY + "?utm_source=x", CANONICAL))
        self.assertFalse(x.has_url(COPY.replace("kelindar.dev", "badkelindar.dev"), CANONICAL))
        self.assertFalse(x.has_url(COPY.replace("example/", "example-extra/"), CANONICAL))


class ChannelTest(unittest.TestCase):
    def test_exact_connected_channel(self):
        call = Mock(side_effect=[{"account": {"organizations": [{"id": "org"}]}},
                                 {"channels": [channel("other"), channel("@Kel_")]}])
        self.assertEqual(x.find_channel(call), ("org", CHANNEL))

    def test_wrong_or_disabled_channel(self):
        for rows in ([channel("other")], [channel(isQueuePaused=True)], [channel(isDisconnected=True)],
                     [channel(), channel()], [channel(externalLink="https://x.com/someone_else")]):
            call = Mock(side_effect=[{"account": {"organizations": [{"id": "org"}]}}, {"channels": rows}])
            with self.assertRaises(ValueError):
                x.find_channel(call)


class ReconcileTest(unittest.TestCase):
    def test_create_persists_before_irreversible_call_and_rerun_noop(self):
        history = {}
        snapshots = []
        def save(h):
            snapshots.append(json.loads(json.dumps(h)))
        def call(query, variables=None):
            if "posts(" in query:
                return page([])
            self.assertEqual(snapshots[-1][CANONICAL]["status"], "pending")
            self.assertEqual(variables["input"]["mode"], "shareNow")
            self.assertEqual(variables["input"]["text"], COPY)
            return {"createPost": {"post": POST}}
        api = Mock(side_effect=call)
        self.assertEqual(run(api, history, save), "https://x.com/kel_/status/123")
        self.assertEqual(history[CANONICAL]["status"], "sent")
        retry = Mock(side_effect=AssertionError("must not call Buffer again"))
        self.assertEqual(run(retry, history), "https://x.com/kel_/status/123")

    def test_lost_response_reconciles_without_create(self):
        history = {}
        lost = Mock(side_effect=[page([]), TimeoutError("lost response")])
        with self.assertRaises(TimeoutError):
            run(lost, history, Mock())
        self.assertEqual(history[CANONICAL]["status"], "pending")
        empty = Mock(return_value=page([]))
        with self.assertRaisesRegex(ValueError, "unresolved"):
            run(empty, history)
        self.assertEqual(empty.call_count, 1)
        found = Mock(return_value=page([POST]))
        self.assertEqual(run(found, history, Mock()), "https://x.com/kel_/status/123")
        self.assertEqual(found.call_count, 1)

    def test_existing_url_other_copy_pagination(self):
        row = dict(POST, text="Different commentary " + CANONICAL + "?utm_source=x")
        call = Mock(side_effect=[page([], True, "next"), page([row])])
        self.assertEqual(run(call, {}, Mock()), "https://x.com/kel_/status/123")
        self.assertEqual(call.call_count, 2)

    def test_mutation_error_not_success_even_http_200(self):
        history = {}
        call = Mock(side_effect=[page([]), {"createPost": {"message": "failed"}}])
        with self.assertRaises(ValueError):
            run(call, history, Mock())
        self.assertEqual(history[CANONICAL]["status"], "pending")

    def test_failed_persist_prevents_create(self):
        call = Mock(return_value=page([]))
        with self.assertRaises(RuntimeError):
            run(call, {}, Mock(side_effect=RuntimeError("git push failed")))
        self.assertEqual(call.call_count, 1)

    def test_scheduled_is_not_published(self):
        scheduled = dict(POST, status="scheduled", externalLink=None)
        sent = Mock(side_effect=[page([]), {"createPost": {"post": scheduled}}, {"post": POST}])
        self.assertEqual(run(sent, {}, Mock()), "https://x.com/kel_/status/123")
        never_sent = Mock(side_effect=[page([]), {"createPost": {"post": scheduled}}] + [{"post": scheduled}] * 12)
        h = {}
        with self.assertRaisesRegex(ValueError, "not yet verified"):
            run(never_sent, h, Mock())
        self.assertEqual(h[CANONICAL]["status"], "pending")

    def test_confirmed_deleted_receipt_can_be_replaced_once_with_image(self):
        old_url = "https://x.com/kel_/status/123"
        new = dict(POST, id="new-post", externalLink="https://x.com/kel_/status/456",
                   assets=[{"id": "image", "mimeType": "image/png"}])
        h = {CANONICAL: {"channel": x.digest(CHANNEL), "copy": "old-copy", "status": "sent", "url": old_url}}
        snapshots = []
        def save(history):
            snapshots.append(json.loads(json.dumps(history)))
        def call(query, variables=None):
            if "posts(" in query:
                return page([POST])
            self.assertEqual(snapshots[-1][CANONICAL]["replaces"], old_url)
            self.assertEqual(snapshots[-1][CANONICAL]["status"], "pending")
            self.assertEqual(variables["input"]["assets"], [{"image": {"id": "image"}}])
            return {"createPost": {"post": new}}
        upload = Mock(return_value="image")
        self.assertEqual(x.reconcile(call, "org", CHANNEL, CANONICAL, COPY, h, save, Mock(),
                                     replace=old_url, upload=upload, sleep=lambda _: None),
                         "https://x.com/kel_/status/456")
        self.assertEqual(h[CANONICAL]["replaces"], old_url)
        upload.assert_called_once()
        fail = Mock(side_effect=AssertionError("must not create again"))
        self.assertEqual(x.reconcile(fail, "org", CHANNEL, CANONICAL, COPY, h, save, Mock(),
                                     replace=old_url, upload=fail), "https://x.com/kel_/status/456")

    def test_old_deleted_receipt_may_have_generic_url_or_invalid_metadata(self):
        old = "https://x.com/kel_/status/123"
        prior = x.digest(COPY)
        self.assertTrue(x.is_replaced(dict(POST, externalLink="https://twitter.com/i/web/status/123",
                                          schedulingType=None), old, prior))
        self.assertTrue(x.is_replaced(dict(POST, externalLink="https://x.com/undefined", schedulingType=None),
                                      old, prior))
        self.assertFalse(x.is_replaced(dict(POST, externalLink="https://x.com/kel_/status/456"), old, prior))
        self.assertFalse(x.is_replaced(dict(POST, externalLink="https://x.com/undefined", text="different"), old, prior))

    def test_replacement_wrong_receipt_or_lost_response_fails_closed(self):
        old_url = "https://x.com/kel_/status/123"
        h = {CANONICAL: {"channel": x.digest(CHANNEL), "copy": "old-copy", "status": "sent", "url": old_url}}
        with self.assertRaisesRegex(ValueError, "exact previous"):
            x.reconcile(Mock(), "org", CHANNEL, CANONICAL, COPY, h, Mock(), Mock(),
                        replace="https://x.com/kel_/status/999", upload=Mock())
        lost = Mock(side_effect=[page([POST]), TimeoutError("lost response")])
        with self.assertRaises(TimeoutError):
            x.reconcile(lost, "org", CHANNEL, CANONICAL, COPY, h, Mock(), Mock(),
                        replace=old_url, upload=Mock(return_value="image"))
        self.assertEqual(h[CANONICAL]["status"], "pending")
        stale = Mock(return_value=page([POST]))
        with self.assertRaisesRegex(ValueError, "unresolved"):
            x.reconcile(stale, "org", CHANNEL, CANONICAL, COPY, h, Mock(), Mock(),
                        replace=old_url, upload=Mock(side_effect=AssertionError("must not upload")))
        self.assertEqual(stale.call_count, 1)

    def test_wrong_link_and_multiple_matches(self):
        for rows in ([dict(POST, externalLink="https://x.com/other/status/1")], [POST, POST]):
            with self.assertRaises(ValueError):
                run(Mock(return_value=page(rows)), {}, Mock())

    def test_changed_copy_cannot_retry_pending(self):
        h = {CANONICAL: {"channel": x.digest(CHANNEL), "copy": x.digest("different"), "status": "pending"}}
        call = Mock(side_effect=AssertionError("do not query"))
        with self.assertRaises(ValueError):
            run(call, h)



class MainTest(unittest.TestCase):
    def test_publish_attaches_and_verifies_cover(self):
        manifest = {"action": "publish", "article": PATH, "source_sha256": x.digest(SOURCE),
                    "text": "How I tested a new memory system."}
        post = dict(POST, assets=[{"id": "image", "mimeType": "image/png"}])
        with tempfile.TemporaryDirectory() as tmp, chdir(tmp):
            article = Path(PATH)
            article.parent.mkdir(parents=True)
            article.write_text(SOURCE)
            x.MANIFEST.parent.mkdir(parents=True)
            x.MANIFEST.write_text(json.dumps(manifest))
            x.HISTORY.write_text("{}")
            with patch.dict(os.environ, {"BUFFER_API_KEY": "test-key"}), \
                    patch.object(x, "current_main"), patch.object(x, "verify_card"), \
                    patch.object(x, "find_channel", return_value=("org", CHANNEL)), \
                    patch.object(x, "persist"), patch.object(x, "upload_cover", return_value="image") as upload, \
                    patch.object(x, "graphql", side_effect=[page([]), {"createPost": {"post": post}}]) as api:
                x.main()
            upload.assert_called_once_with("test-key", "org", article.parent / "img/cover.dev.png")
            self.assertEqual(api.call_args.args[2]["input"]["assets"], [{"image": {"id": "image"}}])

if __name__ == "__main__":
    unittest.main()

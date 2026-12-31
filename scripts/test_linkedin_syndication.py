import unittest
from datetime import datetime, timezone
from unittest.mock import Mock

import linkedin_syndication as li
import x_syndication as x
from test_x_syndication import SOURCE, PATH, CANONICAL, page


def profile(**extra):
    return dict({"id": "linkedin-personal", "service": "linkedin", "type": "profile",
                 "name": "Roman Atachiants", "displayName": "Roman A.",
                 "externalLink": "https://www.linkedin.com/in/atachiants/",
                 "isDisconnected": False, "isLocked": False, "isQueuePaused": False}, **extra)


def call_channels(rows):
    return Mock(side_effect=[{"account": {"organizations": [{"id": "org"}]}}, {"channels": rows}])


class LinkedInTest(unittest.TestCase):
    def test_only_personal_profile(self):
        self.assertEqual(li.find_channel(call_channels([profile(), profile(type="page")])),
                         ("org", "linkedin-personal"))
        for row in (profile(externalLink="https://www.linkedin.com/in/someone-else"),
                    profile(type="page"), profile(isQueuePaused=True)):
            with self.assertRaises(ValueError):
                li.find_channel(call_channels([row]))
        with self.assertRaises(ValueError):
            li.find_channel(call_channels([profile(), profile()]))

    def test_caption_with_paragraphs(self):
        caption = "Been experimenting with S3.\n\n" + "Queries are local. " * 15 + "Here is what I found."
        cfg = {"action": "publish", "article": PATH, "source_sha256": x.digest(SOURCE), "text": caption}
        article, text = x.prepare(cfg, SOURCE, datetime(2026, 12, 31, 12, tzinfo=timezone.utc),
                                  copy_limit=1000)
        self.assertEqual(text, caption + "\n\n" + CANONICAL)
        with self.assertRaises(ValueError):
            x.prepare(cfg, SOURCE, datetime(2026, 12, 31, 12, tzinfo=timezone.utc))

    def test_lossless_png_recompression_only(self):
        from io import BytesIO
        from PIL import Image
        def png(data, level=6):
            img=Image.new("RGBA", (2, 1))
            img.putdata(data)
            buf=BytesIO()
            img.save(buf, format="PNG", compress_level=level)
            return buf.getvalue()
        from dev_syndication import same_png
        a=png([(1, 2, 3, 255), (0, 0, 0, 0)])
        b=png([(1, 2, 3, 255), (255, 1, 7, 0)], 9)
        c=png([(1, 2, 4, 255), (0, 0, 0, 0)])
        self.assertNotEqual(a,b)
        self.assertTrue(same_png(a,b))
        self.assertFalse(same_png(a,c))
        self.assertFalse(same_png(a,b"bad"))

    def test_linkedin_post_permalink(self):
        row = {"status": "sent", "schedulingType": "automatic",
               "externalLink": "https://www.linkedin.com/feed/update/urn:li:share:1234/"}
        self.assertEqual(li.permalink(row), row["externalLink"])
        for bad in ("https://www.linkedin.com/in/atachiants", "https://evil.example/feed/update/urn:li:share:123"):
            with self.assertRaises(ValueError):
                li.permalink(dict(row, externalLink=bad))

    def test_attachment_and_independent_deduplication(self):
        channel = "linkedin-personal"
        text = "Been exploring S3. " + CANONICAL
        sent = {"id": "id", "channelId": channel, "text": text, "status": "sent", "schedulingType": "automatic",
                "externalLink": "https://www.linkedin.com/feed/update/urn:li:share:1234/",
                "assets": [{"id": "media", "mimeType": "image/png"}]}
        history = {}
        def call(query, variables=None):
            if "posts(" in query:
                return page([])
            self.assertEqual(variables["input"]["assets"], [{"image": {"id": "media"}}])
            self.assertEqual(history[CANONICAL]["status"], "pending")
            return {"createPost": {"post": sent}}
        args = ("org", channel, CANONICAL, text, history, Mock(), Mock())
        result = x.reconcile(call, *args, upload=lambda: "media", send_image=True,
                             post_permalink=li.permalink)
        self.assertEqual(result, sent["externalLink"])
        self.assertEqual(history[CANONICAL]["status"], "sent")
        self.assertEqual(x.reconcile(Mock(side_effect=AssertionError("duplicate")), *args,
                         upload=Mock(side_effect=AssertionError("duplicate")),
                         send_image=True, post_permalink=li.permalink), result)


if __name__ == "__main__":
    unittest.main()

"""Build a small site to test reading-list membership and publication guards."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
from html.parser import HTMLParser

ROOT = Path(__file__).resolve().parents[1]


class ReadingList(HTMLParser):
    def __init__(self, page):
        super().__init__()
        self.links = []
        self.in_nav = False
        self.feed(page.read_text(encoding="utf-8"))

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "nav" and attrs.get("class") == "post-series":
            self.in_nav = True
        elif self.in_nav and tag == "a":
            self.links.append(attrs["href"])

    def handle_endtag(self, tag):
        if tag == "nav":
            self.in_nav = False


def main():
    # The first link is deliberately misleading in a, and an unmapped
    # post mentions the same repository; neither can affect membership.
    fixtures = {
        "a": ("2020-02-02", "table", "", "https://github.com/kelindar/bitmap"),
        "b": ("2020-03-03", "table", "", ""),
        "c": ("2020-01-01", "table", "", ""),
        "other": ("2020-02-02", "storage", "", "https://github.com/kelindar/table"),
        "unknown": ("2020-02-02", "", "", "https://github.com/kelindar/table"),
        "draft": ("2020-02-02", "table", "draft: true\n", ""),
        "future": ("2099-01-01", "table", "", ""),
        "expired": ("2020-02-02", "table", "expiryDate: 2020-03-01\n", ""),
    }
    with tempfile.TemporaryDirectory() as temp:
        site = Path(temp) / "site"
        site.mkdir()
        shutil.copy2(ROOT / "config.yaml", site)
        for folder in ("layouts", "assets"):
            shutil.copytree(ROOT / folder, site / folder)
        (site / "data").mkdir()
        mapping = []
        for slug, (date, library, extra, body) in fixtures.items():
            path = Path("posts") / slug / "index.md"
            dest = site / "content" / path
            dest.parent.mkdir(parents=True)
            dest.write_text(
                f"---\ntitle: {slug}\ndate: {date}\n{extra}---\n\n{body}\n",
                encoding="utf-8",
            )
            if library:
                mapping.append(f"{path.as_posix()}: {library}\n")
        (site / "data/article_libraries.yaml").write_text("".join(mapping), encoding="utf-8")

        for mode, flags in (
            ("normal", []),
            ("preview", ["--buildDrafts", "--buildFuture", "--buildExpired"]),
        ):
            output = Path(temp) / mode
            subprocess.run([
                os.environ.get("HUGO", "hugo"), "--source", str(site),
                "--themesDir", str(ROOT / "themes"),
                "--destination", str(output), *flags,
            ], check=True)

            def links(slug):
                return ReadingList(output / "posts" / slug / "index.html").links

            assert links("a") == ["/posts/c/", "/posts/b/"]
            assert links("b") == ["/posts/c/", "/posts/a/"]
            assert links("c") == ["/posts/a/", "/posts/b/"]
            assert links("unknown") == links("other") == []
            for slug in ("draft", "future", "expired"):
                if mode == "preview":
                    assert links(slug) == []
                else:
                    assert not (output / "posts" / slug / "index.html").exists()

    print("Library reading lists: chronological, explicit, published-only in normal and preview builds.")


if __name__ == "__main__":
    main()

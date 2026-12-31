# DEV syndication

This workflow only syndicates a single selected, already-published educational article.
It never scans the archive or automatically publishes a new blog post.

1. Sign in to DEV and create a dedicated API key in [Extensions](https://dev.to/settings/extensions).
   Store it in this repository's [Actions secrets](https://github.com/kelindar/blog/settings/secrets/actions)
   as `DEVTO_API_KEY`. Never put the key in the manifest, source, or logs.
2. Select a human-reviewed article appropriate for [DEV's AI-assisted article guidelines](https://dev.to/guidelines-for-ai-assisted-articles-on-dev).
   Do not use DEV for product promotion or bulk backlink campaigns.
3. Create or update `syndication/dev.json` on main:

```json
{
  "action": "draft",
  "article": "content/posts/2026/12/s3-backed-tables/index.md",
  "username": "REPLACE_WITH_YOUR_DEV_USERNAME",
  "tags": ["go", "database", "architecture"]
}
```

For a draft, the workflow checks that the selected article is live, renders its
linked local SVG images to sibling `*.dev.png` files at 2x resolution using Inkscape, and commits
only changed DEV PNGs. Ordinary PNG files are never overwritten. It leaves the original Markdown and SVGs untouched. The
rendering job has no DEV key. The syndication job waits until the deployed PNGs
match those exact bytes, then substitutes PNG URLs only in DEV image Markdown.
It checks the authenticated account and existing articles before saving a draft.
Choose one to three topic tags. The workflow adds DEV’s required `abotwrotethis`
tag and structured `some_ai` disclosure, without adding a footer. The blog’s
URL remains canonical.
The API uses [Forem's current request and authenticated-list formats](https://github.com/forem/forem/blob/5a4a0396db7736b76b88175615eb209d2ea6f9cd/spec/requests/api/v1/docs/articles_spec.rb#L43-L79): tags as an array, and the optional structured disclosure `some_ai`.
It prints the DEV article ID, URL, and preview SHA in the job log.

Open the draft in the DEV dashboard and check the entire rendered article, including
PNG diagrams, links, code, tables, tags, canonical URL and disclosure. Only after
the preview and article have been approved, change `action` to `publish` and include
`preview_id` (the DEV article ID as an integer) and `preview_sha` from the draft run.
Publishing requires the matching draft, source payload and approved preview hash, including the original SVG and generated PNG bytes. It does not render or commit images during publication.
The workflow refuses to alter or unpublish a published DEV article.

Set `action` to `none` to disable the manifest. A missing manifest is a no-op.
The workflow runs only when the manifest changes on main, or when manually dispatched
on main. A retry first checks for the canonical URL again; inspect the dashboard if a
write cannot be verified.

Local checks (no DEV key required; rendering needs Inkscape installed):

```sh
python -m pip install PyYAML==6.0.3
python -m unittest discover -s scripts -p test_dev_syndication.py
python scripts/dev_syndication.py --render-diagrams
python scripts/dev_syndication.py --dry-run
```

## X syndication via Buffer

The separate X workflow shares one selected, reviewed, live article to
[@kel_](https://x.com/kel_). It never scans RSS, sends messages, replies, or
backfills older posts. Blog and DEV publication do not depend on it.

1. Connect the X account in [Buffer](https://publish.buffer.com/settings/channels).
   Generate a dedicated [API key](https://publish.buffer.com/settings/api) with
   account/channel/post reads and post creation, and set `BUFFER_API_KEY` in
   the repository's [Actions secrets](https://github.com/kelindar/blog/settings/secrets/actions).
   Choose a one-year expiry and renew the secret before expiration.
2. Use `{"action":"check"}` in `syndication/x.json` for read-only connection
   verification. No post is created. Confirm the selected channel before the
   first pilot.
3. Once a newly approved article is live, set the manifest to:

```json
{
  "action": "publish",
  "article": "content/posts/2027/01/example/index.md",
  "source_sha256": "SHA256_OF_THE_PUBLISHED_ARTICLE_FILE",
  "text": "A short technical takeaway taken from the article."
}
```

Before publishing the blog post, render its approved SVG cover using the
same `render_diagram` helper as DEV syndication (or reuse its existing
`*.dev.png` raster). Set `cover.image` to the bundle-relative PNG and
`cover.relative: true`. Keep the inline SVGs. The X workflow checks the
exact source, date, canonical, live title, Twitter/Open Graph cover URLs,
and deployed PNG bytes before sending. It appends the canonical URL, not another social platform's link.
Write at most 255 ASCII characters of commentary without mentions or extra
links (X counts the appended link as 23 characters). Verify the first actual
X permalink and preview. X builds its link preview by crawling the blog.

The workflow records a pending receipt in `syndication/x-history.json` on main
**before** creating a Buffer post. Buffer's create response is not proof that
the post is live; the workflow waits for sent status and the X permalink.
If a response is lost, rerun the same manifest to reconcile existing posts,
not to create another. An unresolved receipt stops the workflow; inspect
Buffer and X before making any manual correction. Never clear history just to
retry a post, and do not republish the same canonical with different copy.
Only the hashed channel/receipt, copy hash, canonical and public X link are
recorded; no API key or internal account identifiers are committed.

Set `{"action":"none"}` to disable. The workflow runs on main when the X
manifest changes, or manually on main. The test job uses no Buffer secret.
Local checks: `python -m unittest discover -s scripts -p 'test_*syndication.py'`.

## LinkedIn syndication via Buffer

This is an independent workflow for Roman Atachiants' personal LinkedIn
profile, with a separate manifest and duplicate guard from X. It uses the
same `BUFFER_API_KEY` (including `assets:write` for uploading the existing
PNG), live card verification, and durable publication receipts.

Use `{"action":"check"}` in `syndication/linkedin.json` to verify the
connected personal profile without creating a post. For a selected,
reviewed, live article, the `publish` manifest has the same fields as X.
The LinkedIn caption can be up to 1,000 ASCII characters with paragraph
breaks. The approved article's verified raster cover is attached as an
image, and the canonical URL is appended. No historical or bulk posting.
Confirm the article, caption, and cover before enabling the first post.
Check the LinkedIn receipt and reset the manifest to `none` after success.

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

run:
  ./ensure-build-server.sh
  HUGO_ROM_CACHE_KEY=$(date +%s) hugo server -w --buildDrafts --buildFuture --minify --noHTTPCache

build:
  #!/usr/bin/env bash
  set -euo pipefail
  ./ensure-build-server.sh
  trap 'if [ -f /tmp/kmcd-render.pid ]; then kill "$(cat /tmp/kmcd-render.pid)" 2>/dev/null || true; rm -f /tmp/kmcd-render.pid; fi' EXIT
  HUGO_ROM_CACHE_KEY=$(date +%s) hugo --gc --minify --cleanDestinationDir --baseURL "https://kmcd.dev/" --destination=live
  go run ./cmd/devto-publish -all -asset-dir=live/devto
  pagefind --site live

build-future:
  #!/usr/bin/env bash
  set -euo pipefail
  ./ensure-build-server.sh
  trap 'if [ -f /tmp/kmcd-render.pid ]; then kill "$(cat /tmp/kmcd-render.pid)" 2>/dev/null || true; rm -f /tmp/kmcd-render.pid; fi' EXIT
  HUGO_ROM_CACHE_KEY=$(date +%s) hugo --gc --minify --cleanDestinationDir --baseURL "https://shhh.kmcd.dev/" --buildFuture --buildDrafts --destination=future
  go run ./cmd/devto-publish -all -include-future -asset-dir=future/devto -base-url=https://shhh.kmcd.dev
  pagefind --site future

# Usage: just new-post "My Post Title" [date]
# Examples:
#   just new-post "How DNS Works"            # schedules 1 week from today at 10:00 UTC
#   just new-post my-slug                    # title-cases slug, schedules 1 week from today
#   just new-post "How DNS Works" 2026-12-22 # schedules on 2026-12-22T10:00:00Z
#   just new-post "How DNS Works" today      # schedules for today at 10:00 UTC
new-post title_or_slug date="":
  #!/usr/bin/env python3
  import datetime, os, re, subprocess, sys

  raw_input = {{quote(title_or_slug)}}.strip()
  raw_date = {{quote(date)}}.strip()

  if not raw_input:
      sys.exit("Usage: just new-post <title-or-slug> [YYYY-MM-DD|today]")

  # Derive slug and detect whether caller passed an explicit title vs a slug
  slug = re.sub(r"[^a-z0-9]+", "-", raw_input.lower()).strip("-")
  if not slug:
      sys.exit(f"Could not derive a valid slug from: {raw_input!r}")
  has_explicit_title = raw_input != slug

  # Resolve publish date (defaults to 1 week from today at 10:00:00Z)
  now = datetime.datetime.now(datetime.timezone.utc)
  if not raw_date:
      publish_date = f"{(now + datetime.timedelta(days=7)).date().isoformat()}T10:00:00Z"
  elif raw_date.lower() in ("today", "now"):
      publish_date = f"{now.date().isoformat()}T10:00:00Z"
  elif re.fullmatch(r"\d{4}-\d{2}-\d{2}", raw_date):
      publish_date = f"{raw_date}T10:00:00Z"
  else:
      publish_date = raw_date

  year = publish_date[:4]
  rel_content_path = f"posts/{year}/{slug}/index.md"
  post_dir = f"content/posts/{year}/{slug}"
  index_path = f"{post_dir}/index.md"

  if os.path.exists(index_path):
      sys.exit(f"Post already exists: {index_path}")

  subprocess.run(
      ["hugo", "new", "content", "--kind", "posts", "--clock", publish_date, rel_content_path],
      check=True,
  )

  # Preserve exact capitalization/punctuation when caller passed a title
  if has_explicit_title:
      with open(index_path, encoding="utf-8") as f:
          text = f.read()
      escaped_title = raw_input.replace("\\", "\\\\").replace('"', '\\"')
      text = re.sub(r'^title:.*$', f'title: "{escaped_title}"', text, count=1, flags=re.M)
      with open(index_path, "w", encoding="utf-8") as f:
          f.write(text)

  subprocess.run(["just", "cover", post_dir], check=True)

  dow = datetime.date.fromisoformat(publish_date[:10]).strftime("%a")
  print(f"\nCreated:   {index_path}")
  print(f"Cover:     {post_dir}/cover.svg")
  print(f"Scheduled: {publish_date} ({dow})")
  print(f"Preview:   /posts/{slug}/")

# Usage: just new-game "My Game"
new-game title_or_slug:
  #!/usr/bin/env python3
  import os, re, subprocess, sys

  raw_input = {{quote(title_or_slug)}}.strip()
  if not raw_input:
      sys.exit("Usage: just new-game <title-or-slug>")

  slug = re.sub(r"[^a-z0-9]+", "-", raw_input.lower()).strip("-")
  if not slug:
      sys.exit(f"Could not derive a valid slug from: {raw_input!r}")
  has_explicit_title = raw_input != slug

  rel_content_path = f"games/{slug}/index.md"
  index_path = f"content/{rel_content_path}"

  if os.path.exists(index_path):
      sys.exit(f"Game already exists: {index_path}")

  subprocess.run(
      ["hugo", "new", "content", "--kind", "games", rel_content_path],
      check=True,
  )

  if has_explicit_title:
      with open(index_path, encoding="utf-8") as f:
          text = f.read()
      escaped_title = raw_input.replace("\\", "\\\\").replace('"', '\\"')
      text = re.sub(r'^title:.*$', f'title: "{escaped_title}"', text, count=1, flags=re.M)
      text = re.sub(r'^  gameName:.*$', f'  gameName: "{escaped_title}"', text, count=1, flags=re.M)
      with open(index_path, "w", encoding="utf-8") as f:
          f.write(text)

  print(f"\nCreated:    {index_path}")
  print(f"Cartridge:  assets/images/cartridges/{slug}.png")
  print(f"Screenshot: assets/images/screenshots/{slug}.png")
  print(f"Play page:  /games/{slug}/")
  print(f"Projects:   /projects/#{slug}")

# Usage: just cover content/posts/2025/my-post
cover path:
  go run ./cmd/cover-art-generator \
    -o {{path}} \
    --style=auto \
    --network \
    --seed=$(awk 'BEGIN{srand(); print int(rand()*999999)}') -m $(awk 'BEGIN{srand(); print int(rand()*5)}')

cover-debug path:
  go run ./cmd/cover-art-generator \
    -o {{path}} \
    --style=auto \
    --network \
    --seed=$(awk 'BEGIN{srand(); print int(rand()*999999)}') -m $(awk 'BEGIN{srand(); print int(rand()*5)}')

# Converts and scales a .mov file to an animated .webp file
# Usage: just mov-to-webp video.mov animated.webp
mov-to-webp input output width="500" fps="15" quality="100":
    ffmpeg -i {{input}} -vcodec libwebp -filter:v "fps={{fps}},scale={{width}}:-1" -lossless 0 -compression_level 4 -q:v {{quality}} -loop 0 {{output}}

# Prepare a post for dev.to (renders SVG/chart PNGs into live/devto/<slug>/ and previews metadata)
# Usage: just devto-prep content/posts/2026/omnibuf
devto-prep path:
    go run ./cmd/devto-publish {{path}}

# Create or update a draft on dev.to (loads DEVTO_API_KEY from .env; assets deployed via `just build`)
# Usage: just devto-draft content/posts/2026/omnibuf
devto-draft path:
    go run ./cmd/devto-publish -push -skip-render {{path}}

# Publish a post live on dev.to (loads DEVTO_API_KEY from .env; assets deployed via `just build`)
# Usage: just devto-publish content/posts/2026/omnibuf
devto-publish path:
    go run ./cmd/devto-publish -push -live -skip-render {{path}}

# website

Static marketing site for OpenIGA, built with Vite, React, and TypeScript.

> [!NOTE]
> The design of this website was developed in several iterations with LLMs. The code is generated completely by LLMs, because it has no real impact on users.

## Edit content

All visible text lives in `content/` as Markdown files with YAML frontmatter:

- `site.md`: page metadata, navigation, GitHub link, button labels, footer.
- `hero.md`, `core.md`, `wasm.md`, `egress.md`, `workflow.md`, `drift.md`, `next.md`: section heading and scene labels in frontmatter, body paragraphs in Markdown.
- `setup-prompt.md`: raw prompt text copied to the clipboard as written.

The build also writes `dist/llms.txt`: the text of the whole page as Markdown for LLMs, made from the same files.

For search engines, the build writes `dist/robots.txt`, `dist/sitemap.xml` and structured data from `site.md`. The preview image for shared links is `public/og-image.png` (1200×630). It is a static file, so replace it if the headline changes.

A missing or invalid required key fails the build with the file name and key path.

## Commands

Run from `website/` (or use `task website:<name>` from the repository root):

- `bun run dev`: start the dev server with hot reload on content changes.
- `bun run typecheck`: typecheck `src/` and `build/`.
- `bun run lint`: run the linter on `src/` and `build/`.
- `bun run pretty`: format `src/` and `build/`.
- `bun run test`: run the unit tests.
- `bun run build`: build and prerender the static site into `dist/`.
- `bun run preview`: serve `dist/` locally.

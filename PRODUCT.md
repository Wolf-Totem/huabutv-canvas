# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Primary users are AI visual creators, short-drama / video directors, and digital designers working on desktop browsers (primarily Windows and macOS) to turn text ideas, storyboards, and reference assets into finished images, videos, infinite-canvas workflows, and episodic short dramas. Secondary users include platform administrators managing model channels, billing, storage, and team workspaces, as well as power users connecting external AI agents via remote MCP.

## Product Purpose

画布 APP（HuabuTV Canvas）is an all-in-one AI visual creation and film/short-drama production workbench. It brings multi-modal chat creation, standalone image and video generation studios, node-based infinite canvas orchestration (including 3D camera previs), episodic short-drama production, shared asset/character libraries, and external AI agent MCP connectivity into one cohesive product. Success means a creator can move seamlessly from a single prompt or reference frame to finished image/video batches, canvas graphs, or episode cuts without switching tools or losing context.

## Positioning

Unlike single-purpose image/video generators or disconnected node tools, 画布 APP unifies gallery-first instant generation, stateful multi-node canvas collaboration with 3D world-engine camera previs, full episodic short-drama continuity (cast/looks/voices/timeline), multi-provider declarative model routing, and native remote MCP integration (OAuth 2.1 + per-token credit/rate guardrails) in a self-hostable open-source platform.

## Operating Context

- Creators spend long sessions generating, comparing, curating, and iterating on high-resolution images and videos in desktop workspaces (frequently 1440px+ monitors on Windows/macOS, with responsive fallback on smaller screens).
- Workflows combine prompt drafting, multi-reference asset attachment (`@` mentions, first/last frame binding, character sheets), async batch polling across multiple upstream AI channels, and credit pre-quoting before submission.
- E-commerce visual workflows (product hero shots, selling-point packs) are scoped to the dedicated `/ecommerce` agent workspace and must not hijack the general-purpose `/toolbox/image` and `/toolbox/video` creation studios.

## Capabilities and Constraints

- Confirmed modules: Unified Creation Home (`/`), Image Studio (`/toolbox/image`), Video Studio (`/toolbox/video`), Infinite Canvas & 3D World Engine (`/canvas`), Short-Drama Studio (`/projects`), Asset & Character Library (`/assets`), E-commerce Agent (`/ecommerce`), Skills & Plugin Centers (`/skills`, `/plugins`), Task History (`/tasks`), Team Spaces (`/teams`), Settings (`/settings`), Third-Party Remote MCP Portal (`/mcp` backed by `/mcp-service`), and Admin Console (`/admin`).
- Technical constraints: React 19 + TypeScript + Vite + Tailwind CSS v4 + shadcn/ui (Radix) frontend (`web/`), Go 1.25 + Gin + GORM backend (`backend/`), standalone `huabu-mcp` service (`backend/cmd/huabu-mcp`). Must pass `scripts/check-arch-guards.mjs`, Prettier, TypeScript `tsc --noEmit`, ESLint, and Bun tests.
- Public repository & security constraints: `Wolf-Totem/huabutv-canvas` is an open-source public repository. Secrets, `.env`, API keys, and production credentials must never be committed. `README.md` presents the project directly by its capabilities, structure, usage, and screenshots without legacy secondary-development framing.
- Production safety: Live demo runs on `https://app.huabutv.com` (`47.104.244.95:/opt/huabutv-canvas`), keeping existing channel/model/email/R2/MCP data intact and keeping at most the newest 5 server release backups after deployment.

## Brand Commitments

- Brand name: **画布 APP**（`huabutv-canvas` / `app.huabutv.com`）.
- Language: Simplified Chinese (`zh-CN`) first, plain creator-focused terminology (`创作`、`图片生成`、`视频生成`、`自由画布`、`短剧制作`、`资产`、`第三方智能体 MCP`), avoiding opaque internal jargon or misplaced e-commerce wording in general creative studios.
- Binding reference benchmark: `https://jimeng.jianying.com/`（即梦 AI）for gallery-first creator ergonomics, calm matte focus, clear typography, and unified studio workflow across Home, Sidebar, Image/Video Studios, and Assets.

## Evidence on Hand

- Live production demo: `https://app.huabutv.com`
- Public repository: `https://github.com/Wolf-Totem/huabutv-canvas`
- Real live screenshots in `assets/readme/` (`home-dark.jpg`, `discover-gallery.jpg`, `home-light.jpg`, `auth-login.jpg`) — to be refreshed after UI overhaul.
- Baseline Impeccable audit archived at `.impeccable/critique/2026-12-12T16-23-44Z__web-src.md`.

## Product Principles

1. **Artwork leads, interface recedes:** Keep creator media front and center; avoid decorative noise, fake glow clutter, or redundant chrome competing with generated images and videos.
2. **One muscle memory everywhere:** Home creation, Image Studio, and Video Studio share one consistent composer model, parameter language, and interaction pattern so creators learn once.
3. **Transparent async & spend safety:** Always preview estimated credits, preserve in-flight batches across reloads, explain disabled states inline, and protect destructive actions (like revoking MCP tokens) with clear confirmation.
4. **Domain clarity by workspace:** General creative studios speak film, photography, and design language; specialized e-commerce production lives cleanly in the E-commerce Agent workspace.

## Accessibility & Inclusion

- Target WCAG AA contrast (`>= 4.5:1` for body/placeholder/control text, `>= 3:1` for large text) across both dark and light themes.
- Enforce readable functional typography (`>= 12px` body/meta, never sub-11px functional labels) with crisp cross-OS CJK rendering on both Windows and macOS.
- Maintain valid semantic HTML (no nested interactive buttons, proper heading hierarchy `h1 -> h2 -> h3`, keyboard-focusable controls, pauseable auto-carousels, and accessible touch targets).

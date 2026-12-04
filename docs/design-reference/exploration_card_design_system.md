---
name: "探索卡 / Exploration Card"
description: "Calm, editorial, light-mode design system for Zhihu's daily interactive knowledge card product, built around tactile playing-card craft and clear epistemic grading."
---

## Overview

**探索卡 / Exploration Card** is a Zhihu-based daily interactive knowledge card product. Its visual language is **Calm Editorial & Tactile Paper**: generous whitespace, crisp typographic hierarchy, and a physical playing-card metaphor that feels like a finely printed pocket card rather than a gamified app or social feed.

- **Brand Personality:** Calm, trustworthy, intellectually curious, unhurried.
- **Target Experience:** One single curated knowledge card per day, drawn through a deliberate 3D card ritual, expanding smoothly into a focused editorial reading view.
- **Strict Scope:** Light mode only. No casino metaphors, no neon, no glossy plastic, no infinite feed, no social-feed clutter.

## Colors

The palette is anchored in Zhihu's signature blue (`#0084FF`) for primary actions, links, active states, focus rings, and selected controls, set against a cool paper-gray canvas (`#F7F8FA`) and crisp white card surfaces (`#FFFFFF`).

- **Brand Accent (`zhihu-blue`):** `#0084FF` — used for primary CTAs, active navigation indicators, links, focus rings, and selected controls.
- **Canvas & Surfaces:** `#F7F8FA` page background (`surface`), `#FFFFFF` card face (`surface-card`), `#E8EBF0` 1px structural hairlines (`outline`).
- **Typography Ink:** `#1A1A1A` primary ink (`on-surface`), `#646464` secondary ink (`on-surface-variant`).
- **Epistemic Grade Colors:** Used **only** inside grade badges (always paired with their distinct geometric icon + text label, never as a page theme or decorative card tint):
  - `grade-verified` (`#1F7A5A`) — 实证 (solid square icon)
  - `grade-consensus` (`#2F6BFF`) — 共识 (solid square icon)
  - `grade-contested` (`#C77A00`) — 争议 (hollow square icon)
  - `grade-speculative` (`#7A5AF8`) — 推测 (dashed square icon)
  - `grade-legend` (`#8A8F99`) — 传说 (wave icon)
  - `grade-fiction` (`#D94F8A`) — 虚构 (diagonal stripe icon)

```yaml
colors:
  zhihu-blue: "#0084FF"
  zhihu-blue-tint: "#ECF4FF"
  primary: "#0075E4"
  primary-text: "#006CD1"
  on-primary: "#FFFFFF"
  surface: "#F7F8FA"
  on-surface: "#1A1A1A"
  surface-card: "#FFFFFF"
  on-surface-card: "#1A1A1A"
  on-surface-variant: "#646464"
  outline: "#E8EBF0"
  outline-strong: "#D5DAE2"
  grade-verified: "#1F7A5A"
  grade-consensus: "#2F6BFF"
  grade-contested: "#C77A00"
  grade-speculative: "#7A5AF8"
  grade-legend: "#8A8F99"
  grade-fiction: "#D94F8A"
```

## Typography

Chinese-first editorial hierarchy using **Noto Sans SC** (Google Fonts equivalent to **PingFang SC**), prioritizing clean legibility across both 375px mobile H5 and 1440px responsive web.

- **Headline:** `20px / 24px` (`headline-md`) for card titles and section headers; `24px / 32px` (`headline-lg`) for page-level editorial titles.
- **Body:** `15px / 22px` (`body-md`) for primary reading copy and card summaries; `14px / 20px` (`body-sm`) for supporting descriptions.
- **Caption & Labels:** `12px / 16px` (`caption`) for metadata, timestamps, epistemic grade labels, and navigation labels.
- **Numbers:** Apply `tabular-nums` to dates, reading durations, and trajectory counts.

```yaml
typography:
  headline-lg:
    fontFamily: "Noto Sans SC"
    fontSize: 24px
    fontWeight: 600
    lineHeight: 32px
    letterSpacing: -0.2px
  headline-md:
    fontFamily: "Noto Sans SC"
    fontSize: 20px
    fontWeight: 600
    lineHeight: 24px
    letterSpacing: -0.1px
  title-sm:
    fontFamily: "Noto Sans SC"
    fontSize: 16px
    fontWeight: 600
    lineHeight: 22px
  body-md:
    fontFamily: "Noto Sans SC"
    fontSize: 15px
    fontWeight: 400
    lineHeight: 22px
  body-sm:
    fontFamily: "Noto Sans SC"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 20px
  label-md:
    fontFamily: "Noto Sans SC"
    fontSize: 14px
    fontWeight: 500
    lineHeight: 20px
  caption:
    fontFamily: "Noto Sans SC"
    fontSize: 12px
    fontWeight: 500
    lineHeight: 16px
```

## Layout & Spacing

Mobile-first architecture designed at `375x812` for Mobile H5 and `1440x1024` for responsive Web (true desktop layout with left rail / top bar and centered reading/stage canvas, never stretched mobile).

- **Spacing Scale:** Strictly `4 / 8 / 12 / 16 / 24 / 32` px.
- **Touch Targets:** Every interactive button, tab, link, and card control is at least `44x44px`.
- **Navigation Shell:** Four isomorphic destinations across Mobile bottom tab bar and Web navigation: `今日` (active by default), `卡片库`, `我的轨迹`, `我的`.

```yaml
spacing:
  space-4: 4px
  space-8: 8px
  space-12: 12px
  space-16: 16px
  space-24: 24px
  space-32: 32px
```

## Elevation & Depth

Tactile playing-card craft replaces generic app shadows:

- **Physical Card Craft:** The Exploration Card uses a fine `1px` border (`#E8EBF0`), a subtle SVG paper-grain texture overlay (`opacity: 0.03`), a soft inner highlight along the top/left edge (`inset 0 1px 0 rgba(255,255,255,0.9)`), a delicate inner paper shadow, and a realistic multi-layered ambient drop shadow (`0 12px 32px -8px rgba(26,26,26,0.08), 0 2px 6px rgba(26,26,26,0.04)`).
- **3D Card Thickness:** During the daily draw ritual, the rotating poker card renders believable physical edge thickness (1.5px–2px layered card edge) with matte paper back-patterning in subtle `#0084FF` hairline geometry.
- **Prohibited Effects:** No glossy plastic highlights, no neon glows, no casino chips, no heavy cartoon drop shadows, no backdrop-blur glassmorphism.

## Shapes

Rounded corners follow the `12 / 16 / 24` px scale, tuned to feel like a real die-cut playing card rather than a generic SaaS box:

- `md` (`12px`): Buttons, grade badges, inner inset frames, navigation pills.
- `lg` (`16px`): Standard Exploration Card corners (real poker-card proportion).
- `xl` (`24px`): Auth modal sheet, expanded reading container, featured stage frames.
- `full` (`9999px`): Pill toggles and avatar frames.

```yaml
rounded:
  md: 12px
  lg: 16px
  xl: 24px
  full: 9999px
```

## Motion & Micro-interaction

Motion is calm, deliberate, and physically grounded—never flashy or gamified.

- **Daily Draw 3D Flip:** `650ms` cubic-bezier(`0.22, 1, 0.36, 1`) Y-axis rotation with subtle Z-lift, settling cleanly as the single Today card.
- **Four-Direction Card Expansion:** `420ms` cubic-bezier(`0.2, 0, 0, 1`) expansion from card center toward all four edges until filling the viewport, transitioning seamlessly into the scrollable topic content page.
- **Accessibility & Controls:** Every animated sequence includes a visible `跳过动画 / Skip` button (`>= 44x44px`) and a working `减弱动态效果 / Reduced Motion` state that respects `prefers-reduced-motion` and replaces 3D/spatial transforms with instant or `150ms` opacity crossfades.

```yaml
motion:
  state-change:
    duration: 150ms
    delay: 0ms
    timingFunction: ease-out
  card-flip:
    duration: 650ms
    delay: 0ms
    timingFunction: cubic-bezier(0.22, 1, 0.36, 1)
  card-expand:
    duration: 420ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0, 0, 1)
```

## Voice & Content Strategy

- **Tone:** Editorial, measured, intellectually respectful—like a well-edited science & humanities journal.
- **Bilingual Demo Labels:** Primary Chinese copy with crisp English subtitles where specified (`使用知乎账号登录 / Continue with Zhihu`, `先看看今日卡 / Preview as guest`, `跳过动画 / Skip`).
- **Epistemic Clarity:** Grade badges always display **icon + text** (`实证`, `共识`, `争议`, `推测`, `传说`, `虚构`). Color is never used alone.
- **Single-Card Discipline:** Exactly one daily card on `今日`. No "next card" button, no pull-to-refresh, no infinite feed, no comments or creator tools.

## Components

Component implementations live as individual HTML sticker sheet files in
`components/`. Each file contains the canonical, styled HTML components with
`<!-- COMPONENT: name -->` comment markers. Read each file before use.

- **Badge** → `@components/badge.html` — `badge-numeric`, `badge-dot`
- **Button** → `@components/button.html` — `button-primary`, `button-icon`, `button-with-icon`
- **Card** → `@components/card.html` — `card-elevated`, `card-action`, `card-interactive`, `card-interactive-2`
- **Tabs** → `@components/tabs.html` — `tabs-horizontal`, `tabs-with-icon`

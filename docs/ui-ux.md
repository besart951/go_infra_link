# InfraLink UI and UX

The visual baseline is the previous InfraLink application in CLinks at commit `a3d83367`, particularly `app/web/infralink/DESIGN.md`, its staff shell and its project, structure and Excel workspaces. The standalone app carries that layout and navigation through the features available in its own API.

## Visual hierarchy

- Use a neutral zinc palette with the original InfraLink action accent `oklch(0.43 0.16 8)` and its lighter text token in dark mode. Define theme tokens for the page, recessed surfaces, content surfaces, fields, overlays, text, borders, focus and status. Use thin dividers, small shadows on raised layers and a scrim behind modal dialogs and sheets.
- Use Geist for text and Geist Mono with tabular numerals for equipment IDs, addresses and technical values. Use weights 400, 500 and 600, one page title and a consistent heading scale.
- Use a 4 px spacing grid. Start with 36 px desktop controls and a left-aligned content width around 1200 px. Give wide engineering tables responsive space and keep overflow within the table region.
- Use one visible primary action per view. Reserve status colours for meaning, pair them with labels, and keep the rest of the interface restrained. Use Lucide with consistent sizing and stroke weight.

## Actions and access

- Keep navigation, inputs, status and the primary action visible. Reveal secondary row and card tools on hover or keyboard focus while reserving their space. Show these tools by default on devices without hover.
- Use semantic controls, readable labels and a 2 px focus ring with a 2 px offset. Give icon-only buttons an accessible name and a tooltip. Aim for at least 4.5:1 contrast for normal text and 3:1 for meaningful control outlines and focus indicators in both themes.
- Keep sort, filter and row actions reachable by keyboard and touch. Keep focus inside a modal while it is open and return it to the opening control on close. Confirm irreversible actions. Offer undo for reversible actions when supported.
- Use short, localised labels such as „Projekt erstellen“ and „Einladen“. Use neutral Swiss Standard German spelling for `de-CH`. Pair inline validation with its field. For an empty state, explain what is missing and provide one relevant next action where available.

## Layout and motion

- Support widths from 360 px. Below 900 px, open the sidebar from a drawer. Keep the organisation and project context visible and open wide tables within their own horizontal scroll regions. Around 760 px, wrap toolbars, give search room and use full-width layouts for detailed mobile forms where needed.
- Provide touch targets of at least 40 × 40 px and use at least 16 px text in mobile inputs. Preserve access to every action when changing the layout.
- Use motion to show state and location changes. Start with 120 ms feedback, 200 ms menus and 320 ms dialogs. Honour reduced-motion preferences with immediate state changes.

## Collaborative editing

- Start live updates automatically when an authorised user opens an editable project after login. Show a clear read-only state when they lack write access. Start with field-device and BACnet grids.
- Keep confirmed cell edits in the current tab’s draft. Submit all reviewed rows with the explicit save action. Show saving, saved, offline and conflict states where actionable. Announce meaningful async feedback without moving keyboard focus. Refresh confirmed server data without a reload.
- Keep the active cell, focus and local drafts stable during incoming updates. Defer visible reordering while editing or while a row menu is open. Offer a conflict resolution path that preserves the user's draft. Refresh after reconnect and verify current access.
- Show an understandable change history and keep demo data clearly labelled and isolated from customer data.

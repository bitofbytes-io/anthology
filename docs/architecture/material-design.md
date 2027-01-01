# Angular Material Reference

This note captures how the Anthology frontend applies [Material Design](https://m3.material.io/) and what to double-check before shipping formatting changes.

## Reference stack

- **Design language:** The UI follows Material Design 3; use the Material guidance above for color, typography, and motion decisions.
- [Angular Material](https://material.angular.io/) provides theming and components such as buttons, form fields, and snack bars.
- `web/src/styles.scss` uses `mat.core()` and `mat.theme()` with orange and violet palettes and DM Sans typography. Both light and dark themes have compact variants.
- At container startup, `Docker/ui/entrypoint.sh` writes `NG_APP_API_URL` to the served copy of `assets/runtime-config.js` when configured. Changing the API URL does not require rebuilding the UI.

## How the theme is applied

1. `npm install` pulls Angular Material and its peer dependencies (see `web/package.json`).
2. `web/src/main.ts` bootstraps the standalone `AppComponent`. Global styles come from `web/src/styles.scss`.
3. Standalone components import the Material controls they use.
   - `ItemsPageComponent` imports `MatButtonModule`, `MatIcon`, and `MatProgressBarModule`.
   - `LoginPageComponent` imports `MatButtonModule` and `MatIconModule`.
   - `ItemFormComponent` composes select, input, and button modules with Angular’s reactive forms.
4. `web/src/styles.scss` imports Material Icons from `@fontsource/material-icons`.

## Formatting checklist

Before merging any theme or layout update:

1. **Validate theme tokens** – Update `web/src/styles.scss` only with ASCII-safe edits, run `npm run lint` to catch SCSS import issues, and confirm palettes/typography still follow Material Design guidance.
2. **Spot-check primary screens** – `npm start`, log in, and skim the items table, form dialog, and login card to ensure Angular Material components pick up the new tokens (surface container, on-surface, etc.).
3. **Run unit tests** – Execute `npm test -- --watch=false` so visual tweaks do not mask regressions in form validation logic.
4. **Build for production** – `npm run build` should emit `web/dist/web/browser` with themed CSS. The nginx-based UI container serves these assets in production.

Following this checklist keeps visual changes grounded in Material Design while ensuring formatting changes ship smoothly.

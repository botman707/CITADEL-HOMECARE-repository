# Frontend structure

The website entry point is `app/main.tsx`; `app/App.tsx` resolves the current page and applies providers. Route-level public-site composition lives in `pages/PublicSite.tsx`. Styles are split between `index.css` (global design tokens) and `App.css` (site components and responsive layout).

As the site grows, keep new code in these existing and planned responsibility-based areas:

- `app/`: startup, route selection, and providers.
- `assets/`: imported static assets.
- `components/`: reusable interface elements such as the shared icon component.
- `features/appointments/`: appointment-request UI and behavior.
- `features/care/`: care-service content and types.
- `pages/`: route-level composition.
- `services/`: typed API clients; do not put fetch logic in presentation components.
- `styles/`: global design tokens; shared layout styles remain in `App.css`.
- `types/`: shared frontend contracts.

Prefer adding a folder when it contains real code rather than creating empty placeholder files. The appointment form is currently a browser-only demo and does not submit personal information to an API.

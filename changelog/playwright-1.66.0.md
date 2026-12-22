audience: developers
level: silent
---
Playwright is upgraded to 1.66.0 (Firefox 162). Its Firefox 159 intermittently crashed the `client-web` browser tests (`MOZ_RELEASE_ASSERT(!ModuleIsLinked(module))`) when vitest probed for late import map support.

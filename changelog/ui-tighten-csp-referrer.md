level: patch
audience: general
---
The UI's `Content-Security-Policy` no longer allows inline scripts or scripts from arbitrary `https:` origins (`script-src` is now `'self' 'unsafe-eval'`), and `Referrer-Policy` is now `strict-origin` instead of `origin`, so no referrer is sent from HTTPS pages to HTTP URLs.

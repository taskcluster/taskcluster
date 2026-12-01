audience: deployers
level: patch
---
Worker-manager now reports API calls that fail without being retried (for example 404s and timeouts) as failures with their actual status code instead of successes with code 200

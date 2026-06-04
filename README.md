# proxypool

Long-living **sticky Smartproxy sessions** as a shared, high-level resource for Go
scrapers. Create one `Pool` from your base proxy URL at startup and inject a
`Lease()` wherever a scrape needs a proxy — so nothing ever rides the raw rotating
endpoint. Rotating exit IPs are what get re-challenged per request by bot walls
like Copart's Incapsula; a sticky session holds one residential IP for its TTL, so
once it clears the wall it stays cleared.

```go
pool := proxypool.New(os.Getenv("PROXY_URL"), "US", 3, 5*time.Minute)

px := pool.Lease()   // smart-exoprox_area-US_life-5_session-<id>@proxy.smartproxy.net:3120
// ...inject px into the browser launch / HTTP transport for this scrape.
```

- `New(base, area, size, ttl)` — pool of `size` sticky sessions, each holding an IP
  for `ttl`. Round-robin; a slot's IP refreshes only when its TTL elapses.
- `Lease()` — a ready-to-inject sticky proxy URL.
- `Sticky(base, area, ttl, id)` — the one-shot form (no pool).

Non-Smartproxy or credential-less URLs pass through unchanged, so it's safe to call
on any proxy string (including empty). Idempotent — re-leasing won't stack
modifiers. Concurrency-safe.

Used by [ferret](https://github.com/vincentrosso/ferret) and the autoarb hammer
watcher.

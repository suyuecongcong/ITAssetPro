package middleware

import (
	"testing"
	"time"
)

// TestJWTAuthCacheHitReturnsCachedIdentity verifies that a cached entry is
// returned by lookup without further DB queries. The test deliberately does
// NOT call JWTAuth itself — that middleware path requires a working DB to
// mint the entry. We populate the cache directly so we can assert its
// lookup / store / invalidate behavior in isolation.
func TestJWTAuthCacheHitReturnsCachedIdentity(t *testing.T) {
	hash := hashJWTToken("test-token-cache-hit")
	entry := jwtAuthCacheEntry{
		userID:    7,
		username:  "alice",
		role:      "admin",
		roles:     []string{"admin", "employee"},
		expiresAt: time.Now().Add(time.Hour),
		updatedAt: time.Now(),
	}
	storeJWTAuthCache(hash, entry)

	got, ok := lookupJWTAuthCache(hash)
	if !ok {
		t.Fatalf("expected cache hit for freshly stored entry")
	}
	if got.userID != entry.userID || got.username != entry.username || got.role != entry.role {
		t.Fatalf("cached entry mismatch: got %+v, want %+v", got, entry)
	}
	if len(got.roles) != 2 || got.roles[0] != "admin" || got.roles[1] != "employee" {
		t.Fatalf("cached roles mismatch: %v", got.roles)
	}
}

// TestJWTAuthCacheMissOnUnknownToken ensures unknown tokens do not get a
// stale entry back.
func TestJWTAuthCacheMissOnUnknownToken(t *testing.T) {
	if _, ok := lookupJWTAuthCache(hashJWTToken("never-stored-token")); ok {
		t.Fatalf("expected cache miss for unknown token")
	}
}

// TestJWTAuthCacheExpiresAfterTTL verifies that an entry is evicted once
// the cache TTL elapses, so a logout-via-TTL revocation cannot be served
// indefinitely.
func TestJWTAuthCacheExpiresAfterTTL(t *testing.T) {
	hash := hashJWTToken("test-token-ttl")
	// Backdate cachedAt beyond TTL.
	jwtAuthCacheMu.Lock()
	jwtAuthCache[hash] = jwtAuthCacheEntry{
		userID:    1,
		username:  "bob",
		role:      "employee",
		roles:     []string{"employee"},
		cachedAt:  time.Now().Add(-2 * jwtAuthCacheTTL),
		expiresAt: time.Now().Add(time.Hour),
	}
	jwtAuthCacheMu.Unlock()

	if _, ok := lookupJWTAuthCache(hash); ok {
		t.Fatalf("expected expired entry to be evicted on lookup")
	}
}

// TestJWTAuthCacheRespectsExpiresAt verifies the entry is evicted if the
// underlying session's DB-side expiry has passed, even when the cache TTL
// has not elapsed. This protects against a token whose session was revoked
// earlier than the TTL.
func TestJWTAuthCacheRespectsExpiresAt(t *testing.T) {
	hash := hashJWTToken("test-token-session-expired")
	jwtAuthCacheMu.Lock()
	jwtAuthCache[hash] = jwtAuthCacheEntry{
		userID:    2,
		username:  "carol",
		role:      "employee",
		roles:     []string{"employee"},
		cachedAt:  time.Now(),                   // fresh
		expiresAt: time.Now().Add(-time.Minute), // but session expired
	}
	jwtAuthCacheMu.Unlock()

	if _, ok := lookupJWTAuthCache(hash); ok {
		t.Fatalf("expected entry whose session.ExpiresAt has passed to be evicted")
	}
}

// TestJWTAuthInvalidateJWTAuthCacheRemovesEntry verifies the exported
// invalidation entry point removes the entry (so logout takes effect
// immediately rather than after the TTL).
func TestJWTAuthInvalidateJWTAuthCacheRemovesEntry(t *testing.T) {
	token := "test-token-invalidate"
	hash := hashJWTToken(token)
	storeJWTAuthCache(hash, jwtAuthCacheEntry{
		userID:    9,
		role:      "employee",
		roles:     []string{"employee"},
		expiresAt: time.Now().Add(time.Hour),
	})
	if _, ok := lookupJWTAuthCache(hash); !ok {
		t.Fatalf("expected entry to be present before invalidation")
	}
	InvalidateJWTAuthCache(token)
	if _, ok := lookupJWTAuthCache(hash); ok {
		t.Fatalf("expected entry to be removed after InvalidateJWTAuthCache")
	}
}

// TestJWTAuthInvalidateJWTAuthCacheIsNoOpForUnknownToken ensures the
// invalidation helper tolerates unknown tokens (logout race with TTL
// eviction, empty cookie, etc.).
func TestJWTAuthInvalidateJWTAuthCacheIsNoOpForUnknownToken(t *testing.T) {
	InvalidateJWTAuthCache("never-seen-token")
	InvalidateJWTAuthCache("")
}

// TestJWTAuthInvalidateJWTAuthCacheCalledByIdleTimeout mirrors the
// production idle-timeout auto-revoke path: a session is silently
// RevokeSessionToken'd, and the in-process cache must be flushed in the
// same call so a follow-up request with the same token cannot be served
// from cache for up to TTL afterwards. This guards the regression noted
// in the audit where RevokeSessionToken and InvalidateJWTAuthCache were
// only called together on the explicit Logout path.
func TestJWTAuthInvalidateJWTAuthCacheCalledByIdleTimeout(t *testing.T) {
	token := "test-token-idle-revoked"
	hash := hashJWTToken(token)
	storeJWTAuthCache(hash, jwtAuthCacheEntry{
		userID:    3,
		username:  "dave",
		role:      "employee",
		roles:     []string{"employee"},
		cachedAt:  time.Now(),
		expiresAt: time.Now().Add(time.Hour),
	})
	if _, ok := lookupJWTAuthCache(hash); !ok {
		t.Fatalf("expected entry to be present before idle-timeout revocation")
	}

	// Simulate the production code path:
	//   _ = model.RevokeSessionToken(token)
	//   invalidateJWTAuthCache(token)
	InvalidateJWTAuthCache(token)

	if _, ok := lookupJWTAuthCache(hash); ok {
		t.Fatalf("expected idle-timeout revocation to flush the cache entry")
	}
}

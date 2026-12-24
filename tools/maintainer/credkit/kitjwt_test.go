// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package credkit

import (
	"encoding/base64"
	"encoding/hex"
	"math/rand/v2"
	"net/url"
	"strings"
	"testing"
)

// #799: a held signed token (JWT) is held whole and by every piece that has a
// signature character. Its header and payload alone are public text that
// unrelated tokens share, so they are ordinary output.

func jwtPart(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func jwtSig(seed uint64, n int) string {
	r := rand.New(rand.NewPCG(seed, 799))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func entraToken(seed uint64) string {
	return jwtPart(`{"typ":"JWT","nonce":"`+jwtSig(seed+1, 32)+`","alg":"RS256","x5t":"`+jwtSig(seed+2, 20)+`"}`) + "." +
		jwtPart(`{"aud":"https://graph.microsoft.com","iss":"https://sts.windows.net/11111111-2222-3333-4444-555555555555/","aio":"`+jwtSig(seed+3, 30)+`","roles":["Mail.Read"]}`) + "." +
		jwtSig(seed, 256)
}

func TestKitJWTUnrelatedTokenIsOrdinaryOutput(t *testing.T) {
	for _, scheme := range []string{"", "Bearer "} {
		resetForTest(Declarations{})
		Hold("env:TOKEN", scheme+entraToken(1))
		for _, other := range []string{
			jwtPart(`{"typ":"JWT","alg":"HS256"}`) + "." + jwtPart(`{"sub":"42"}`) + "." + jwtSig(90, 32),
			jwtPart(`{"alg":"HS256","typ":"JWT"}`) + "." + jwtPart(`{"iss":"https://login.example.com"}`) + "." + jwtSig(91, 32),
			jwtPart(`{"alg":"HS256"}`) + "." + jwtPart(`{"aud":"https://app.example.com"}`) + "." + jwtSig(92, 32),
			entraToken(50), // another Microsoft token of the same tenant
		} {
			for _, u := range []string{
				`{"body":{"content":"<a href=\"https://app.example.com/u?t=` + other + `\">Unsubscribe</a>"}}`,
				`{"body":"https%3A%2F%2Fapp.example.com%2Fu%3Ft%3D` + url.QueryEscape(other) + `"}`,
				"Authorization: Bearer " + other,
			} {
				if leaks(u) {
					t.Errorf("held %q: an unrelated token withheld: %.90q", scheme, u)
				}
			}
		}
	}
}

func TestKitJWTSecretStillWithheld(t *testing.T) {
	tok := entraToken(1)
	sig := tok[strings.LastIndexByte(tok, '.')+1:]
	dot := len(tok) - len(sig)
	for _, held := range []string{tok, "Bearer " + tok} {
		resetForTest(Declarations{})
		Hold("env:TOKEN", held)
		for _, u := range []string{
			tok, "Bearer " + tok, `{"access_token":"` + tok + `"}`, sig,
			base64.StdEncoding.EncodeToString([]byte(tok)), hex.EncodeToString([]byte(sig)),
			base64.StdEncoding.EncodeToString([]byte("user:" + tok)), rot13s(strings.ToLower(tok)),
			strings.ToUpper(sig), url.QueryEscape(tok), sig[100:108],
		} {
			if !leaks(u) {
				t.Errorf("the token's secret not withheld: %.80q", u)
			}
		}
		// Every piece with a signature character, those across the dot included.
		for i := dot - pieceLen + 1; i+pieceLen <= len(tok); i++ {
			if w := tok[i : i+pieceLen]; !currentLeaks(w) {
				t.Errorf("piece %q at %d (signature at %d) not withheld", w, i, dot)
			}
		}
	}
}

func currentLeaks(w string) bool {
	m, _ := currentMatcher()
	return m.hitRaw([]byte(w))
}

// Anything that is not exactly a signed token stays held by every piece.
func TestKitJWTOnlyARealSignedTokenIsCut(t *testing.T) {
	h, p, s := jwtPart(`{"alg":"RS256"}`), jwtPart(`{"sub":"1"}`), jwtSig(7, 32)
	if got, want := jwtPublic(h+"."+p+"."+s), len(h)+len(p)+2; got != want {
		t.Fatalf("a signed token: public %d, want %d", got, want)
	}
	for name, v := range map[string]string{ // exactly this form, so still cut
		"alg as another value":  jwtPart(`{"alg":"HS256","kid":"alg"}`) + "." + p + "." + s,
		"alg nested as well":    jwtPart(`{"jwk":{"alg":"none"},"alg":"HS256"}`) + "." + p + "." + s,
		"alg escaped, once":     jwtPart("{\"\\u0061lg\":\"HS256\"}") + "." + p + "." + s,
		"a number past float64": h + "." + jwtPart(`{"n":1e400}`) + "." + s,
		"empty payload object":  h + "." + jwtPart(`{}`) + "." + s,
		"spaces in the header":  jwtPart(" {\r\n \"alg\" : \"HS256\" }") + "." + p + "." + s,
	} {
		if got := jwtPublic(v); got != len(v)-len(s) {
			t.Errorf("%s: %d characters released, want %d", name, got, len(v)-len(s))
		}
	}
	for name, v := range map[string]string{
		"no signature":           h + "." + p + ".",
		"two parts":              h + "." + p,
		"four parts":             h + "." + p + "." + s + "." + s,
		"encrypted, five":        h + "." + p + "." + s + "." + s + "." + s,
		"short signature":        h + "." + p + "." + jwtSig(7, 31),
		"alg none":               jwtPart(`{"alg":"none"}`) + "." + p + "." + s,
		"no alg":                 jwtPart(`{"typ":"JWT"}`) + "." + p + "." + s,
		"header not JSON":        jwtPart(`alg: RS256`) + "." + p + "." + s,
		"payload not JSON":       h + "." + jwtPart("s3cr3t-value-here") + "." + s,
		"payload null":           h + "." + jwtPart("null") + "." + s,
		"payload a string":       h + "." + jwtPart(`"s3cr3t-value-here"`) + "." + s,
		"key in front":           "k9Zq2Lw8.key=" + h + "." + p + "." + s,
		"user in front":          "svc-user-77:" + h + "." + p + "." + s,
		"text after":             h + "." + p + "." + s + " s3cr3t",
		"newline in signature":   h + "." + p + "." + s[:20] + "\n" + s[20:],
		"two newlines":           h + "." + p + "." + s[:10] + "\n" + s[10:20] + "\n" + s[20:],
		"newline in header":      h[:4] + "\r\n" + h[4:] + "." + p + "." + s,
		"newline at the end":     h + "." + p + "." + s + "\n",
		"stray trailing bits":    h + "." + p + "." + s[:42] + "_",
		"padded signature":       h + "." + p + "." + s + "=",
		"ALG, not alg":           jwtPart(`{"ALG":"HS256"}`) + "." + p + "." + s,
		"alg twice":              jwtPart(`{"alg":"HS256","alg":"none"}`) + "." + p + "." + s,
		"alg twice, none first":  jwtPart(`{"alg":"none","alg":"HS256"}`) + "." + p + "." + s,
		"alg twice, one escaped": jwtPart("{\"alg\":\"none\",\"\\u0061lg\":\"HS256\"}") + "." + p + "." + s,
		"alg null":               jwtPart(`{"alg":null}`) + "." + p + "." + s,
		"alg None":               jwtPart(`{"alg":"None"}`) + "." + p + "." + s,
		"header with text after": jwtPart(`{"alg":"HS256"} x`) + "." + p + "." + s,
		"header an array":        jwtPart(`["alg","HS256"]`) + "." + p + "." + s,
		"payload an array":       h + "." + jwtPart(`["s3cr3t"]`) + "." + s,
		"payload not UTF-8":      h + "." + jwtPart("{\"a\":\"\xff\"}") + "." + s,
		"alg a number":           jwtPart(`{"alg":256}`) + "." + p + "." + s,
		"alg nested":             jwtPart(`{"jwk":{"alg":"HS256"}}`) + "." + p + "." + s,
		"tab after the scheme":   "Bearer\t" + h + "." + p + "." + s,
		"non-ASCII in front":     "Bear\u00e9r " + h + "." + p + "." + s,
		"opaque":                 "0.AXkAopaque.refresh-token.value",
	} {
		if got := jwtPublic(v); got != 0 {
			t.Errorf("%s: %d characters released, want none", name, got)
		}
	}
}

// Only a named scheme may stand in front of the token. Any other word there can
// be a secret of its own (an API key, a second token), and is held by every
// piece, as the token behind it is within that value.
func TestKitJWTWordInFrontIsHeld(t *testing.T) {
	front20 := jwtSig(80, 15)                 // 20 characters, as an API key has
	one, two := entraToken(1), entraToken(60) // no shared random text
	for front, unit := range map[string]string{
		front20:             front20,
		one:                 one,
		"key-" + front20:    front20[:8],
		"Bearer." + front20: front20[4:12],
	} {
		resetForTest(Declarations{})
		Hold("env:AUTH_HEADER", front+" "+two)
		for _, u := range []string{unit, `{"note":"` + unit + `"}`} {
			if !leaks(u) {
				t.Errorf("held %.24q before a token: %.40q not withheld", front, u)
			}
		}
	}
	for _, scheme := range []string{"Bearer ", "bearer ", "JWT ", "Token ", "DPoP  "} {
		if v := scheme + one; jwtPublic(v) != strings.LastIndexByte(v, '.')+1 {
			t.Errorf("scheme %q: the token behind it is not recognized", scheme)
		}
	}
}

// Codex round 4 on #799: (?i:k) also matches the Kelvin sign, whose three bytes
// moved the signature's offset past its first characters. A value that is not
// plain ASCII is never cut.
func TestKitJWTNonASCIISchemeIsNotCut(t *testing.T) {
	tok := entraToken(1)
	dot := strings.LastIndexByte(tok, '.')
	for _, scheme := range []string{"to\u212aen ", "TO\u212aEN ", "\uff22earer ", "bearer\u00a0"} {
		if got := jwtPublic(scheme + tok); got != 0 {
			t.Errorf("scheme %q: %d characters released, want none", scheme, got)
		}
		resetForTest(Declarations{})
		Hold("env:TOKEN", scheme+tok)
		for i := dot - pieceLen + 2; i <= dot+1; i++ {
			if !currentLeaks(tok[i : i+pieceLen]) {
				t.Errorf("scheme %q: piece %q at %d (signature at %d) not withheld", scheme, tok[i:i+pieceLen], i, dot+1)
			}
		}
	}
}

// Codex round 1 on #799: two values the first version released pieces of.
func TestKitJWTLookalikeHeldByEveryPiece(t *testing.T) {
	for held, unit := range map[string]string{
		"eyJhbGciOiJIUzI1NiJ9.e30." + strings.Repeat("A", 10) + "\n" + strings.Repeat("A", 10) + "\n" + strings.Repeat("A", 23): "eyJhbGci",
		"eyJBTEciOiJIUzI1NiJ9.e30." + strings.Repeat("A", 43):                                                                   "eyJBTEci",
	} {
		resetForTest(Declarations{})
		Hold("env:TOKEN", held)
		if !leaks(unit) {
			t.Errorf("held %q: piece %q not withheld", held, unit)
		}
	}
}

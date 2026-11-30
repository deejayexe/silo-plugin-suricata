package main

import (
	"crypto"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	gotifyLegacyKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,512}$`)
	errGotifyToken  = errors.New("enter a legacy application token or the private gtfya.… application token from Gotify")
)

func gotifyApplicationSeed(token string) ([]byte, error) {
	if encoded, enhanced := strings.CutPrefix(token, "gtfya."); enhanced {
		seed, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
		if err == nil && len(seed) == ed25519.SeedSize && base64.RawURLEncoding.EncodeToString(seed) == encoded {
			return seed, nil
		}
	} else if gotifyLegacyKey.MatchString(token) {
		return nil, nil
	}
	return nil, errGotifyToken
}

// Like Surify, sign the timestamp using Gotify's Ed25519ph format. The
// enhanced application's private seed stays in the plugin configuration.
func gotifyApplicationHeader(token string, now time.Time) (string, error) {
	seed, err := gotifyApplicationSeed(token)
	if err != nil {
		return "", err
	}
	if seed == nil {
		return token, nil
	}
	key := ed25519.NewKeyFromSeed(seed)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	digest := sha512.Sum512([]byte("iat=" + timestamp))
	signature, err := key.Sign(nil, digest[:], &ed25519.Options{Hash: crypto.SHA512})
	if err != nil {
		return "", errGotifyToken
	}
	return "gtfya." + base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)) + "." + timestamp + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

package strictcodec

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"
)

// Package strictcodec enforces canonical RFC 8259 JSON admission for protected
// control-plane and operator mutations. It rejects duplicate object keys,
// unpaired UTF-16 surrogate escapes, trailing non-whitespace tokens, and
// undeclared struct fields before returning a domain-separated SHA-256 digest
// of the admitted byte stream.

const canonicalDomainPrefix = "pitchlab-canonical-json-v1|"

var (
	ErrInvalidUTF8        = errors.New("STRICT_CODEC_INVALID_UTF8: payload contains non-UTF-8 sequences")
	ErrLoneSurrogate      = errors.New("STRICT_CODEC_LONE_SURROGATE: unpaired UTF-16 surrogate escape rejected")
	ErrDuplicateKey       = errors.New("STRICT_CODEC_DUPLICATE_KEY: duplicate JSON object member rejected")
	ErrTrailingData       = errors.New("STRICT_CODEC_TRAILING_DATA: unexpected bytes after top-level JSON value")
	ErrEmptyPayload       = errors.New("STRICT_CODEC_EMPTY_PAYLOAD: empty JSON input rejected")
	ErrForbiddenBOM       = errors.New("STRICT_CODEC_FORBIDDEN_BOM: UTF-8 BOM prefix is not canonical JSON")
	ErrNonCanonicalEscape = errors.New("STRICT_CODEC_NON_CANONICAL_ESCAPE: malformed JSON string escape")
)

// CanonicalDigest validates the strict structural invariants of raw JSON bytes
// and computes its domain-separated SHA-256 identity. It never mutates input.
func CanonicalDigest(raw []byte) (string, error) {
	if err := ValidateCanonicalJSON(raw); err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write([]byte(canonicalDomainPrefix))
	h.Write(raw)
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ValidateCanonicalJSON verifies embedded JSON-Schema conformance, UTF-8
// validity, forbids BOM, rejects unpaired UTF-16 surrogate escapes, forbids
// duplicate keys at every nesting depth, and confirms exactly one top-level
// JSON value is present.
func ValidateCanonicalJSON(raw []byte) error {
	if _, err := VerifySchemaCorpus(); err != nil {
		return err
	}
	return validateCanonicalJSONRaw(raw)
}

func validateCanonicalJSONRaw(raw []byte) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return ErrEmptyPayload
	}
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		return ErrForbiddenBOM
	}
	if !utf8.Valid(raw) {
		return ErrInvalidUTF8
	}
	if err := scanSurrogates(raw); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := validateValue(dec, 0); err != nil {
		return err
	}
	if tok, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("%w: %v", ErrTrailingData, tok)
	}
	return nil
}

// Decode validates canonical JSON invariants and unmarshals raw into dst with
// DisallowUnknownFields enabled. It returns the canonical SHA-256 digest of
// the admitted bytes.
func Decode(raw []byte, dst any) (string, error) {
	digest, err := CanonicalDigest(raw)
	if err != nil {
		return "", err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return "", err
	}
	if tok, err := dec.Token(); err != io.EOF {
		return "", fmt.Errorf("%w: %v", ErrTrailingData, tok)
	}
	return digest, nil
}

func validateValue(dec *json.Decoder, depth int) error {
	if depth > 64 {
		return errors.New("STRICT_CODEC_DEPTH_EXCEEDED: JSON nesting depth exceeds boundary")
	}
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := make(map[string]struct{})
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyTok.(string)
			if !ok {
				return errors.New("STRICT_CODEC_INVALID_KEY: non-string object key")
			}
			if _, dup := seen[key]; dup {
				return fmt.Errorf("%w: %q", ErrDuplicateKey, key)
			}
			seen[key] = struct{}{}
			if err := validateValue(dec, depth+1); err != nil {
				return err
			}
		}
		endTok, err := dec.Token()
		if err != nil {
			return err
		}
		if endTok != json.Delim('}') {
			return errors.New("STRICT_CODEC_UNCLOSED_OBJECT")
		}
	case '[':
		for dec.More() {
			if err := validateValue(dec, depth+1); err != nil {
				return err
			}
		}
		endTok, err := dec.Token()
		if err != nil {
			return err
		}
		if endTok != json.Delim(']') {
			return errors.New("STRICT_CODEC_UNCLOSED_ARRAY")
		}
	}
	return nil
}

func scanSurrogates(raw []byte) error {
	inString := false
	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if !inString {
			if b == '"' {
				inString = true
			}
			continue
		}
		if b == '"' {
			inString = false
			continue
		}
		if b != '\\' {
			continue
		}
		if i+1 >= len(raw) {
			return ErrNonCanonicalEscape
		}
		next := raw[i+1]
		if next != 'u' {
			i++
			continue
		}
		if i+6 > len(raw) {
			return ErrNonCanonicalEscape
		}
		code, err := strconv.ParseUint(string(raw[i+2:i+6]), 16, 16)
		if err != nil {
			return ErrNonCanonicalEscape
		}
		if code >= 0xDC00 && code <= 0xDFFF {
			return ErrLoneSurrogate
		}
		if code >= 0xD800 && code <= 0xDBFF {
			if i+12 > len(raw) || raw[i+6] != '\\' || raw[i+7] != 'u' {
				return ErrLoneSurrogate
			}
			low, err := strconv.ParseUint(string(raw[i+8:i+12]), 16, 16)
			if err != nil || low < 0xDC00 || low > 0xDFFF {
				return ErrLoneSurrogate
			}
			i += 11
			continue
		}
		i += 5
	}
	return nil
}

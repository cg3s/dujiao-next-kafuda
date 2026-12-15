package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"net/mail"
	"regexp"
	"sort"
	"strings"
)

var domainLabelPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// builtinPublicEmailDomains blocks common free personal/disposable email domains from being added as enterprises.
var builtinPublicEmailDomains = map[string]struct{}{
	"gmail.com":         {},
	"googlemail.com":    {},
	"qq.com":            {},
	"foxmail.com":       {},
	"vip.qq.com":        {},
	"163.com":           {},
	"126.com":           {},
	"yeah.net":          {},
	"188.com":           {},
	"sina.com":          {},
	"sina.cn":           {},
	"sohu.com":          {},
	"aliyun.com":        {},
	"139.com":           {},
	"189.cn":            {},
	"wo.cn":             {},
	"outlook.com":       {},
	"hotmail.com":       {},
	"live.com":          {},
	"msn.com":           {},
	"icloud.com":        {},
	"me.com":            {},
	"mac.com":           {},
	"yahoo.com":         {},
	"yahoo.co.jp":       {},
	"ymail.com":         {},
	"proton.me":         {},
	"protonmail.com":    {},
	"pm.me":             {},
	"aol.com":           {},
	"zoho.com":          {},
	"yandex.com":        {},
	"yandex.ru":         {},
	"mail.ru":           {},
	"gmx.com":           {},
	"gmx.net":           {},
	"fastmail.com":      {},
	"tutanota.com":      {},
	"tuta.io":           {},
	"tempmail.com":      {},
	"mailinator.com":    {},
	"guerrillamail.com": {},
	"10minutemail.com":  {},
	"sharklasers.com":   {},
	"yopmail.com":       {},
	"login.local":       {},
}

// BuiltinPublicEmailDomains returns a sorted copy of built-in blocked free/public email domains.
func BuiltinPublicEmailDomains() []string {
	list := make([]string, 0, len(builtinPublicEmailDomains))
	for d := range builtinPublicEmailDomains {
		list = append(list, d)
	}
	sort.Strings(list)
	return list
}

// NormalizeDomain trims whitespace, removes any leading "@" or "*.", and lowercases a domain.
func NormalizeDomain(raw string) string {
	d := strings.ToLower(strings.TrimSpace(raw))
	d = strings.TrimPrefix(d, "@")
	d = strings.TrimPrefix(d, "*.")
	d = strings.TrimSuffix(d, ".")
	return strings.TrimSpace(d)
}

// IsValidDomain validates an ASCII FQDN (e.g. corp.com or cn.corp.com).
func IsValidDomain(raw string) bool {
	d := NormalizeDomain(raw)
	if len(d) < 4 || len(d) > 253 || !strings.Contains(d, ".") {
		return false
	}
	labels := strings.Split(d, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !domainLabelPattern.MatchString(label) {
			return false
		}
	}
	tld := labels[len(labels)-1]
	if len(tld) < 2 {
		return false
	}
	// TLD cannot be purely numeric.
	allDigits := true
	for _, ch := range tld {
		if ch < '0' || ch > '9' {
			allDigits = false
			break
		}
	}
	return !allDigits
}

// IsPublicEmailDomain checks whether a domain (or any of its parent domains) is blocked as a public/free provider.
func IsPublicEmailDomain(raw string, extraBlocked []string) bool {
	d := NormalizeDomain(raw)
	if d == "" {
		return false
	}
	extraSet := make(map[string]struct{}, len(extraBlocked))
	for _, item := range extraBlocked {
		if norm := NormalizeDomain(item); norm != "" {
			extraSet[norm] = struct{}{}
		}
	}
	// Walk d and its parent suffixes so subdomains of blocked public providers are also rejected.
	parts := strings.Split(d, ".")
	for i := 0; i <= len(parts)-2; i++ {
		candidate := strings.Join(parts[i:], ".")
		if _, ok := builtinPublicEmailDomains[candidate]; ok {
			return true
		}
		if _, ok := extraSet[candidate]; ok {
			return true
		}
	}
	return false
}

// NormalizeWorkEmail validates and normalizes a corporate email address into (normalized, domain, ok).
func NormalizeWorkEmail(raw string) (string, string, bool) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || len(trimmed) > 254 {
		return "", "", false
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || strings.ToLower(strings.TrimSpace(addr.Address)) != trimmed {
		return "", "", false
	}
	local, dom, ok := strings.Cut(trimmed, "@")
	if !ok || local == "" || !IsValidDomain(dom) {
		return "", "", false
	}
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return "", "", false
	}
	return trimmed, dom, true
}

// CanonicalWorkEmail strips any "+alias" suffix from the local-part to prevent alias multi-account abuse.
func CanonicalWorkEmail(normalizedEmail string) string {
	local, dom, ok := strings.Cut(strings.ToLower(strings.TrimSpace(normalizedEmail)), "@")
	if !ok {
		return strings.ToLower(strings.TrimSpace(normalizedEmail))
	}
	if base, _, hasPlus := strings.Cut(local, "+"); hasPlus && base != "" {
		local = base
	}
	return local + "@" + dom
}

// HashWorkEmail computes a lowercase SHA-256 hex digest of the canonical corporate email.
func HashWorkEmail(canonicalEmail string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(canonicalEmail))))
	return hex.EncodeToString(sum[:])
}

// MaskWorkEmail masks the local-part while preserving the domain for user-visible confirmation.
func MaskWorkEmail(email string) string {
	local, dom, ok := strings.Cut(strings.ToLower(strings.TrimSpace(email)), "@")
	if !ok || local == "" || dom == "" {
		return ""
	}
	runes := []rune(local)
	if len(runes) <= 1 {
		return string(runes) + "***@" + dom
	}
	if len(runes) <= 3 {
		return string(runes[:1]) + "***@" + dom
	}
	return string(runes[:2]) + "***" + string(runes[len(runes)-1:]) + "@" + dom
}

// DomainCandidateSuffixes returns exact domain followed by parent domains suitable for include_subdomains lookup.
func DomainCandidateSuffixes(domain string) []string {
	d := NormalizeDomain(domain)
	if d == "" {
		return nil
	}
	parts := strings.Split(d, ".")
	out := make([]string, 0, len(parts))
	for i := 0; i <= len(parts)-2; i++ {
		out = append(out, strings.Join(parts[i:], "."))
	}
	return out
}

// MatchesDomain checks whether an email's domain matches the configured rule.
func (d EnterpriseDomain) MatchesDomain(emailDomain string) bool {
	ruleDomain := NormalizeDomain(d.Domain)
	target := NormalizeDomain(emailDomain)
	if ruleDomain == "" || target == "" {
		return false
	}
	if target == ruleDomain {
		return true
	}
	if d.MatchMode == DomainMatchModeIncludeSubdomains {
		return strings.HasSuffix(target, "."+ruleDomain)
	}
	return false
}

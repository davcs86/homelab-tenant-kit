package rpc

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/principal"
)

// minServiceKeyLen is a service key's floor, the internal token's.
const minServiceKeyLen = minInternalTokenLen

// dummyDigest is what Authenticate compares an unknown name's key against, so an unknown name costs what a known one
// does: one SHA-256 and one comparison.
var dummyDigest = sha256.Sum256([]byte("tenantkit: no service has this name"))

// ServiceKeys authenticate the tenant's keyed services, each by its name and key, on the tenant's own listeners
// (spec 2026-12-09 §6.7). They are never an authenticator of the Connect chain, whose InternalToken refuses any
// Authorization header but the internal token's. A nil *ServiceKeys authenticates no one.
type ServiceKeys struct {
	keys map[string]serviceKey
	// compare is subtle.ConstantTimeCompare; tests count its calls.
	compare func(a, b []byte) int
}

type serviceKey struct {
	sum   [sha256.Size]byte
	class string
}

// ParseServiceKeys reads SERVICE_KEYS, a JSON object {"<name>": {"key": "<secret>", "class": "<class>"}}. It is
// required when roles declares service_classes and refused when it does not (OQ-8); unset without classes gives nil.
// A name must match acl.IsName and is not the kit's own internal caller; a name or a field given twice, an unknown
// field, a class roles does not declare and a key under 32 characters are refused (OQ-9). A refusal names the service,
// never a key.
func ParseServiceKeys(raw string, roles acl.RoleSet) (*ServiceKeys, error) {
	switch {
	case raw == "" && !roles.HasServiceClasses():
		return nil, nil
	case raw == "":
		return nil, errors.New("SERVICE_KEYS is required: roles.yaml declares service_classes")
	case !roles.HasServiceClasses():
		return nil, errors.New("SERVICE_KEYS is set, but roles.yaml declares no service_classes for its keys to name")
	}
	keys := &ServiceKeys{keys: map[string]serviceKey{}, compare: subtle.ConstantTimeCompare}
	dec := json.NewDecoder(strings.NewReader(raw))
	err := object(dec, func(name string) error {
		_, twice := keys.keys[name]
		switch {
		case !acl.IsName(name):
			return fmt.Errorf("SERVICE_KEYS: service %q: the name must match %s", name, acl.NamePattern())
		case name == principal.InternalService:
			return fmt.Errorf("SERVICE_KEYS: service %q: the name is the kit's own caller", name)
		case twice:
			return fmt.Errorf("SERVICE_KEYS: service %q is listed twice", name)
		}
		k, err := entry(dec, name, roles)
		if err != nil {
			return err
		}
		keys.keys[name] = k
		return nil
	})
	if err == nil {
		if _, err = dec.Token(); err == io.EOF {
			err = nil
		} else {
			err = errShape
		}
	}
	switch {
	case errors.Is(err, errSyntax) || errors.Is(err, errShape):
		return nil, errors.New(`SERVICE_KEYS must be a JSON object {"<name>": {"key": "<secret>", "class": "<class>"}}`)
	case err != nil:
		return nil, err
	case len(keys.keys) == 0:
		return nil, errors.New("SERVICE_KEYS names no service")
	}
	return keys, nil
}

// errSyntax is any JSON syntax error, whose message may quote the input, and so a key; errShape is valid JSON of
// another shape.
var (
	errSyntax = errors.New("rpc: not JSON")
	errShape  = errors.New("rpc: not an object")
)

// object reads a JSON object's members from dec, calling member with each name once dec is at its value.
func object(dec *json.Decoder, member func(name string) error) error {
	if err := delim(dec, '{'); err != nil {
		return err
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return errSyntax
		}
		name, _ := t.(string)
		if err := member(name); err != nil {
			return err
		}
	}
	return delim(dec, '}')
}

// delim reads the next token, which must be d.
func delim(dec *json.Decoder, d json.Delim) error {
	t, err := dec.Token()
	switch {
	case err != nil:
		return errSyntax
	case t != d:
		return errShape
	}
	return nil
}

// entry reads one service's {"key", "class"} from dec.
func entry(dec *json.Decoder, name string, roles acl.RoleSet) (serviceKey, error) {
	fields := map[string]string{}
	err := object(dec, func(field string) error {
		if field != "key" && field != "class" {
			return fmt.Errorf("SERVICE_KEYS: service %q: unknown field %q; use key and class", name, field)
		}
		if _, twice := fields[field]; twice {
			return fmt.Errorf("SERVICE_KEYS: service %q: field %q is listed twice", name, field)
		}
		t, err := dec.Token()
		switch v := t.(type) {
		case string:
			fields[field] = v
			return nil
		case json.Delim:
			return errShape
		}
		if err != nil {
			return errSyntax
		}
		return fmt.Errorf("SERVICE_KEYS: service %q: %s must be a string", name, field)
	})
	if errors.Is(err, errShape) {
		return serviceKey{}, fmt.Errorf(`SERVICE_KEYS: service %q: the entry must be {"key": ..., "class": ...}`, name)
	}
	if err != nil {
		return serviceKey{}, err
	}
	key, hasKey := fields["key"]
	class, hasClass := fields["class"]
	switch {
	case !hasKey:
		return serviceKey{}, fmt.Errorf("SERVICE_KEYS: service %q: key is missing", name)
	case !hasClass:
		return serviceKey{}, fmt.Errorf("SERVICE_KEYS: service %q: class is missing", name)
	case !roles.HasServiceClass(class):
		return serviceKey{}, fmt.Errorf("SERVICE_KEYS: service %q: unknown class %q; declare it under service_classes in roles.yaml", name, class)
	case len(key) < minServiceKeyLen:
		return serviceKey{}, fmt.Errorf("SERVICE_KEYS: service %q: the key must be at least %d characters", name, minServiceKeyLen)
	}
	return serviceKey{sum: sha256.Sum256([]byte(key)), class: class}, nil
}

// Authenticate returns the keyed service name with its class when key is its key. The key's SHA-256 is compared in
// constant time with the stored digest, or with a dummy one for an unknown name, so both cost the same.
func (k *ServiceKeys) Authenticate(name, key string) (principal.Principal, bool) {
	if k == nil {
		return principal.Principal{}, false
	}
	sum := sha256.Sum256([]byte(key))
	stored, known := k.keys[name]
	want := dummyDigest
	if known {
		want = stored.sum
	}
	if k.compare(sum[:], want[:]) != 1 || !known {
		return principal.Principal{}, false
	}
	return principal.Principal{Kind: principal.Service, Service: name, ServiceClass: stored.class}, true
}

// Classes returns each keyed service's name with its class, never a key, in a map the caller owns: a tenant holds its
// own list of callers to it at start. A nil *ServiceKeys has none.
func (k *ServiceKeys) Classes() map[string]string {
	if k == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(k.keys))
	for name, sk := range k.keys {
		out[name] = sk.class
	}
	return out
}

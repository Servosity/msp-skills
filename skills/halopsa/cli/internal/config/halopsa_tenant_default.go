// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Hand-written (4.34.0 reprint, codex r1). Not generated.

package config

import "strings"

// halopsaShippedTenant is the spec's server-variable default for {tenant}.
// It is Halo's own demo instance: a real host that belongs to another tenant.
const halopsaShippedTenant = "demo"

// halopsaTenantIsShippedDefault reports whether a tenant read from the config
// file is unset or equal to the shipped default. Old builds wrote the default
// into template_vars on save, so a saved "demo" cannot be told apart from one
// the operator chose; it is treated as unset (fail closed). An operator who
// does mean Halo's demo instance names it explicitly with HALOPSA_TENANT.
// Class default-tenant-credential-route.
func halopsaTenantIsShippedDefault(v string) bool {
	v = strings.TrimSpace(v)
	return v == "" || strings.EqualFold(v, halopsaShippedTenant)
}

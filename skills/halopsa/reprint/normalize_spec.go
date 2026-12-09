// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

// Run this file inside the CLI Printing Press v4.35.6 module. It uses that
// release's OpenAPI parser to preserve the HaloPSA wire schema, shorten nested
// flag labels for MCP, and include the reference lookup table in sync.
package main

import (
	"fmt"
	"github.com/mvanhorn/cli-printing-press/v4/internal/openapi"
	"github.com/mvanhorn/cli-printing-press/v4/internal/spec"
	"gopkg.in/yaml.v3"
	"os"
	"strings"
)

func shortenFields(fields []spec.Param) {
	for i, p := range fields {
		switch strings.ToLower(p.Name) {
		case "createdfrompurchaseorder":
			fields[i].FlagName = "source-po"
		case "supplierorder_totals", "supplierordertotals":
			fields[i].FlagName = "po-totals"
		case "nonoptionalnonrecurringsubtotalconverted":
			fields[i].FlagName = "required-one-time-subtotal-converted"
		case "nonoptionalnonrecurringtaxtotalconverted":
			fields[i].FlagName = "required-one-time-tax-converted"
		}
		shortenFields(p.Fields)
	}
}

func shortenResources(resources map[string]spec.Resource) {
	for name, r := range resources {
		if name == "lap-safe" {
			// Halo exposes two locker transaction commands as HTTP GETs.
			// Build a fresh map so renaming "list" cannot overwrite an action.
			endpoints := make(map[string]spec.Endpoint, len(r.Endpoints))
			for id, ep := range r.Endpoints {
				switch ep.Path {
				case "/LapSafe/Cancel", "/LapSafe/Complete":
					id = strings.ToLower(strings.TrimPrefix(ep.Path, "/LapSafe/"))
					ep.Description = strings.TrimPrefix(ep.Path, "/LapSafe/") + " a LapSafe locker transaction"
					mutation := true
					ep.Mutation = &mutation
					ep.Syncable = false
					ep.SyncableSet = true
				case "/LapSafe/Get":
					id = "list"
					ep.Description = "List LapSafe locker transactions"
				}
				endpoints[id] = ep
			}
			r.Endpoints = endpoints
			resources[name] = r
		}
		for id, ep := range r.Endpoints {
			// Halo's /Lookup is a paginated reference table used by offline views.
			if ep.Method == "GET" && ep.Path == "/Lookup" {
				ep.Syncable = true
				r.Endpoints[id] = ep
			}
			shortenFields(ep.Body)
			shortenFields(ep.Params)
		}
		shortenResources(r.SubResources)
	}
}

func normalize(source, destination string) error {
	api, err := openapi.ParseFile(source)
	if err != nil {
		return err
	}
	shortenResources(api.Resources)
	data, err := yaml.Marshal(api)
	if err != nil {
		return err
	}
	return os.WriteFile(destination, data, 0600)
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: normalize_spec ORIGINAL_OPENAPI NORMALIZED_YAML")
		os.Exit(2)
	}
	if err := normalize(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

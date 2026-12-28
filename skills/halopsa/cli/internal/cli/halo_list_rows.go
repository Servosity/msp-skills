// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// HaloListRowsKey names the property that carries the rows of a resource's list
// response, or "" when it is not known. The MCP server reads it to tell the rows
// from a second array in the same response. Hand-wired (handfixes.json:
// halo-mcp-read-reports-more-pages).
func HaloListRowsKey(resource string) string {
	return resourceEnvelopeItemsKeys[resource]
}

# Keep reflected credentials out of Cisco Duo output

Preserve the `secret-echo-decoded-funnel` entry in `handfixes.json`.
The client must check decoded server text against held credentials before
displaying response bodies, summaries or headers. Keep the CLI error
envelope and command handlers covered, and keep `funnelToolErrors` as
the outermost MCP tool middleware.

After a reprint, use `tools/maintainer/apply_secret_funnel.py` to restore
the shared implementation and its Go tests. Run the secret-echo class
with the local fake server. Check both CLI and MCP output for reflected
test credentials, including encoded values.

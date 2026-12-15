# Preserve run-profile store trust checks (#735)

Read the current `profiles.json` through `cliutil.ReadOpenedConfig`. Fall back
to the legacy path only when the current file is absent. Use the permission
verdict and bytes from the same open file. Refuse an untrusted store before
decoding profiles or applying root flags. Looking up a profile leaves an
absent configuration directory untouched.

The `loose-profile-store-refused` hand-fix restores this behavior and its
`TestLooseRunProfileStoreIsRefused` regression for both paths after a reprint.

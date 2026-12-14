# Run child-argument credential fixtures in separate processes

The Nerdio credential and tenant-secret registries retain values until the
process exits. Keep TestChildArgvNeverRepeatsAHeldValue and
TestChildArgvNeverRepeatsAShownTenantSecret in separate test processes.
Each child must execute its original refusal assertions. Later mirror tests
must be able to preview a command with their own credential state.

# Apple Business black-box operator environment

Launch the test CLI and MCP server with the fixture home, loopback endpoints,
CA, and generated test credentials. Inherit only the platform settings needed
to launch processes and locate temporary files. Keep the confirmed sync result
check before the SQL assertion so an MCP tool error identifies the failing call.

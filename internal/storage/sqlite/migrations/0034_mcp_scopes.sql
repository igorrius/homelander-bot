-- MCP, per-agent permissions (#150): what each connected agent may do, space-separated (read, data, pages).
-- Agents connected before keep what they could do: read, data and pages.
ALTER TABLE mcp_grants ADD COLUMN scopes TEXT NOT NULL DEFAULT 'read data pages';
